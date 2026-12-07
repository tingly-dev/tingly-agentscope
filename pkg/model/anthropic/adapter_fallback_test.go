package anthropic

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/tingly-dev/tingly-agentscope/pkg/message"
	"github.com/tingly-dev/tingly-agentscope/pkg/model"
)

// TestParseContentBlocks_TextFormatToolCall verifies that text format tool calls are parsed correctly
func TestParseContentBlocks_TextFormatToolCall(t *testing.T) {
	// Test the TryParseTextToolCalls function
	t.Run("use_tool XML format", func(t *testing.T) {
		blocks := model.TryParseTextToolCalls(`<use_tool name="bash">{"command": "ls"}</use_tool>`)
		assert.NotEmpty(t, blocks, "Should parse use_tool XML format")
		if len(blocks) > 0 {
			if toolUse, ok := blocks[0].(*message.ToolUseBlock); ok {
				assert.Equal(t, "bash", toolUse.Name)
			} else {
				t.Errorf("Expected ToolUseBlock, got %T", blocks[0])
			}
		}
	})

	// Test generic XML format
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

	// Test plain text
	t.Run("plain text", func(t *testing.T) {
		blocks := model.TryParseTextToolCalls("Just regular text")
		assert.Empty(t, blocks, "Plain text should not be parsed as tool calls")
	})
}

// TestTryParseTextToolCalls_Comprehensive tests all supported formats for Anthropic
func TestTryParseTextToolCalls_Comprehensive(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		expectToolUse bool
		expectedName  string
	}{
		{
			name:          "use_tool with JSON",
			input:         `<use_tool name="search">{"query": "test"}</use_tool>`,
			expectToolUse: true,
			expectedName:  "search",
		},
		{
			name:          "generic XML with attributes",
			input:         `<bash command="pwd"></bash>`,
			expectToolUse: true,
			expectedName:  "bash",
		},
		{
			name:          "generic XML with content",
			input:         `<echo>Hello</echo>`,
			expectToolUse: true,
			expectedName:  "echo",
		},
		{
			name:          "invalid use_tool without name",
			input:         `<use_tool>content</use_tool>`,
			expectToolUse: false,
		},
		{
			name:          "plain text",
			input:         "Hello world",
			expectToolUse: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocks := model.TryParseTextToolCalls(tt.input)

			if tt.expectToolUse {
				assert.NotEmpty(t, blocks, "Expected tool use blocks")
				if len(blocks) > 0 {
					toolUse, ok := blocks[0].(*message.ToolUseBlock)
					assert.True(t, ok, "First block should be ToolUseBlock")
					assert.Equal(t, tt.expectedName, toolUse.Name)
				}
			} else {
				assert.Empty(t, blocks, "Expected no tool use blocks")
			}
		})
	}
}

// TestParseContentBlocks_Integration tests integration with the message package
func TestParseContentBlocks_Integration(t *testing.T) {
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
