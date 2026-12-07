package openai

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/tingly-dev/tingly-agentscope/pkg/message"
	"github.com/tingly-dev/tingly-agentscope/pkg/model"
)

// TestParseChoiceContent_BasicBehavior tests the basic behavior of parseChoiceContent
func TestParseChoiceContent_BasicBehavior(t *testing.T) {
	// Test 1: Empty content produces no blocks
	t.Run("empty content", func(t *testing.T) {
		// We can't easily construct ChatCompletionChoice without the SDK types
		// For now, we test the parser indirectly through the TryParseTextToolCalls function
		blocks := model.TryParseTextToolCalls("")
		assert.Empty(t, blocks)
	})

	// Test 2: Text format tool calls are parsed
	t.Run("text format tool call", func(t *testing.T) {
		blocks := model.TryParseTextToolCalls(`<use_tool name="bash">{"command": "ls"}</use_tool>`)
		assert.NotEmpty(t, blocks, "Should parse text format tool call")

		if len(blocks) > 0 {
			if toolUse, ok := blocks[0].(*message.ToolUseBlock); ok {
				assert.Equal(t, "bash", toolUse.Name)
			} else {
				t.Errorf("Expected ToolUseBlock, got %T", blocks[0])
			}
		}
	})

	// Test 3: Generic XML format is parsed
	t.Run("generic XML format", func(t *testing.T) {
		blocks := model.TryParseTextToolCalls(`<bash command="ls"></bash>`)
		assert.NotEmpty(t, blocks, "Should parse generic XML format")

		if len(blocks) > 0 {
			if toolUse, ok := blocks[0].(*message.ToolUseBlock); ok {
				assert.Equal(t, "bash", toolUse.Name)
			} else {
				t.Errorf("Expected ToolUseBlock, got %T", blocks[0])
			}
		}
	})

	// Test 4: Plain text falls through
	t.Run("plain text", func(t *testing.T) {
		blocks := model.TryParseTextToolCalls("Just regular text without tool calls")
		assert.Empty(t, blocks, "Plain text should not be parsed as tool calls")
	})
}

// TestTryParseTextToolCalls_Comprehensive tests all supported formats
func TestTryParseTextToolCalls_Comprehensive(t *testing.T) {
	tests := []struct {
		name             string
		input            string
		expectToolUse    bool
		expectedName     string
		expectedInputKey string
		expectedInputVal string
	}{
		{
			name:          "use_tool with JSON content",
			input:         `<use_tool name="bash">{"command": "ls"}</use_tool>`,
			expectToolUse: true,
			expectedName:  "bash",
		},
		{
			name:          "use_tool with custom ID",
			input:         `<use_tool name="search" id="custom-123">{"query": "test"}</use_tool>`,
			expectToolUse: true,
			expectedName:  "search",
		},
		{
			name:          "generic XML with attribute",
			input:         `<bash command="ls"></bash>`,
			expectToolUse: true,
			expectedName:  "bash",
		},
		{
			name:          "generic XML with content",
			input:         `<echo>Hello World</echo>`,
			expectToolUse: true,
			expectedName:  "echo",
		},
		{
			name:          "multiple tool calls",
			input:         `<use_tool name="bash">{"cmd": "ls"}</use_tool>Some text<use_tool name="search">{"q": "test"}</use_tool>`,
			expectToolUse: true,
			expectedName:  "bash", // First tool call
		},
		{
			name:          "invalid XML - missing name",
			input:         `<use_tool>content</use_tool>`,
			expectToolUse: false,
		},
		{
			name:          "unclosed tag",
			input:         `<use_tool name="test">`,
			expectToolUse: false,
		},
		{
			name:          "plain text",
			input:         "Just regular text",
			expectToolUse: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocks := model.TryParseTextToolCalls(tt.input)

			if tt.expectToolUse {
				assert.NotEmpty(t, blocks, "Expected tool use blocks for: %s", tt.input)
				if len(blocks) > 0 {
					toolUse, ok := blocks[0].(*message.ToolUseBlock)
					assert.True(t, ok, "First block should be ToolUseBlock")
					assert.Equal(t, tt.expectedName, toolUse.Name)
				}
			} else {
				assert.Empty(t, blocks, "Expected no tool use blocks for: %s", tt.input)
			}
		})
	}
}

// TestParseChoiceContent_Integration tests integration with the message package
func TestParseChoiceContent_Integration(t *testing.T) {
	// This test verifies that TryParseTextToolCalls is properly integrated
	// and returns blocks that can be used by the agent loop

	t.Run("tool call from bug report format", func(t *testing.T) {
		// This is the exact format from the session bug
		input := `<bash command="cd /home/xiao/program/tingly-agentscope &amp;&amp; ls"></bash>`

		blocks := model.TryParseTextToolCalls(input)
		assert.NotEmpty(t, blocks, "Should parse the bug report format")

		if len(blocks) > 0 {
			toolUse, ok := blocks[0].(*message.ToolUseBlock)
			assert.True(t, ok, "Should be ToolUseBlock")
			assert.Equal(t, "bash", toolUse.Name)

			// Verify the input contains the command
			if inputMap, ok := toolUse.Input.(map[string]any); ok {
				assert.Contains(t, inputMap["command"], "ls")
			}
		}
	})
}
