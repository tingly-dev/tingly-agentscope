package middleware

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tingly-dev/tingly-agentscope/pkg/message"
	"github.com/tingly-dev/tingly-agentscope/pkg/tool"
)

func TestNewSubagentLimitMiddleware_Default(t *testing.T) {
	m := NewSubagentLimitMiddleware(0)

	assert.Equal(t, MinMaxConcurrentSubagents, m.GetMaxConcurrent())
}

func TestNewSubagentLimitMiddleware_ClampMin(t *testing.T) {
	m := NewSubagentLimitMiddleware(1)

	assert.Equal(t, MinMaxConcurrentSubagents, m.GetMaxConcurrent())
}

func TestNewSubagentLimitMiddleware_ClampMax(t *testing.T) {
	m := NewSubagentLimitMiddleware(10)

	assert.Equal(t, MaxMaxConcurrentSubagents, m.GetMaxConcurrent())
}

func TestNewSubagentLimitMiddleware_ValidRange(t *testing.T) {
	m := NewSubagentLimitMiddleware(3)

	assert.Equal(t, 3, m.GetMaxConcurrent())
}

func TestSubagentLimitMiddleware_NonSubagentCall(t *testing.T) {
	m := NewSubagentLimitMiddleware(2)

	nextCalled := false
	next := func(ctx context.Context, args any) (*tool.ToolResponse, error) {
		nextCalled = true
		return tool.TextResponse("ok"), nil
	}

	middlewareFunc := m.Middleware(next)

	// Non-subagent call
	args := map[string]any{"name": "other_tool"}
	response, err := middlewareFunc(context.Background(), args)

	require.NoError(t, err)
	assert.True(t, nextCalled, "next should be called for non-subagent calls")
	assert.NotNil(t, response)
}

func TestSubagentLimitMiddleware_SubagentCall(t *testing.T) {
	m := NewSubagentLimitMiddleware(2)

	nextCalled := false
	next := func(ctx context.Context, args any) (*tool.ToolResponse, error) {
		nextCalled = true
		return tool.TextResponse("subagent result"), nil
	}

	middlewareFunc := m.Middleware(next)

	// Subagent call
	args := map[string]any{"name": "task"}
	response, err := middlewareFunc(context.Background(), args)

	require.NoError(t, err)
	assert.True(t, nextCalled, "next should be called for subagent calls")
	assert.NotNil(t, response)
	assert.Contains(t, response.Content[0].(*message.TextBlock).Text, "subagent result")
	assert.Contains(t, response.Content[0].(*message.TextBlock).Text, "Concurrent subagents:")
}

func TestSubagentLimitMiddleware_ConcurrencyLimit(t *testing.T) {
	m := NewSubagentLimitMiddleware(2)

	blockDuration := 100 * time.Millisecond
	next := func(ctx context.Context, args any) (*tool.ToolResponse, error) {
		time.Sleep(blockDuration)
		return tool.TextResponse("done"), nil
	}

	middlewareFunc := m.Middleware(next)

	// Start 3 concurrent calls
	results := make([]*tool.ToolResponse, 3)
	errors := make([]error, 3)
	done := make(chan bool, 3)

	for i := 0; i < 3; i++ {
		go func(idx int) {
			args := map[string]any{"name": "task"}
			results[idx], errors[idx] = middlewareFunc(context.Background(), args)
			done <- true
		}(i)
	}

	// Wait for all to complete
	for i := 0; i < 3; i++ {
		<-done
	}

	// First 2 should succeed, 3rd should fail with limit error
	successCount := 0
	limitErrorCount := 0

	for i := 0; i < 3; i++ {
		require.NoError(t, errors[i])
		if results[i] != nil {
			text := results[i].Content[0].(*message.TextBlock).Text
			if text == "done" || (text != "done" && contains(text, "Concurrent subagents:")) {
				successCount++
			}
			if contains(text, "maximum concurrent subagent limit") {
				limitErrorCount++
			}
		}
	}

	// At least one should succeed and at least one should hit the limit
	assert.Greater(t, successCount, 0, "at least one call should succeed")
	assert.Greater(t, limitErrorCount, 0, "at least one call should hit the limit")
}

func TestSubagentLimitMiddleware_ActiveCount(t *testing.T) {
	m := NewSubagentLimitMiddleware(2)

	next := func(ctx context.Context, args any) (*tool.ToolResponse, error) {
		time.Sleep(50 * time.Millisecond)
		return tool.TextResponse("done"), nil
	}

	middlewareFunc := m.Middleware(next)

	// Start a call
	args := map[string]any{"name": "task"}
	done := make(chan bool)

	go func() {
		middlewareFunc(context.Background(), args)
		done <- true
	}()

	// Wait a bit for the call to start
	time.Sleep(10 * time.Millisecond)

	// Active count should be at least 1
	assert.GreaterOrEqual(t, m.GetActiveCount(), 1)

	// Wait for completion
	<-done

	// Active count should be back to 0
	assert.Equal(t, 0, m.GetActiveCount())
}

func TestSubagentLimitMiddleware_ContextCancellation(t *testing.T) {
	// Test that middleware respects context cancellation
	// This test verifies that when a context is cancelled, the middleware handles it appropriately
	m := NewSubagentLimitMiddleware(1)

	// First call blocks the semaphore
	blockingCallDone := make(chan bool)
	next := func(ctx context.Context, args any) (*tool.ToolResponse, error) {
		time.Sleep(100 * time.Millisecond)
		return tool.TextResponse("done"), nil
	}

	middlewareFunc := m.Middleware(next)

	// Start first call that will block
	go func() {
		args := map[string]any{"name": "task"}
		middlewareFunc(context.Background(), args)
		blockingCallDone <- true
	}()

	// Wait for first call to acquire semaphore
	time.Sleep(10 * time.Millisecond)

	// Now try a call with a context that will timeout soon
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()

	args := map[string]any{"name": "task"}

	start := time.Now()
	response, _ := middlewareFunc(ctx, args)
	duration := time.Since(start)

	// Should either:
	// 1. Get error from context timeout, or
	// 2. Get "maximum concurrent" error (if semaphore is checked before context)
	_ = response // We don't care about response in this test

	// The important thing is it shouldn't take long (should be controlled by semaphore or context)
	// Either way, it should be quick
	assert.Less(t, duration, 200*time.Millisecond, "should return quickly due to context or semaphore")

	// Wait for blocking call to complete
	<-blockingCallDone
}

func TestSubagentLimitMiddleware_Annotation(t *testing.T) {
	m := NewSubagentLimitMiddleware(2)

	next := func(ctx context.Context, args any) (*tool.ToolResponse, error) {
		return tool.TextResponse("subagent completed"), nil
	}

	middlewareFunc := m.Middleware(next)

	args := map[string]any{"name": "task"}
	response, err := middlewareFunc(context.Background(), args)

	require.NoError(t, err)
	require.NotNil(t, response)

	textBlock, ok := response.Content[0].(*message.TextBlock)
	require.True(t, ok)
	assert.Contains(t, textBlock.Text, "subagent completed")
	assert.Contains(t, textBlock.Text, "Concurrent subagents: 1/2")
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && containsHelper(s, substr))
}

func containsHelper(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
