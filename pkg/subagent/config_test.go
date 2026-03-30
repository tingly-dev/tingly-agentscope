package subagent

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDefaultSubagentConfig(t *testing.T) {
	config := DefaultSubagentConfig()

	assert.Equal(t, "inherit", config.Model)
	assert.Equal(t, 50, config.MaxTurns)
	assert.Equal(t, 900, config.TimeoutSeconds)
	assert.Contains(t, config.DisallowedTools, "task")
}

func TestSubagentConfigValidate_ValidConfig(t *testing.T) {
	config := DefaultSubagentConfig()

	err := config.Validate()

	assert.NoError(t, err)
}

func TestSubagentConfigValidate_ZeroMaxTurns(t *testing.T) {
	config := DefaultSubagentConfig()
	config.MaxTurns = 0

	err := config.Validate()

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "max_turns must be positive")
}

func TestSubagentConfigValidate_NegativeMaxTurns(t *testing.T) {
	config := DefaultSubagentConfig()
	config.MaxTurns = -10

	err := config.Validate()

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "max_turns must be positive")
}

func TestSubagentConfigValidate_ZeroTimeoutSeconds(t *testing.T) {
	config := DefaultSubagentConfig()
	config.TimeoutSeconds = 0

	err := config.Validate()

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "timeout_seconds must be positive")
}

func TestSubagentConfigValidate_NegativeTimeoutSeconds(t *testing.T) {
	config := DefaultSubagentConfig()
	config.TimeoutSeconds = -60

	err := config.Validate()

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "timeout_seconds must be positive")
}

func TestSubagentConfigValidate_BothInvalid(t *testing.T) {
	config := DefaultSubagentConfig()
	config.MaxTurns = 0
	config.TimeoutSeconds = -60

	err := config.Validate()

	assert.Error(t, err)
	// Should report the first error encountered
	assert.Contains(t, err.Error(), "max_turns must be positive")
}

func TestSubagentConfigClone(t *testing.T) {
	original := &SubagentConfig{
		Name:         "test",
		SystemPrompt: "Original prompt",
		MaxTurns:     50,
	}

	cloned := original.Clone(map[string]interface{}{
		"max_turns": 100,
	})

	assert.Equal(t, "test", cloned.Name)
	assert.Equal(t, 100, cloned.MaxTurns)
	assert.Equal(t, "Original prompt", cloned.SystemPrompt)
}

func TestSubagentConfigClone_OriginalUnmodified(t *testing.T) {
	original := &SubagentConfig{
		Name:         "test",
		SystemPrompt: "Original prompt",
		MaxTurns:     50,
	}

	_ = original.Clone(map[string]interface{}{
		"max_turns": 100,
	})

	// Verify original is unchanged
	assert.Equal(t, 50, original.MaxTurns)
}

func TestSubagentConfigClone_AllOverrideTypes(t *testing.T) {
	original := &SubagentConfig{
		Name:            "test",
		Description:     "test description",
		SystemPrompt:    "Original prompt",
		Model:           "gpt-4",
		MaxTurns:        50,
		TimeoutSeconds:  600,
		Tools:           []string{"tool1", "tool2"},
		DisallowedTools: []string{"tool3"},
	}

	cloned := original.Clone(map[string]interface{}{
		"max_turns":        100,
		"system_prompt":    "New prompt",
		"model":            "gpt-3.5-turbo",
		"timeout_seconds":  1200,
		"tools":            []string{"tool4", "tool5"},
		"disallowed_tools": []string{"tool6"},
	})

	assert.Equal(t, "test", cloned.Name)
	assert.Equal(t, "test description", cloned.Description)
	assert.Equal(t, "New prompt", cloned.SystemPrompt)
	assert.Equal(t, "gpt-3.5-turbo", cloned.Model)
	assert.Equal(t, 100, cloned.MaxTurns)
	assert.Equal(t, 1200, cloned.TimeoutSeconds)
	assert.Equal(t, []string{"tool4", "tool5"}, cloned.Tools)
	assert.Equal(t, []string{"tool6"}, cloned.DisallowedTools)
}

func TestSubagentConfigClone_SliceDeepCopy(t *testing.T) {
	original := &SubagentConfig{
		Name:            "test",
		Tools:           []string{"tool1", "tool2"},
		DisallowedTools: []string{"tool3"},
	}

	cloned := original.Clone(nil)

	// Modify cloned slices
	cloned.Tools[0] = "modified"
	cloned.DisallowedTools[0] = "modified"

	// Verify original slices are unchanged
	assert.Equal(t, "tool1", original.Tools[0])
	assert.Equal(t, "tool3", original.DisallowedTools[0])
}

func TestSubagentConfigClone_NoOverrides(t *testing.T) {
	original := &SubagentConfig{
		Name:            "test",
		Description:     "test description",
		SystemPrompt:    "Original prompt",
		Model:           "gpt-4",
		MaxTurns:        50,
		TimeoutSeconds:  600,
		Tools:           []string{"tool1"},
		DisallowedTools: []string{"tool2"},
	}

	cloned := original.Clone(nil)

	// Should be identical
	assert.Equal(t, original.Name, cloned.Name)
	assert.Equal(t, original.Description, cloned.Description)
	assert.Equal(t, original.SystemPrompt, cloned.SystemPrompt)
	assert.Equal(t, original.Model, cloned.Model)
	assert.Equal(t, original.MaxTurns, cloned.MaxTurns)
	assert.Equal(t, original.TimeoutSeconds, cloned.TimeoutSeconds)
	assert.Equal(t, original.Tools, cloned.Tools)
	assert.Equal(t, original.DisallowedTools, cloned.DisallowedTools)
}

func TestSubagentConfigClone_NilSlices(t *testing.T) {
	original := &SubagentConfig{
		Name:            "test",
		Tools:           nil,
		DisallowedTools: nil,
	}

	cloned := original.Clone(nil)

	assert.Nil(t, cloned.Tools)
	assert.Nil(t, cloned.DisallowedTools)
}
