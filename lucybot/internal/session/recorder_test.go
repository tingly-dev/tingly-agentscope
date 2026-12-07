package session

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/tingly-dev/tingly-agentscope/pkg/message"
	"github.com/tingly-dev/tingly-agentscope/pkg/types"
)

func TestRecorder(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONLStore(tmpDir, "test-agent")

	recorder := NewRecorder(store, "test-agent", "/work/dir", "gpt-4o")
	sessionID := "test-session"

	// Initialize session - should NOT create file yet
	if err := recorder.Initialize(sessionID, "Test Session"); err != nil {
		t.Fatalf("Initialize failed: %v", err)
	}

	// Verify session file does NOT exist after just Initialize
	// JSONLStore saves to baseDir/test-agent_sessionID.jsonl
	sessionPath := fmt.Sprintf("%s/test-agent_%s.jsonl", tmpDir, sessionID)
	if _, err := os.Stat(sessionPath); !os.IsNotExist(err) {
		t.Fatal("Session file should not exist after Initialize (only after first message)")
	}

	// Record a message - this should create the file
	msg := message.NewMsg("", "Hello", types.RoleUser)
	if err := recorder.RecordMessage(context.Background(), sessionID, msg); err != nil {
		t.Fatalf("RecordMessage failed: %v", err)
	}

	// Verify session file now exists
	if _, err := os.Stat(sessionPath); os.IsNotExist(err) {
		t.Fatalf("Session file should exist after RecordMessage: %v", err)
	}

	// Verify message was saved
	messages, err := store.LoadMessages(sessionID)
	if err != nil {
		t.Fatalf("LoadMessages failed: %v", err)
	}

	// Header + 1 message (LoadMessages skips header)
	if len(messages) != 1 {
		t.Errorf("Expected 1 message, got %d", len(messages))
	}

	// Verify message content
	if messages[0].Role != string(types.RoleUser) {
		t.Errorf("Expected role %s, got %s", types.RoleUser, messages[0].Role)
	}

	if messages[0].Content != "Hello" {
		t.Errorf("Expected content 'Hello', got %v", messages[0].Content)
	}
}

func TestRecorderRecordsQueries(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONLStore(tmpDir, "test-agent")
	recorder := NewRecorder(store, "test-agent", "/tmp", "test-model")

	recorder.Initialize("test-session", "Test Session")

	// Record a user message (should be added to queries)
	if err := recorder.RecordQuery(context.Background(), "test-session", "test query"); err != nil {
		t.Fatalf("Failed to record query: %v", err)
	}

	// Load session to verify query was saved
	sess, err := store.Load("test-session")
	if err != nil {
		t.Fatalf("Failed to load session: %v", err)
	}

	if len(sess.Queries) != 1 {
		t.Errorf("Expected 1 query, got %d", len(sess.Queries))
	}
	if sess.Queries[0] != "test query" {
		t.Errorf("Expected 'test query', got '%s'", sess.Queries[0])
	}
}

func TestRecorderNoDuplicateQueries(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONLStore(tmpDir, "test-agent")
	recorder := NewRecorder(store, "test-agent", "/tmp", "test-model")

	recorder.Initialize("test-session", "Test Session")

	// Record same query twice
	recorder.RecordQuery(context.Background(), "test-session", "same query")
	recorder.RecordQuery(context.Background(), "test-session", "same query")

	sess, _ := store.Load("test-session")
	if len(sess.Queries) != 1 {
		t.Errorf("Duplicate query should not be added, got %d", len(sess.Queries))
	}
}

func TestRecorderLazySessionIDGeneration(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONLStore(tmpDir, "lucybot")
	recorder := NewRecorder(store, "lucybot", "/tmp/test", "")

	// Before first message, no session should be created
	sessions, _ := store.List()
	initialCount := len(sessions)

	// Record first user message with empty sessionID
	// This should trigger lazy session ID generation
	msg := message.NewMsg("", "Hello, this is my first query", types.RoleUser)
	err := recorder.RecordMessage(context.Background(), "", msg)
	if err != nil {
		t.Fatalf("Failed to record message: %v", err)
	}

	// Verify session was created with 32-char ID
	sessions, _ = store.List()
	if len(sessions) != initialCount+1 {
		t.Errorf("Expected %d sessions, got %d", initialCount+1, len(sessions))
	}

	newSessionInfo := sessions[0]
	if len(newSessionInfo.ID) != 32 {
		t.Errorf("Expected 32-char session ID, got %d chars: %s", len(newSessionInfo.ID), newSessionInfo.ID)
	}

	// Load full session to verify FirstQuery was stored
	fullSession, err := store.Load(newSessionInfo.ID)
	if err != nil {
		t.Fatalf("Failed to load session: %v", err)
	}

	if fullSession.FirstQuery != "Hello, this is my first query" {
		t.Errorf("Expected FirstQuery 'Hello, this is my first query', got '%s'", fullSession.FirstQuery)
	}

	// Verify message was recorded
	messages, err := store.LoadMessages(newSessionInfo.ID)
	if err != nil {
		t.Fatalf("Failed to load messages: %v", err)
	}
	if len(messages) != 1 {
		t.Errorf("Expected 1 message, got %d", len(messages))
	}
}

func TestRecorderSetSessionIDForExistingSession(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONLStore(tmpDir, "test-agent")
	recorder := NewRecorder(store, "test-agent", "/tmp", "test-model")

	// Create a session with one message
	sessionID := "existing-session"
	recorder.Initialize(sessionID, "Existing Session")

	msg1 := message.NewMsg("", "First message", types.RoleUser)
	if err := recorder.RecordMessage(context.Background(), sessionID, msg1); err != nil {
		t.Fatalf("Failed to record first message: %v", err)
	}

	// Verify first message was recorded
	messages, _ := store.LoadMessages(sessionID)
	if len(messages) != 1 {
		t.Fatalf("Expected 1 message, got %d", len(messages))
	}

	// Now simulate session resumption by calling SetSessionID
	// This should NOT create a new session file
	recorder.SetSessionID(sessionID, "Existing Session")

	// Record a second message
	msg2 := message.NewMsg("", "Second message after resume", types.RoleUser)
	if err := recorder.RecordMessage(context.Background(), sessionID, msg2); err != nil {
		t.Fatalf("Failed to record second message: %v", err)
	}

	// Verify both messages are in the SAME session file
	messages, _ = store.LoadMessages(sessionID)
	if len(messages) != 2 {
		t.Errorf("Expected 2 messages in same session, got %d", len(messages))
	}

	if messages[0].Content != "First message" {
		t.Errorf("Expected first message 'First message', got '%s'", messages[0].Content)
	}
	if messages[1].Content != "Second message after resume" {
		t.Errorf("Expected second message 'Second message after resume', got '%s'", messages[1].Content)
	}

	// Verify no duplicate session files were created
	sessions, _ := store.List()
	sessionCount := 0
	for _, sess := range sessions {
		if sess.ID == sessionID {
			sessionCount++
		}
	}
	if sessionCount != 1 {
		t.Errorf("Expected 1 session file, found %d", sessionCount)
	}
}

func TestRecorderSetSessionIDForNewSession(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONLStore(tmpDir, "test-agent")
	recorder := NewRecorder(store, "test-agent", "/tmp", "test-model")

	// Initialize with first session
	session1 := "session-1"
	recorder.Initialize(session1, "Session 1")
	msg1 := message.NewMsg("", "Message in session 1", types.RoleUser)
	recorder.RecordMessage(context.Background(), session1, msg1)

	// Switch to a NEW session (doesn't exist yet)
	session2 := "session-2"
	recorder.SetSessionID(session2, "Session 2")

	// Record to the new session
	msg2 := message.NewMsg("", "Message in session 2", types.RoleUser)
	if err := recorder.RecordMessage(context.Background(), session2, msg2); err != nil {
		t.Fatalf("Failed to record to new session: %v", err)
	}

	// Verify both sessions exist separately
	messages1, _ := store.LoadMessages(session1)
	messages2, _ := store.LoadMessages(session2)

	if len(messages1) != 1 {
		t.Errorf("Expected 1 message in session 1, got %d", len(messages1))
	}
	if len(messages2) != 1 {
		t.Errorf("Expected 1 message in session 2, got %d", len(messages2))
	}

	if messages1[0].Content != "Message in session 1" {
		t.Errorf("Session 1 has wrong content: %s", messages1[0].Content)
	}
	if messages2[0].Content != "Message in session 2" {
		t.Errorf("Session 2 has wrong content: %s", messages2[0].Content)
	}
}

func TestRecorderNonUserMessageFirst(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONLStore(tmpDir, "lucybot")
	recorder := NewRecorder(store, "lucybot", "/work/dir", "gpt-4o")

	// Record an assistant message first
	// This should NOT create a session yet - it will be buffered
	assistantMsg := message.NewMsg("lucybot", "Hello from assistant", types.RoleAssistant)
	if err := recorder.RecordMessage(context.Background(), "", assistantMsg); err != nil {
		t.Fatalf("RecordMessage failed: %v", err)
	}

	// Verify session ID was NOT generated yet (waiting for first user message)
	if recorder.GetSessionID() != "" {
		t.Fatal("Expected session ID to be empty until first user message")
	}

	// Verify no session file exists yet
	sessions, _ := store.List()
	if len(sessions) != 0 {
		t.Fatalf("Expected 0 sessions before first user message, got %d", len(sessions))
	}

	// Now record a user message - this should trigger session creation
	userQuery := "How can I help you today?"
	userMsg := message.NewMsg("", userQuery, types.RoleUser)
	if err := recorder.RecordMessage(context.Background(), "", userMsg); err != nil {
		t.Fatalf("RecordMessage failed: %v", err)
	}

	// Verify session ID was generated from the USER message
	sessionID := recorder.GetSessionID()
	if sessionID == "" {
		t.Fatal("Expected session ID to be generated after first user message")
	}

	// Verify session ID is a valid 32-char hex string
	if len(sessionID) != 32 {
		t.Errorf("Expected 32-char session ID, got %d chars", len(sessionID))
	}

	// Verify the session file has a proper name format (not lucybot_.jsonl)
	expectedPath := fmt.Sprintf("%s/lucybot_%s.jsonl", tmpDir, sessionID)
	if _, err := os.Stat(expectedPath); os.IsNotExist(err) {
		t.Errorf("Expected session file at %s", expectedPath)
	}

	// Verify the bad format file doesn't exist
	badPath := fmt.Sprintf("%s/lucybot_.jsonl", tmpDir)
	if _, err := os.Stat(badPath); err == nil {
		t.Error("Found malformed session file lucybot_.jsonl - this should not exist")
	}

	// Load the session and verify FirstQuery is the USER message, not assistant
	sess, err := store.Load(sessionID)
	if err != nil {
		t.Fatalf("Failed to load session: %v", err)
	}

	if sess.FirstQuery != userQuery {
		t.Errorf("Expected FirstQuery to be '%s', got '%s'", userQuery, sess.FirstQuery)
	}

	// Verify both messages were recorded: assistant (buffered) then user
	messages, err := store.LoadMessages(sessionID)
	if err != nil {
		t.Fatalf("Failed to load messages: %v", err)
	}

	if len(messages) != 2 {
		t.Fatalf("Expected 2 messages, got %d", len(messages))
	}

	// First message should be the assistant message
	if messages[0].Role != string(types.RoleAssistant) {
		t.Errorf("Expected first message role 'assistant', got '%s'", messages[0].Role)
	}
	if messages[0].Content != "Hello from assistant" {
		t.Errorf("Expected first message content 'Hello from assistant', got '%s'", messages[0].Content)
	}

	// Second message should be the user message
	if messages[1].Role != string(types.RoleUser) {
		t.Errorf("Expected second message role 'user', got '%s'", messages[1].Role)
	}
	if messages[1].Content != userQuery {
		t.Errorf("Expected second message content '%s', got '%s'", userQuery, messages[1].Content)
	}
}

func TestRecorderSessionNameFallsBackToFirstQuery(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONLStore(tmpDir, "lucybot")
	recorder := NewRecorder(store, "lucybot", "/tmp/test", "")

	// Don't call Initialize - simulate lazy session creation
	// Record first user message - this should generate session ID and set name from query
	firstQuery := "How do I implement a session picker in Go?"
	msg := message.NewMsg("", firstQuery, types.RoleUser)
	err := recorder.RecordMessage(context.Background(), "", msg)
	if err != nil {
		t.Fatalf("Failed to record message: %v", err)
	}

	// Get the generated session ID
	sessionID := recorder.GetSessionID()
	if sessionID == "" {
		t.Fatal("Expected session ID to be generated")
	}

	// Load the session and verify Name is set from first query
	sess, err := store.Load(sessionID)
	if err != nil {
		t.Fatalf("Failed to load session: %v", err)
	}

	if sess.Name != firstQuery {
		t.Errorf("Expected session Name to be '%s', got '%s'", firstQuery, sess.Name)
	}

	if sess.FirstQuery != firstQuery {
		t.Errorf("Expected session FirstQuery to be '%s', got '%s'", firstQuery, sess.FirstQuery)
	}
}

func TestRecorderSessionNameWithExplicitName(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONLStore(tmpDir, "lucybot")
	recorder := NewRecorder(store, "lucybot", "/tmp/test", "")

	// Initialize with explicit name
	explicitName := "My Custom Session Name"
	recorder.Initialize("test-session-id", explicitName)

	// Record a message
	msg := message.NewMsg("", "This is my first query", types.RoleUser)
	err := recorder.RecordMessage(context.Background(), "test-session-id", msg)
	if err != nil {
		t.Fatalf("Failed to record message: %v", err)
	}

	// Load the session and verify Name is the explicit name, not the query
	sess, err := store.Load("test-session-id")
	if err != nil {
		t.Fatalf("Failed to load session: %v", err)
	}

	if sess.Name != explicitName {
		t.Errorf("Expected session Name to be '%s', got '%s'", explicitName, sess.Name)
	}

	// FirstQuery is only set during lazy initialization (when no sessionID is provided)
	// In this case, we provided an explicit sessionID, so FirstQuery remains empty
	if sess.FirstQuery != "" {
		t.Errorf("Expected session FirstQuery to be empty (not lazy init), got '%s'", sess.FirstQuery)
	}
}

func TestRecorderPreservesThinkingBlocks(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONLStore(tmpDir, "test-agent")
	recorder := NewRecorder(store, "test-agent", "/tmp", "test-model")

	sessionID := "thinking-session"
	if err := recorder.Initialize(sessionID, "Thinking Session"); err != nil {
		t.Fatalf("Initialize failed: %v", err)
	}

	msg := message.NewMsg("assistant", []message.ContentBlock{
		&message.ThinkingBlock{Thinking: "I should inspect the codebase first."},
		&message.TextBlock{Text: "I will start by checking the recorder path."},
	}, types.RoleAssistant)

	if err := recorder.RecordMessage(context.Background(), sessionID, msg); err != nil {
		t.Fatalf("RecordMessage failed: %v", err)
	}

	messages, err := store.LoadMessages(sessionID)
	if err != nil {
		t.Fatalf("LoadMessages failed: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("Expected 1 message, got %d", len(messages))
	}

	content, ok := messages[0].Content.(string)
	if !ok {
		t.Fatalf("Expected persisted content to be string JSON, got %T", messages[0].Content)
	}
	if !strings.Contains(content, "\"thinking\":\"I should inspect the codebase first.\"") {
		t.Fatalf("Expected persisted content to include thinking block, got: %s", content)
	}
	if !strings.Contains(content, "\"text\":\"I will start by checking the recorder path.\"") {
		t.Fatalf("Expected persisted content to include text block, got: %s", content)
	}
}

func TestRecorderRecordQuerySkipsEmptySessionID(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONLStore(tmpDir, "test-agent")
	recorder := NewRecorder(store, "test-agent", "/tmp", "test-model")

	// This can happen right after /clear when session is reset to lazy mode.
	if err := recorder.RecordQuery(context.Background(), "", "who are you"); err != nil {
		t.Fatalf("RecordQuery failed: %v", err)
	}

	// No session files should be created for empty session ID.
	sessions, err := store.List()
	if err != nil {
		t.Fatalf("List failed: %v", err)
	}
	if len(sessions) != 0 {
		t.Fatalf("Expected 0 sessions, got %d", len(sessions))
	}
}
