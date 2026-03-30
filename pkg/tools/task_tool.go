package tools

import (
	"context"
	"fmt"

	"github.com/tingly-dev/tingly-agentscope/pkg/subagent"
	"github.com/tingly-dev/tingly-agentscope/pkg/tool"
)

// TaskToolArgs defines the arguments for the Task tool
type TaskToolArgs struct {
	Description  string `json:"description" mapstructure:"description"`
	Prompt       string `json:"prompt" mapstructure:"prompt"`
	SubagentType string `json:"subagent_type,omitempty" mapstructure:"subagent_type"`
	MaxTurns     int    `json:"max_turns,omitempty" mapstructure:"max_turns"`
}

// TaskToolResult represents the result of a Task tool execution
type TaskToolResult struct {
	TaskID      string         `json:"task_id"`
	TraceID     string         `json:"trace_id"`
	Status      subagent.SubagentStatus `json:"status"`
	Result      string         `json:"result,omitempty"`
	Error       string         `json:"error,omitempty"`
}

// TaskTool creates a tool function that delegates tasks to subagents
func TaskTool(
	registry *subagent.Registry,
	executor *subagent.SubagentExecutor,
) *TaskToolImpl {
	return &TaskToolImpl{
		registry: registry,
		executor: executor,
	}
}

// TaskToolImpl implements the Task tool for delegating to subagents
type TaskToolImpl struct {
	registry *subagent.Registry
	executor *subagent.SubagentExecutor
}

// Call executes the Task tool
func (t *TaskToolImpl) Call(ctx context.Context, args *TaskToolArgs) (*tool.ToolResponse, error) {
	// Validate arguments
	if args.Prompt == "" {
		return tool.TextResponse("Error: 'prompt' is required"), nil
	}

	// Determine subagent type
	subagentType := args.SubagentType
	if subagentType == "" {
		subagentType = "general-purpose" // Default subagent
	}

	// Get subagent config
	config, exists := t.registry.Get(subagentType)
	if !exists {
		return tool.TextResponse(fmt.Sprintf("Error: subagent type '%s' not found", subagentType)), nil
	}

	// Apply overrides if specified
	overrides := make(map[string]interface{})
	if args.Description != "" {
		overrides["description"] = args.Description
	}
	if args.MaxTurns > 0 {
		overrides["max_turns"] = args.MaxTurns
	}

	// Clone config with overrides
	if len(overrides) > 0 {
		config = config.Clone(overrides)
	}

	// Execute the subagent task
	result, err := t.executor.Execute(ctx, config, args.Prompt)
	if err != nil {
		return tool.TextResponse(fmt.Sprintf("Error executing subagent task: %v", err)), nil
	}

	// Format the result
	responseText := fmt.Sprintf("Task completed: %s\nStatus: %s\n", result.TaskID, result.Status)
	if result.Result != "" {
		responseText += fmt.Sprintf("\nResult:\n%s", result.Result)
	}
	if result.Error != "" {
		responseText += fmt.Sprintf("\nError: %s", result.Error)
	}

	return tool.TextResponse(responseText), nil
}

// RegisterTaskTool registers the Task tool with a toolkit
func RegisterTaskTool(
	toolkit *tool.Toolkit,
	registry *subagent.Registry,
	executor *subagent.SubagentExecutor,
) error {
	taskTool := TaskTool(registry, executor)

	return toolkit.RegisterTool("task", taskTool, &TaskToolArgs{}, &tool.RegisterOptions{
		GroupName:       "basic",
		FuncDescription: "Delegate a task to a subagent with specialized capabilities. Use this tool for complex, multi-step tasks that would benefit from specialized handling or parallel execution.",
	})
}
