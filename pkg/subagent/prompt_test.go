package subagent

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildSubagentSection_EmptyRegistry(t *testing.T) {
	registry := NewRegistry()

	section := BuildSubagentSection(registry, 2)

	assert.Contains(t, section, "Subagent Concurrency")
	assert.Contains(t, section, "2 concurrent subagent")
	assert.Contains(t, section, "Available Subagents")
	assert.Contains(t, section, "No subagents are currently registered")
	assert.Contains(t, section, "Subagent Workflow")
}

func TestBuildSubagentSection_WithSubagents(t *testing.T) {
	registry := NewRegistry()

	// Register a test subagent
	err := registry.Register(&SubagentConfig{
		Name:        "test-subagent",
		Description: "A test subagent for testing",
		SystemPrompt: "Test prompt",
		Model:           "inherit",
		MaxTurns:        25,
		TimeoutSeconds:  120,
		Tools:           []string{"read", "write"},
		DisallowedTools: []string{"bash"},
	})
	require.NoError(t, err)

	section := BuildSubagentSection(registry, 3)

	// Check concurrency section
	assert.Contains(t, section, "3 concurrent subagent")

	// Check subagent descriptions
	assert.Contains(t, section, "### test-subagent")
	assert.Contains(t, section, "A test subagent for testing")
	assert.Contains(t, section, "Allowed tools:** read, write") // Note the bold markdown
	assert.Contains(t, section, "Disallowed tools:** bash")
	assert.Contains(t, section, "Max turns:** 25")
	assert.Contains(t, section, "Timeout:** 120 seconds")

	// Check workflow section
	assert.Contains(t, section, "Subagent Workflow")
}

func TestBuildSubagentSection_DefaultConcurrency(t *testing.T) {
	registry := NewRegistry()

	section := BuildSubagentSection(registry, 0)

	assert.Contains(t, section, "2 concurrent subagent")
}

func TestBuildSubagentSection_MultipleSubagents(t *testing.T) {
	registry := NewRegistry()

	// Register multiple subagents
	subagents := []*SubagentConfig{
		{
			Name:        "researcher",
			Description: "Research specialist",
			SystemPrompt: "You are a researcher",
			Model:           "inherit",
			MaxTurns:        30,
			TimeoutSeconds:  300,
			Tools:           []string{"web_search", "read"},
			DisallowedTools: []string{"task"},
		},
		{
			Name:        "coder",
			Description: "Code specialist",
			SystemPrompt: "You are a coder",
			Model:           "inherit",
			MaxTurns:        40,
			TimeoutSeconds:  600,
			Tools:           nil, // All tools
			DisallowedTools: []string{"task"},
		},
	}

	for _, config := range subagents {
		err := registry.Register(config)
		require.NoError(t, err)
	}

	section := BuildSubagentSection(registry, 2)

	// Check both subagents are listed
	assert.Contains(t, section, "### researcher")
	assert.Contains(t, section, "Research specialist")
	assert.Contains(t, section, "### coder")
	assert.Contains(t, section, "Code specialist")

	// Check tools are correctly displayed
	assert.Contains(t, section, "Allowed tools:** web_search, read") // researcher
	assert.Contains(t, section, "Allowed tools:** All tools")         // coder
}

func TestBuildSubagentSection_WorkflowInstructions(t *testing.T) {
	registry := NewRegistry()

	section := BuildSubagentSection(registry, 2)

	// Check workflow instructions
	assert.Contains(t, section, "When delegating tasks to subagents:")
	assert.Contains(t, section, "Choose the right subagent")
	assert.Contains(t, section, "Provide clear context")
	assert.Contains(t, section, "Set appropriate limits")
	assert.Contains(t, section, "Monitor concurrency")
	assert.Contains(t, section, "Example usage:")
	assert.Contains(t, section, "Best practices:")
}

func TestBuildSubagentSystemPrompt_WithBasePrompt(t *testing.T) {
	registry := NewRegistry()

	basePrompt := "You are a helpful assistant."

	systemPrompt := BuildSubagentSystemPrompt(basePrompt, registry, 2)

	assert.Contains(t, systemPrompt, basePrompt)
	assert.Contains(t, systemPrompt, "---")
	assert.Contains(t, systemPrompt, "Subagent Concurrency")
}

func TestBuildSubagentSystemPrompt_EmptyBasePrompt(t *testing.T) {
	registry := NewRegistry()

	systemPrompt := BuildSubagentSystemPrompt("", registry, 2)

	// Should just return the subagent section
	assert.NotContains(t, systemPrompt, "---")
	assert.Contains(t, systemPrompt, "Subagent Concurrency")
}

func TestGetSubagentPromptForConfig(t *testing.T) {
	config := &SubagentConfig{
		Name:            "test",
		Description:     "Test subagent",
		Tools:           []string{"read", "write"},
		DisallowedTools: []string{"bash"},
		MaxTurns:        20,
		TimeoutSeconds:  100,
	}

	prompt := GetSubagentPromptForConfig(config)

	assert.Contains(t, prompt, "**Subagent:** test")
	assert.Contains(t, prompt, "**Description:** Test subagent")
	assert.Contains(t, prompt, "**Allowed tools:** read, write")
	assert.Contains(t, prompt, "**Disallowed tools:** bash")
	assert.Contains(t, prompt, "**Max turns:** 20")
	assert.Contains(t, prompt, "**Timeout:** 100 seconds")
}

func TestGetSubagentPromptForConfig_AllTools(t *testing.T) {
	config := &SubagentConfig{
		Name:            "all-tools",
		Description:     "Has all tools",
		Tools:           nil, // All tools
		DisallowedTools: []string{"task"},
		MaxTurns:        50,
		TimeoutSeconds:  900,
	}

	prompt := GetSubagentPromptForConfig(config)

	assert.Contains(t, prompt, "**Subagent:** all-tools")
	assert.Contains(t, prompt, "**Description:** Has all tools")
	assert.Contains(t, prompt, "**Allowed tools:** All tools")
	assert.Contains(t, prompt, "**Disallowed tools:** task")
}

func TestGetSubagentPromptForConfig_NoTools(t *testing.T) {
	config := &SubagentConfig{
		Name:            "no-tools",
		Description:     "No tools allowed",
		Tools:           []string{}, // No tools
		DisallowedTools: nil,
		MaxTurns:        10,
		TimeoutSeconds:  60,
	}

	prompt := GetSubagentPromptForConfig(config)

	assert.Contains(t, prompt, "**Allowed tools:** None")
}

func TestBuildSubagentSection_Structure(t *testing.T) {
	registry := NewRegistry()

	section := BuildSubagentSection(registry, 2)

	// Verify section structure
	parts := strings.Split(section, "\n\n")

	// Should have at least 3 main sections
	assert.GreaterOrEqual(t, len(parts), 3)

	// First section should be about concurrency
	assert.Contains(t, parts[0], "Subagent Concurrency")

	// Should contain workflow instructions
	foundWorkflow := false
	for _, part := range parts {
		if strings.Contains(part, "Subagent Workflow") {
			foundWorkflow = true
			break
		}
	}
	assert.True(t, foundWorkflow, "should contain workflow section")
}

func TestBuildConcurrencyInstructions(t *testing.T) {
	instructions := buildConcurrencyInstructions(3)

	assert.Contains(t, instructions, "3 concurrent subagent")
	assert.Contains(t, instructions, "concurrency limit")
	assert.Contains(t, instructions, "wait for existing subagents")
}

func TestBuildWorkflowInstructions(t *testing.T) {
	instructions := buildWorkflowInstructions()

	assert.Contains(t, instructions, "Choose the right subagent")
	assert.Contains(t, instructions, "Provide clear context")
	assert.Contains(t, instructions, "Set appropriate limits")
	assert.Contains(t, instructions, "Monitor concurrency")
	assert.Contains(t, instructions, "Example usage:")
	assert.Contains(t, instructions, "Best practices:")
}

func TestBuildSubagentDescriptions(t *testing.T) {
	registry := NewRegistry()

	// Register subagents
	err := registry.Register(&SubagentConfig{
		Name:        "test1",
		Description: "First test",
		SystemPrompt: "Test",
		Model:           "inherit",
		MaxTurns:        10,
		TimeoutSeconds:  60,
	})
	require.NoError(t, err)

	err = registry.Register(&SubagentConfig{
		Name:        "test2",
		Description: "Second test",
		SystemPrompt: "Test",
		Model:           "inherit",
		MaxTurns:        20,
		TimeoutSeconds:  120,
	})
	require.NoError(t, err)

	descriptions := buildSubagentDescriptions(registry)

	assert.Contains(t, descriptions, "### test1")
	assert.Contains(t, descriptions, "First test")
	assert.Contains(t, descriptions, "### test2")
	assert.Contains(t, descriptions, "Second test")
}
