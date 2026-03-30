package subagent

import (
	"encoding/json"
	"sync"
	"time"
)

// SubagentStatus represents execution status
type SubagentStatus string

const (
	StatusPending   SubagentStatus = "pending"
	StatusRunning   SubagentStatus = "running"
	StatusCompleted SubagentStatus = "completed"
	StatusFailed    SubagentStatus = "failed"
	StatusTimedOut  SubagentStatus = "timed_out"
)

// AIMessage represents an AI message in the subagent conversation
type AIMessage struct {
	ID      string                 `json:"id"`
	Role    string                 `json:"role"`
	Content interface{}            `json:"content"` // string or []ContentBlock
	Metadata map[string]interface{} `json:"metadata,omitempty"`
}

// SubagentResult holds execution result and metadata
type SubagentResult struct {
	TaskID      string         `json:"task_id"`
	TraceID     string         `json:"trace_id"`
	Status      SubagentStatus `json:"status"`
	Result      string         `json:"result,omitempty"`
	Error       string         `json:"error,omitempty"`
	StartedAt   *time.Time     `json:"started_at,omitempty"`
	CompletedAt *time.Time     `json:"completed_at,omitempty"`
	AIMessages  []AIMessage    `json:"ai_messages,omitempty"`

	mu sync.RWMutex
}

// NewSubagentResult creates a new result with pending status
func NewSubagentResult(taskID, traceID string) *SubagentResult {
	now := time.Now()
	return &SubagentResult{
		TaskID:     taskID,
		TraceID:    traceID,
		Status:     StatusPending,
		StartedAt:  &now,
		AIMessages: make([]AIMessage, 0),
	}
}

// SetStatus updates the status thread-safely
func (r *SubagentResult) SetStatus(status SubagentStatus) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Status = status
}

// GetStatus returns the current status thread-safely
func (r *SubagentResult) GetStatus() SubagentStatus {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.Status
}

// AddAIMessage adds a message thread-safely
func (r *SubagentResult) AddAIMessage(msg AIMessage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.AIMessages = append(r.AIMessages, msg)
}

// SetResult sets the final result and marks completed
func (r *SubagentResult) SetResult(result string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Result = result
	r.Status = StatusCompleted
	now := time.Now()
	r.CompletedAt = &now
}

// SetError sets error and marks failed
func (r *SubagentResult) SetError(err string, status SubagentStatus) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.Error = err
	r.Status = status
	now := time.Now()
	r.CompletedAt = &now
}

// IsTerminal returns true if status is terminal (completed, failed, timed_out)
func (r *SubagentResult) IsTerminal() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.Status == StatusCompleted || r.Status == StatusFailed || r.Status == StatusTimedOut
}

// ToJSON serializes result to JSON
func (r *SubagentResult) ToJSON() ([]byte, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return json.Marshal(r)
}
