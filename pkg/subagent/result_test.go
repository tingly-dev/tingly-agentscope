package subagent

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNewSubagentResult(t *testing.T) {
	result := NewSubagentResult("task-123", "trace-456")
	assert.Equal(t, "task-123", result.TaskID)
	assert.Equal(t, "trace-456", result.TraceID)
	assert.Equal(t, StatusPending, result.Status)
	assert.NotNil(t, result.StartedAt)
}

func TestSubagentResultStatusTransitions(t *testing.T) {
	result := NewSubagentResult("task-123", "trace-456")

	// Running
	result.SetStatus(StatusRunning)
	assert.Equal(t, StatusRunning, result.GetStatus())

	// Completed
	result.SetResult("Final output")
	assert.Equal(t, StatusCompleted, result.GetStatus())
	assert.Equal(t, "Final output", result.Result)
	assert.NotNil(t, result.CompletedAt)
}

func TestSubagentResultIsTerminal(t *testing.T) {
	tests := []struct {
		status   SubagentStatus
		expected bool
	}{
		{StatusPending, false},
		{StatusRunning, false},
		{StatusCompleted, true},
		{StatusFailed, true},
		{StatusTimedOut, true},
	}

	for _, tt := range tests {
		result := NewSubagentResult("task", "trace")
		result.SetStatus(tt.status)
		assert.Equal(t, tt.expected, result.IsTerminal())
	}
}

func TestSubagentResultAddAIMessage(t *testing.T) {
	result := NewSubagentResult("task", "trace")

	msg := AIMessage{
		ID:      "msg-1",
		Role:    "assistant",
		Content: "Hello",
	}

	result.AddAIMessage(msg)
	assert.Len(t, result.AIMessages, 1)
	assert.Equal(t, "Hello", result.AIMessages[0].Content)
}

func TestSubagentResultSetError(t *testing.T) {
	result := NewSubagentResult("task-123", "trace-456")

	// Set error with failed status
	result.SetError("Something went wrong", StatusFailed)
	assert.Equal(t, StatusFailed, result.GetStatus())
	assert.Equal(t, "Something went wrong", result.Error)
	assert.NotNil(t, result.CompletedAt)
}

func TestSubagentResultSetErrorTimedOut(t *testing.T) {
	result := NewSubagentResult("task-123", "trace-456")

	// Set error with timed_out status
	result.SetError("Timeout exceeded", StatusTimedOut)
	assert.Equal(t, StatusTimedOut, result.GetStatus())
	assert.Equal(t, "Timeout exceeded", result.Error)
	assert.NotNil(t, result.CompletedAt)
}

func TestSubagentResultToJSON(t *testing.T) {
	result := NewSubagentResult("task-123", "trace-456")
	result.SetStatus(StatusRunning)
	result.AddAIMessage(AIMessage{
		ID:      "msg-1",
		Role:    "user",
		Content: "Test message",
	})

	data, err := result.ToJSON()
	assert.NoError(t, err)
	assert.Contains(t, string(data), "task-123")
	assert.Contains(t, string(data), "running")
	assert.Contains(t, string(data), "Test message")
}

func TestSubagentResultThreadSafety(t *testing.T) {
	result := NewSubagentResult("task-123", "trace-456")

	// Concurrent writes
	done := make(chan bool)
	for i := 0; i < 10; i++ {
		go func(idx int) {
			result.AddAIMessage(AIMessage{
				ID:   "msg",
				Role: "user",
			})
			done <- true
		}(i)
	}

	// Wait for all goroutines
	for i := 0; i < 10; i++ {
		<-done
	}

	assert.Len(t, result.AIMessages, 10)
}

func TestSubagentResultInitialTimestamp(t *testing.T) {
	before := time.Now()
	result := NewSubagentResult("task-123", "trace-456")
	after := time.Now()

	assert.NotNil(t, result.StartedAt)
	assert.True(t, result.StartedAt.After(before) || result.StartedAt.Equal(before))
	assert.True(t, result.StartedAt.Before(after) || result.StartedAt.Equal(after))
}
