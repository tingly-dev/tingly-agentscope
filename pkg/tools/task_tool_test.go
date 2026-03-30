package tools

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tingly-dev/tingly-agentscope/pkg/message"
	"github.com/tingly-dev/tingly-agentscope/pkg/subagent"
	"github.com/tingly-dev/tingly-agentscope/pkg/tool"
)

// getTextContent extracts text from a ContentBlock
func getTextContent(block message.ContentBlock) string {
	if tb, ok := block.(*message.TextBlock); ok {
		return tb.Text
	}
	return ""
}

func TestTaskTool_Call_Success(t *testing.T) {
	// Create registry and executor
	registry := subagent.NewRegistry()
	executor := subagent.NewSubagentExecutor(subagent.DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	// Register a test subagent
	err := registry.Register(&subagent.SubagentConfig{
		Name:        "test-subagent",
		Description: "Test subagent for testing",
		SystemPrompt: "You are a test subagent",
		Model:           "inherit",
		MaxTurns:        10,
		TimeoutSeconds:  60,
		DisallowedTools: []string{"task"},
	})
	require.NoError(t, err)

	// Create task tool
	taskTool := TaskTool(registry, executor)

	// Test call
	ctx := context.Background()
	args := &TaskToolArgs{
		Description:  "Test task",
		Prompt:       "Hello from task tool",
		SubagentType: "test-subagent",
		MaxTurns:     5,
	}

	response, err := taskTool.Call(ctx, args)
	require.NoError(t, err)
	require.NotNil(t, response)
	assert.NotEmpty(t, response.Content)
	assert.True(t, response.IsLast)
}

func TestTaskTool_Call_DefaultSubagent(t *testing.T) {
	// Create registry and executor
	registry := subagent.GetRegistry() // Use global registry with built-ins
	executor := subagent.NewSubagentExecutor(subagent.DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	// Create task tool
	taskTool := TaskTool(registry, executor)

	// Test call with default subagent (general-purpose)
	ctx := context.Background()
	args := &TaskToolArgs{
		Prompt: "Test with default subagent",
	}

	response, err := taskTool.Call(ctx, args)
	require.NoError(t, err)
	require.NotNil(t, response)
	assert.NotEmpty(t, response.Content)
}

func TestTaskTool_Call_MissingPrompt(t *testing.T) {
	// Create registry and executor
	registry := subagent.NewRegistry()
	executor := subagent.NewSubagentExecutor(subagent.DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	// Create task tool
	taskTool := TaskTool(registry, executor)

	// Test call without prompt
	ctx := context.Background()
	args := &TaskToolArgs{
		Description: "Test task",
	}

	response, err := taskTool.Call(ctx, args)
	require.NoError(t, err)
	require.NotNil(t, response)
	assert.NotEmpty(t, response.Content)
	textContent := getTextContent(response.Content[0])
	assert.Contains(t, textContent, "Error: 'prompt' is required")
}

func TestTaskTool_Call_InvalidSubagentType(t *testing.T) {
	// Create registry and executor
	registry := subagent.NewRegistry()
	executor := subagent.NewSubagentExecutor(subagent.DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	// Create task tool
	taskTool := TaskTool(registry, executor)

	// Test call with non-existent subagent
	ctx := context.Background()
	args := &TaskToolArgs{
		Prompt:       "Test",
		SubagentType: "non-existent-subagent",
	}

	response, err := taskTool.Call(ctx, args)
	require.NoError(t, err)
	require.NotNil(t, response)
	textContent := getTextContent(response.Content[0])
	assert.Contains(t, textContent, "Error: subagent type 'non-existent-subagent' not found")
}

func TestTaskTool_Call_WithMaxTurnsOverride(t *testing.T) {
	// Create registry and executor
	registry := subagent.NewRegistry()
	executor := subagent.NewSubagentExecutor(subagent.DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	// Register a test subagent with default MaxTurns
	err := registry.Register(&subagent.SubagentConfig{
		Name:        "turns-test",
		Description: "Test max turns override",
		SystemPrompt: "Test subagent",
		Model:           "inherit",
		MaxTurns:        10,
		TimeoutSeconds:  60,
		DisallowedTools: []string{"task"},
	})
	require.NoError(t, err)

	// Create task tool
	taskTool := TaskTool(registry, executor)

	// Test call with MaxTurns override
	ctx := context.Background()
	args := &TaskToolArgs{
		Prompt:       "Test max turns",
		SubagentType: "turns-test",
		MaxTurns:     3, // Override default
	}

	response, err := taskTool.Call(ctx, args)
	require.NoError(t, err)
	require.NotNil(t, response)
	assert.NotEmpty(t, response.Content)
}

func TestTaskTool_Call_ExecutorNotRunning(t *testing.T) {
	// Create registry and executor
	registry := subagent.NewRegistry()
	executor := subagent.NewSubagentExecutor(subagent.DefaultExecutorConfig())
	// Don't start executor

	// Register a test subagent
	err := registry.Register(&subagent.SubagentConfig{
		Name:        "not-running-test",
		Description: "Test",
		SystemPrompt: "Test",
		Model:           "inherit",
		MaxTurns:        10,
		TimeoutSeconds:  60,
		DisallowedTools: []string{"task"},
	})
	require.NoError(t, err)

	// Create task tool
	taskTool := TaskTool(registry, executor)

	// Test call with executor not running
	ctx := context.Background()
	args := &TaskToolArgs{
		Prompt:       "Test",
		SubagentType: "not-running-test",
	}

	response, err := taskTool.Call(ctx, args)
	require.NoError(t, err)
	require.NotNil(t, response)
	textContent := getTextContent(response.Content[0])
	assert.Contains(t, textContent, "Error executing subagent task")
	assert.Contains(t, textContent, "not running")
}

func TestRegisterTaskTool(t *testing.T) {
	// Create toolkit
	tk := tool.NewToolkit()

	// Create registry and executor
	registry := subagent.NewRegistry()
	executor := subagent.NewSubagentExecutor(subagent.DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	// Register task tool
	err := RegisterTaskTool(tk, registry, executor)
	require.NoError(t, err)

	// Verify tool is registered
	schemas := tk.GetSchemas()
	require.Len(t, schemas, 1)

	taskSchema := schemas[0]
	assert.Equal(t, "task", taskSchema.Function.Name)
	assert.NotEmpty(t, taskSchema.Function.Description)

	// Verify parameters
	params := taskSchema.Function.Parameters
	assert.Equal(t, "object", params["type"])

	props, ok := params["properties"].(map[string]any)
	require.True(t, ok)
	assert.Contains(t, props, "description")
	assert.Contains(t, props, "prompt")
	assert.Contains(t, props, "subagent_type")
	assert.Contains(t, props, "max_turns")
}

func TestTaskTool_ResultFormatting(t *testing.T) {
	// Create registry and executor
	registry := subagent.NewRegistry()
	executor := subagent.NewSubagentExecutor(subagent.DefaultExecutorConfig())
	executor.Start()
	defer executor.Stop()

	// Register a test subagent
	err := registry.Register(&subagent.SubagentConfig{
		Name:        "format-test",
		Description: "Test result formatting",
		SystemPrompt: "Test subagent",
		Model:           "inherit",
		MaxTurns:        10,
		TimeoutSeconds:  60,
		DisallowedTools: []string{"task"},
	})
	require.NoError(t, err)

	// Create task tool
	taskTool := TaskTool(registry, executor)

	// Test call
	ctx := context.Background()
	args := &TaskToolArgs{
		Prompt:       "Test formatting",
		SubagentType: "format-test",
	}

	response, err := taskTool.Call(ctx, args)
	require.NoError(t, err)
	require.NotNil(t, response)

	// Verify response format
	contentText := getTextContent(response.Content[0])
	assert.Contains(t, contentText, "Task completed:")
	assert.Contains(t, contentText, "Status:")
	assert.Contains(t, contentText, "completed")
}
