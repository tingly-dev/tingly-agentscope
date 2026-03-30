package subagent

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMultiAgentIntegration tests the complete multi-agent system integration
func TestMultiAgentIntegration(t *testing.T) {
	// Create registry and register subagents
	registry := NewRegistry()

	// Register a custom subagent
	err := registry.Register(&SubagentConfig{
		Name:        "integration-test",
		Description: "Integration test subagent",
		SystemPrompt: "You are an integration test subagent",
		Model:           "inherit",
		MaxTurns:        10,
		TimeoutSeconds:  60,
		Tools:           []string{"read", "write"},
		DisallowedTools: []string{"task"},
	})
	require.NoError(t, err)

	// Verify subagent is registered
	assert.True(t, registry.Has("integration-test"))
	// Note: NewRegistry() doesn't include built-ins, only GetRegistry() does

	// Create executor
	executor := NewSubagentExecutor(DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	// Verify executor is running
	assert.True(t, executor.IsRunning())

	// Test synchronous execution
	config, exists := registry.Get("integration-test")
	require.True(t, exists)

	ctx := context.Background()
	result, err := executor.Execute(ctx, config, "Test task")
	require.NoError(t, err)
	require.NotNil(t, result)
	assert.Equal(t, StatusCompleted, result.GetStatus())

	// Test asynchronous execution
	taskID, err := executor.ExecuteAsync(ctx, config, "Async test task")
	require.NoError(t, err)
	assert.NotEmpty(t, taskID)

	// Wait for async execution
	time.Sleep(200 * time.Millisecond)

	asyncResult, ok := executor.GetResult(taskID)
	assert.True(t, ok)
	assert.NotNil(t, asyncResult)
	assert.Equal(t, StatusCompleted, asyncResult.GetStatus())

	// Verify executor can track active tasks
	assert.Equal(t, 0, executor.GetActiveTasks())
}

// TestMultiAgentPromptIntegration tests prompt building integration
func TestMultiAgentPromptIntegration(t *testing.T) {
	// Create registry
	registry := NewRegistry()

	// Register test subagents
	subagents := []*SubagentConfig{
		{
			Name:        "test1",
			Description: "First test subagent",
			SystemPrompt: "Test 1",
			Model:           "inherit",
			MaxTurns:        20,
			TimeoutSeconds:  120,
			Tools:           []string{"read"},
			DisallowedTools: []string{"task"},
		},
		{
			Name:        "test2",
			Description: "Second test subagent",
			SystemPrompt: "Test 2",
			Model:           "inherit",
			MaxTurns:        30,
			TimeoutSeconds:  180,
			Tools:           nil, // All tools
			DisallowedTools: []string{"task"},
		},
	}

	for _, config := range subagents {
		err := registry.Register(config)
		require.NoError(t, err)
	}

	// Build prompt section
	promptSection := BuildSubagentSection(registry, 3)

	// Verify prompt contains all expected information
	assert.Contains(t, promptSection, "3 concurrent subagent")
	assert.Contains(t, promptSection, "### test1")
	assert.Contains(t, promptSection, "First test subagent")
	assert.Contains(t, promptSection, "### test2")
	assert.Contains(t, promptSection, "Second test subagent")
	assert.Contains(t, promptSection, "Subagent Workflow")

	// Build complete system prompt
	basePrompt := "You are a helpful assistant."
	systemPrompt := BuildSubagentSystemPrompt(basePrompt, registry, 3)

	assert.Contains(t, systemPrompt, basePrompt)
	assert.Contains(t, systemPrompt, promptSection)
}

// TestMultiAgentConcurrencyIntegration tests concurrent subagent execution
func TestMultiAgentConcurrencyIntegration(t *testing.T) {
	// Create registry
	registry := NewRegistry()

	// Register test subagent
	err := registry.Register(&SubagentConfig{
		Name:        "concurrent-test",
		Description: "Concurrent test subagent",
		SystemPrompt: "Test",
		Model:           "inherit",
		MaxTurns:        10,
		TimeoutSeconds:  60,
		DisallowedTools: []string{"task"},
	})
	require.NoError(t, err)

	// Create executor
	executor := NewSubagentExecutor(DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	ctx := context.Background()
	config, _ := registry.Get("concurrent-test")

	// Start multiple async tasks
	taskIDs := make([]string, 5)
	for i := 0; i < 5; i++ {
		taskID, err := executor.ExecuteAsync(ctx, config, "Concurrent task")
		require.NoError(t, err)
		taskIDs[i] = taskID
	}

	// Wait for all tasks to complete
	time.Sleep(500 * time.Millisecond)

	// Verify all tasks completed
	for _, taskID := range taskIDs {
		result, ok := executor.GetResult(taskID)
		assert.True(t, ok)
		assert.NotNil(t, result)
		assert.Equal(t, StatusCompleted, result.GetStatus())
	}

	// Verify no active tasks remain
	assert.Equal(t, 0, executor.GetActiveTasks())
}

// TestMultiAgentResultTracking tests subagent result tracking
func TestMultiAgentResultTracking(t *testing.T) {
	// Create registry and executor
	registry := NewRegistry()
	executor := NewSubagentExecutor(DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	// Register test subagent
	err := registry.Register(&SubagentConfig{
		Name:        "tracking-test",
		Description: "Tracking test",
		SystemPrompt: "Test",
		Model:           "inherit",
		MaxTurns:        10,
		TimeoutSeconds:  60,
		DisallowedTools: []string{"task"},
	})
	require.NoError(t, err)

	ctx := context.Background()
	config, _ := registry.Get("tracking-test")

	// Execute task
	result, err := executor.Execute(ctx, config, "Tracking test")
	require.NoError(t, err)

	// Verify result fields
	assert.NotEmpty(t, result.TaskID)
	assert.NotEmpty(t, result.TraceID)
	assert.NotEmpty(t, result.Result)
	assert.NotNil(t, result.StartedAt)
	assert.NotNil(t, result.CompletedAt)

	// Test JSON serialization
	jsonData, err := result.ToJSON()
	require.NoError(t, err)
	assert.NotEmpty(t, jsonData)
}

// TestMultiAgentConfigCloning tests subagent config cloning
func TestMultiAgentConfigCloning(t *testing.T) {
	// Create base config
	baseConfig := &SubagentConfig{
		Name:            "base",
		Description:     "Base config",
		SystemPrompt:    "Base prompt",
		Model:           "inherit",
		MaxTurns:        50,
		TimeoutSeconds:  900,
		Tools:           []string{"read", "write"},
		DisallowedTools: []string{"task"},
	}

	// Clone with overrides
	overrides := map[string]interface{}{
		"max_turns": 100,
		"system_prompt": "Overridden prompt",
	}

	cloned := baseConfig.Clone(overrides)

	// Verify original is unchanged
	assert.Equal(t, 50, baseConfig.MaxTurns)
	assert.Equal(t, "Base prompt", baseConfig.SystemPrompt)

	// Verify clone has overrides
	assert.Equal(t, 100, cloned.MaxTurns)
	assert.Equal(t, "Overridden prompt", cloned.SystemPrompt)

	// Verify non-overridden fields are copied
	assert.Equal(t, "base", cloned.Name)
	assert.Equal(t, "Base config", cloned.Description)
}
