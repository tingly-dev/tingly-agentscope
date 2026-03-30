package subagent

import (
	"fmt"
	"strings"
)

const (
	// DefaultConcurrencyLimit is the default maximum number of concurrent subagents
	DefaultConcurrencyLimit = 2
	// DefaultMaxSubagentTurns is the default maximum number of turns for a subagent
	DefaultMaxSubagentTurns = 50
)

// BuildSubagentSection builds the subagent section of the system prompt
// This includes information about concurrency limits, available subagents, and workflow
func BuildSubagentSection(registry *Registry, maxConcurrent int) string {
	var parts []string

	// Add concurrency limit information
	if maxConcurrent <= 0 {
		maxConcurrent = DefaultConcurrencyLimit
	}

	parts = append(parts, buildConcurrencyInstructions(maxConcurrent))

	// Add subagent descriptions
	parts = append(parts, buildSubagentDescriptions(registry))

	// Add workflow instructions
	parts = append(parts, buildWorkflowInstructions())

	return strings.Join(parts, "\n\n")
}

// buildConcurrencyInstructions builds instructions about concurrency limits
func buildConcurrencyInstructions(maxConcurrent int) string {
	return fmt.Sprintf(`## Subagent Concurrency

You may delegate tasks to subagents using the "task" tool. However, you are limited to **%d concurrent subagent executions** at any time.

**Important:**
- If you reach the concurrency limit, wait for existing subagents to complete before starting new ones
- Each subagent operates independently and will return results when complete
- Plan your delegations strategically to avoid blocking on the concurrency limit`, maxConcurrent)
}

// buildSubagentDescriptions builds descriptions of available subagents
func buildSubagentDescriptions(registry *Registry) string {
	subagents := registry.List()

	var builder strings.Builder
	builder.WriteString("## Available Subagents\n\n")

	if len(subagents) == 0 {
		builder.WriteString("No subagents are currently registered.\n")
		return builder.String()
	}

	builder.WriteString("You have access to the following specialized subagents:\n\n")

	for _, name := range subagents {
		config, exists := registry.Get(name)
		if !exists {
			continue
		}

		builder.WriteString(fmt.Sprintf("### %s\n", name))
		if config.Description != "" {
			builder.WriteString(fmt.Sprintf("%s\n\n", config.Description))
		}

		// Add tool information
		if len(config.Tools) > 0 {
			builder.WriteString(fmt.Sprintf("**Allowed tools:** %s\n", strings.Join(config.Tools, ", ")))
		} else if config.Tools == nil {
			builder.WriteString("**Allowed tools:** All tools (except disallowed)\n")
		} else {
			builder.WriteString("**Allowed tools:** None\n")
		}

		if len(config.DisallowedTools) > 0 {
			builder.WriteString(fmt.Sprintf("**Disallowed tools:** %s\n", strings.Join(config.DisallowedTools, ", ")))
		}

		builder.WriteString(fmt.Sprintf("**Max turns:** %d\n", config.MaxTurns))
		builder.WriteString(fmt.Sprintf("**Timeout:** %d seconds\n\n", config.TimeoutSeconds))
	}

	return builder.String()
}

// buildWorkflowInstructions builds instructions for the subagent workflow
func buildWorkflowInstructions() string {
	return `## Subagent Workflow

When delegating tasks to subagents:

1. **Choose the right subagent**: Select the subagent that best matches the task requirements
2. **Provide clear context**: Include all necessary information in your prompt
3. **Set appropriate limits**: Adjust max_turns if needed for complex tasks
4. **Monitor concurrency**: Be aware of the concurrency limit and plan accordingly

**Example usage:**
Use the task tool to delegate file analysis to the bash subagent:
- description: "Analyze log files for errors"
- prompt: "Search /var/log/app.log for ERROR messages and summarize the findings"
- subagent_type: "bash"
- max_turns: 20

**Best practices:**
- Break large tasks into smaller subtasks that can be delegated to different subagents
- Use subagents for I/O-intensive operations (file operations, web requests, etc.)
- Monitor subagent results and adjust your approach based on their findings
- Avoid recursive delegation (subagents cannot use the task tool by default)`
}

// BuildSubagentSystemPrompt creates a complete system prompt including subagent information
func BuildSubagentSystemPrompt(basePrompt string, registry *Registry, maxConcurrent int) string {
	subagentSection := BuildSubagentSection(registry, maxConcurrent)

	if basePrompt == "" {
		return subagentSection
	}

	return fmt.Sprintf("%s\n\n---\n\n%s", basePrompt, subagentSection)
}

// GetSubagentPromptForConfig returns a formatted prompt description for a specific subagent config
func GetSubagentPromptForConfig(config *SubagentConfig) string {
	var parts []string

	parts = append(parts, fmt.Sprintf("**Subagent:** %s", config.Name))
	if config.Description != "" {
		parts = append(parts, fmt.Sprintf("**Description:** %s", config.Description))
	}

	if len(config.Tools) > 0 {
		parts = append(parts, fmt.Sprintf("**Allowed tools:** %s", strings.Join(config.Tools, ", ")))
	} else if config.Tools == nil {
		parts = append(parts, "**Allowed tools:** All tools (except disallowed)")
	} else {
		// Empty slice - no tools allowed
		parts = append(parts, "**Allowed tools:** None")
	}

	if len(config.DisallowedTools) > 0 {
		parts = append(parts, fmt.Sprintf("**Disallowed tools:** %s", strings.Join(config.DisallowedTools, ", ")))
	}

	parts = append(parts, fmt.Sprintf("**Max turns:** %d", config.MaxTurns))
	parts = append(parts, fmt.Sprintf("**Timeout:** %d seconds", config.TimeoutSeconds))

	return strings.Join(parts, "\n")
}
