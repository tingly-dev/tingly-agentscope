package middleware

import (
	"context"
	"fmt"
	"sync"

	"github.com/tingly-dev/tingly-agentscope/pkg/message"
	"github.com/tingly-dev/tingly-agentscope/pkg/tool"
)

const (
	// DefaultMaxConcurrentSubagents is the default maximum number of concurrent subagents
	DefaultMaxConcurrentSubagents = 2
	// MinMaxConcurrentSubagents is the minimum allowed value for max concurrent subagents
	MinMaxConcurrentSubagents = 2
	// MaxMaxConcurrentSubagents is the maximum allowed value for max concurrent subagents
	MaxMaxConcurrentSubagents = 4
)

// SubagentLimitMiddleware limits the number of concurrent subagent executions
type SubagentLimitMiddleware struct {
	maxConcurrent int
	semaphore     chan struct{}
	mu            sync.RWMutex
	activeCount   int
}

// NewSubagentLimitMiddleware creates a new subagent limit middleware
// The maxConcurrent parameter is clamped to the range [2, 4]
func NewSubagentLimitMiddleware(maxConcurrent int) *SubagentLimitMiddleware {
	// Clamp to allowed range
	if maxConcurrent < MinMaxConcurrentSubagents {
		maxConcurrent = MinMaxConcurrentSubagents
	}
	if maxConcurrent > MaxMaxConcurrentSubagents {
		maxConcurrent = MaxMaxConcurrentSubagents
	}

	return &SubagentLimitMiddleware{
		maxConcurrent: maxConcurrent,
		semaphore:     make(chan struct{}, maxConcurrent),
	}
}

// Middleware implements the middleware function interface
func (m *SubagentLimitMiddleware) Middleware(next tool.CallFunc) tool.CallFunc {
	return func(ctx context.Context, args any) (*tool.ToolResponse, error) {
		// Check if this is a subagent call (tool name "task")
		// We need to inspect the args to determine this
		if !m.isSubagentCall(args) {
			return next(ctx, args)
		}

		// Try to acquire semaphore
		select {
		case m.semaphore <- struct{}{}:
			// Acquired
			m.mu.Lock()
			m.activeCount++
			currentActive := m.activeCount
			m.mu.Unlock()

			// Release semaphore when done
			defer func() {
				<-m.semaphore
				m.mu.Lock()
				m.activeCount--
				m.mu.Unlock()
			}()

			// Add context about concurrency limit
			response, err := next(ctx, args)
			if err != nil {
				return response, err
			}

			// Add concurrency info to response if successful
			if response != nil && currentActive > 0 {
				response = m.annotateResponse(response, currentActive)
			}

			return response, nil

		case <-ctx.Done():
			// Context cancelled while waiting
			return tool.TextResponse("Error: subagent execution cancelled due to concurrency limit"), ctx.Err()

		default:
			// Would block - all slots are taken
			return tool.TextResponse(fmt.Sprintf("Error: maximum concurrent subagent limit (%d) reached. Please wait for existing subagents to complete.", m.maxConcurrent)), nil
		}
	}
}

// isSubagentCall checks if the call is for a subagent
func (m *SubagentLimitMiddleware) isSubagentCall(args any) bool {
	// Check if args contains a tool_use block or similar
	// For now, we'll check if it's a map with "name" key equal to "task"
	if m, ok := args.(map[string]any); ok {
		if name, exists := m["name"]; exists {
			if nameStr, ok := name.(string); ok {
				return nameStr == "task"
			}
		}
	}
	return false
}

// annotateResponse adds concurrency information to the response
func (m *SubagentLimitMiddleware) annotateResponse(response *tool.ToolResponse, activeCount int) *tool.ToolResponse {
	if response == nil || len(response.Content) == 0 {
		return response
	}

	// Get the first content block
	block := response.Content[0]

	// If it's a text block, append concurrency info
	if tb, ok := block.(*message.TextBlock); ok {
		tb.Text = fmt.Sprintf("%s\n[Concurrent subagents: %d/%d]", tb.Text, activeCount, m.maxConcurrent)
	}

	return response
}

// GetActiveCount returns the current number of active subagent executions
func (m *SubagentLimitMiddleware) GetActiveCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.activeCount
}

// GetMaxConcurrent returns the maximum concurrent subagents allowed
func (m *SubagentLimitMiddleware) GetMaxConcurrent() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.maxConcurrent
}
