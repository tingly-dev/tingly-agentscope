package session

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/tingly-dev/tingly-agentscope/pkg/message"
	"github.com/tingly-dev/tingly-agentscope/pkg/types"
)

// Recorder records agent messages to session storage
type Recorder struct {
	store      Store
	agentName  string
	workingDir string
	modelName  string
	// Track session metadata for lazy initialization
	sessionID   string
	sessionName string
	firstQuery  string // First user query for session ID generation
	initialized bool   // True when header has been written
	// Buffer messages before first user message for session ID generation
	messageBuffer []JSONLMessage
}

// NewRecorder creates a new session recorder
func NewRecorder(store Store, agentName, workingDir, modelName string) *Recorder {
	return &Recorder{
		store:         store,
		agentName:     agentName,
		workingDir:    workingDir,
		modelName:     modelName,
		messageBuffer: []JSONLMessage{},
	}
}

// Initialize stores session metadata but doesn't write the file yet
// The file will be created on the first message recording
func (r *Recorder) Initialize(sessionID, name string) error {
	r.sessionID = sessionID
	r.sessionName = name
	r.initialized = false
	r.messageBuffer = []JSONLMessage{} // Reset buffer
	return nil
}

// SetSessionID updates the session ID and resets initialization
// This should be called when switching to a different session
func (r *Recorder) SetSessionID(sessionID, name string) {
	fmt.Fprintf(os.Stderr, "[DEBUG] Recorder.SetSessionID: old sessionID=%s, new sessionID=%s, name=%s, initialized=%v\n", r.sessionID, sessionID, name, r.initialized)

	r.sessionID = sessionID
	r.sessionName = name

	// Only reset initialization if this is a new session that doesn't exist yet
	// If the session file already exists, we should mark it as initialized
	// to prevent creating a duplicate session file
	exists := r.store.Exists(sessionID)

	fmt.Fprintf(os.Stderr, "[DEBUG] Recorder.SetSessionID: session exists=%v\n", exists)

	if exists {
		// Session exists on disk - mark as initialized to prevent re-creating
		r.initialized = true
	} else {
		// New session - reset so new session file is created on next message
		r.initialized = false
	}

	// Reset message buffer when switching sessions
	r.messageBuffer = []JSONLMessage{}

	fmt.Fprintf(os.Stderr, "[DEBUG] Recorder.SetSessionID: after: sessionID=%s, initialized=%v\n", r.sessionID, r.initialized)
}

// ensureInitialized writes the session header if not already done
func (r *Recorder) ensureInitialized() error {
	if r.initialized {
		return nil
	}

	now := time.Now()

	// Use sessionName if provided, otherwise fall back to firstQuery
	name := r.sessionName
	if name == "" && r.firstQuery != "" {
		name = r.firstQuery
	}

	session := &Session{
		ID:         r.sessionID,
		FirstQuery: r.firstQuery,
		Name:       name,
		CreatedAt:  now,
		UpdatedAt:  now,
		AgentName:  r.agentName,
		WorkingDir: r.workingDir,
		ModelName:  r.modelName,
		Messages:   []Message{}, // Empty messages list for header
	}

	if err := r.store.Save(session); err != nil {
		return fmt.Errorf("failed to initialize session: %w", err)
	}

	r.initialized = true
	return nil
}

// RecordMessage appends a message to the session
func (r *Recorder) RecordMessage(ctx context.Context, sessionID string, msg *message.Msg) error {
	// Debug: log message recording
	fmt.Fprintf(os.Stderr, "[DEBUG] RecordMessage: sessionID=%s, role=%s, sessionID from recorder=%s\n", sessionID, msg.Role, r.sessionID)

	// Convert to JSONL message.
	// Preserve structured content blocks (tool/thinking/etc.) instead of flattening to text.
	var content string
	switch c := msg.Content.(type) {
	case string:
		content = c
	default:
		if msg.Content != nil {
			if bytes, err := json.Marshal(msg.Content); err == nil {
				content = string(bytes)
			} else {
				// Last resort: use string representation
				content = fmt.Sprintf("%v", msg.Content)
			}
		}
	}

	jsonlMsg := JSONLMessage{
		Role:      string(msg.Role),
		Content:   content,
		Name:      msg.Name,
		Timestamp: time.Now(),
	}

	// Case 1: Session already has an ID (explicitly set or previously generated)
	if r.sessionID != "" || sessionID != "" {
		// Use the provided sessionID if set, otherwise use the internal one
		if sessionID != "" {
			r.sessionID = sessionID
		} else {
			sessionID = r.sessionID
		}

		// Ensure session header is written
		if !r.initialized {
			if err := r.ensureInitialized(); err != nil {
				return err
			}
		}

		// Record the message directly
		return r.recordMessage(sessionID, jsonlMsg)
	}

	// Case 2: No session ID yet - wait for first user message to generate it
	if msg.Role == types.RoleUser {
		// First user message - generate session ID and flush buffer
		firstQuery := msg.GetTextContent()
		if firstQuery == "" {
			firstQuery = content
		}
		r.firstQuery = firstQuery
		r.sessionID = GenerateSessionID(r.agentName, content)
		r.sessionName = "" // Will be set by caller if needed

		// Write header now that we have an ID
		if err := r.ensureInitialized(); err != nil {
			return fmt.Errorf("failed to initialize session: %w", err)
		}

		// Write all buffered messages first
		for _, bufferedMsg := range r.messageBuffer {
			if err := r.recordMessage(r.sessionID, bufferedMsg); err != nil {
				return fmt.Errorf("failed to write buffered message: %w", err)
			}
		}

		// Clear the buffer
		r.messageBuffer = []JSONLMessage{}

		// Now write the current user message
		return r.recordMessage(r.sessionID, jsonlMsg)
	}

	// Case 3: Non-user message before session ID - buffer it
	r.messageBuffer = append(r.messageBuffer, jsonlMsg)
	return nil
}

// RecordQuery records a user query to the session
// This maintains query history separate from messages
func (r *Recorder) RecordQuery(ctx context.Context, sessionID string, query string) error {
	// Skip empty queries
	if strings.TrimSpace(query) == "" {
		return nil
	}

	// Skip when session ID is not ready yet (lazy session generation).
	// This avoids creating malformed empty-ID session files (e.g. agent_.jsonl).
	if strings.TrimSpace(sessionID) == "" {
		return nil
	}

	// Ensure session is initialized
	if !r.initialized {
		if err := r.ensureInitialized(); err != nil {
			return err
		}
	}

	// Load session to check for duplicates and get existing queries
	sess, err := r.store.Load(sessionID)
	if err != nil {
		return fmt.Errorf("failed to load session: %w", err)
	}

	// Check for duplicate of most recent query
	if len(sess.Queries) > 0 && sess.Queries[len(sess.Queries)-1] == query {
		return nil // Skip duplicate
	}

	// Add query to list
	sess.Queries = append(sess.Queries, query)
	sess.UpdatedAt = time.Now()

	// Save updated session
	return r.store.Save(sess)
}

// GetSessionID returns the current session ID
// This is useful for lazy-generated session IDs to retrieve the generated value
func (r *Recorder) GetSessionID() string {
	return r.sessionID
}

// recordMessage writes a JSONLMessage to the session
func (r *Recorder) recordMessage(sessionID string, jsonlMsg JSONLMessage) error {
	// Use JSONLStore's SaveMessage if available
	if jsonlStore, ok := r.store.(*JSONLStore); ok {
		return jsonlStore.SaveMessage(sessionID, jsonlMsg)
	}

	// Fallback to full session save
	session, err := r.store.Load(sessionID)
	if err != nil {
		return fmt.Errorf("failed to load session: %w", err)
	}

	session.Messages = append(session.Messages, Message{
		Role:      jsonlMsg.Role,
		Content:   jsonlMsg.Content,
		Timestamp: jsonlMsg.Timestamp,
		Name:      jsonlMsg.Name,
		Metadata:  jsonlMsg.Metadata,
	})

	session.UpdatedAt = time.Now()
	if jsonlMsg.Content != nil {
		// Convert content to string for LastMessage
		if str, ok := jsonlMsg.Content.(string); ok {
			session.LastMessage = str
		} else {
			// For structured content, serialize to JSON
			if bytes, err := json.Marshal(jsonlMsg.Content); err == nil {
				session.LastMessage = string(bytes)
			}
		}
	}

	return r.store.Save(session)
}
