package model

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tingly-dev/tingly-agentscope/pkg/message"
)

// TestTryParseTextToolCalls_Integration verifies end-to-end parsing of text format tool calls
func TestTryParseTextToolCalls_Integration(t *testing.T) {
	tests := []struct {
		name             string
		input            string
		expectToolUse    bool
		expectedName     string
		expectedInputKey string
		expectedInputVal string
	}{
		{
			name:          "bug report format - bash with command",
			input:         `<bash command="ls"></bash>`,
			expectToolUse: true,
			expectedName:  "bash",
		},
		{
			name:          "use_tool with JSON content",
			input:         `<use_tool name="search">{"query": "golang"}</use_tool>`,
			expectToolUse: true,
			expectedName:  "search",
		},
		{
			name:          "use_tool with custom ID",
			input:         `<use_tool name="bash" id="custom-123">{"command": "pwd"}</use_tool>`,
			expectToolUse: true,
			expectedName:  "bash",
		},
		{
			name:          "generic XML with attributes",
			input:         `<search query="test" max_results="10"></search>`,
			expectToolUse: true,
			expectedName:  "search",
		},
		{
			name:          "generic XML with content",
			input:         `<echo>Hello World</echo>`,
			expectToolUse: true,
			expectedName:  "echo",
		},
		{
			name:          "plain text - no tool calls",
			input:         "Just regular text without any tool calls",
			expectToolUse: false,
		},
		{
			name:          "invalid use_tool without name",
			input:         `<use_tool>content</use_tool>`,
			expectToolUse: false,
		},
		{
			name:          "malformed XML",
			input:         `<use_tool name="test">`,
			expectToolUse: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocks := TryParseTextToolCalls(tt.input)

			if tt.expectToolUse {
				require.NotEmpty(t, blocks, "Expected tool use blocks for: %s", tt.input)
				toolUse, ok := blocks[0].(*message.ToolUseBlock)
				require.True(t, ok, "First block should be ToolUseBlock")
				assert.Equal(t, tt.expectedName, toolUse.Name)
				assert.NotEmpty(t, toolUse.ID, "Tool should have an ID")
			} else {
				assert.Empty(t, blocks, "Expected no tool use blocks for: %s", tt.input)
			}
		})
	}
}

// TestTryParseTextToolCalls_MultipleToolCalls verifies parsing multiple tool calls from text
func TestTryParseTextToolCalls_MultipleToolCalls(t *testing.T) {
	input := `<use_tool name="bash">{"command": "ls"}</use_tool>
Some text in between
<use_tool name="search">{"query": "test"}</use_tool>`

	blocks := TryParseTextToolCalls(input)

	require.Len(t, blocks, 2, "Should parse both tool calls")

	// First tool call
	bashTool, ok := blocks[0].(*message.ToolUseBlock)
	require.True(t, ok)
	assert.Equal(t, "bash", bashTool.Name)
	assert.Equal(t, "ls", bashTool.Input.(map[string]any)["command"])

	// Second tool call
	searchTool, ok := blocks[1].(*message.ToolUseBlock)
	require.True(t, ok)
	assert.Equal(t, "search", searchTool.Name)
	assert.Equal(t, "test", searchTool.Input.(map[string]any)["query"])
}

// TestExtractToolCallsFromContent_MixedContent verifies extraction from mixed content blocks
func TestExtractToolCallsFromContent_MixedContent(t *testing.T) {
	// Create mixed content with both text and tool calls
	blocks := []message.ContentBlock{
		message.Text("I'll help you with that. "),
		message.Text(`<use_tool name="search">{"query": "golang"}</use_tool>`),
		message.Text(" Let me know what you find."),
	}

	textBlocks, toolBlocks := ExtractToolCallsFromContent(blocks)

	// Should have 2 text blocks (before and after)
	require.Len(t, textBlocks, 2, "Should have 2 text blocks")
	assert.Contains(t, textBlocks[0].(*message.TextBlock).Text, "I'll help you with that")
	assert.Contains(t, textBlocks[1].(*message.TextBlock).Text, "Let me know what you find")

	// Should have 1 tool block
	require.Len(t, toolBlocks, 1, "Should have 1 tool block")
	toolUse, ok := toolBlocks[0].(*message.ToolUseBlock)
	require.True(t, ok)
	assert.Equal(t, "search", toolUse.Name)
}

// TestTryParseTextToolCalls_ComplexXML verifies handling of complex XML scenarios
func TestTryParseTextToolCalls_ComplexXML(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		expectCount   int
		firstToolName string
	}{
		{
			name:          "nested use_tool in text",
			input:         "Here's a command: <use_tool name=\"bash\">{\"command\": \"ls\"}</use_tool> Done!",
			expectCount:   1,
			firstToolName: "bash",
		},
		{
			name:          "generic XML with special characters",
			input:         `<bash command="echo &quot;hello&quot;"></bash>`,
			expectCount:   1,
			firstToolName: "bash",
		},
		{
			name:        "no tool calls in text",
			input:       "This is just plain text with no XML tags",
			expectCount: 0,
		},
		{
			name:          "self-closing tag (not supported)",
			input:         `<bash command="ls" />`,
			expectCount:   0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocks := TryParseTextToolCalls(tt.input)
			assert.Len(t, blocks, tt.expectCount)

			if tt.expectCount > 0 {
				toolUse, ok := blocks[0].(*message.ToolUseBlock)
				require.True(t, ok)
				assert.Equal(t, tt.firstToolName, toolUse.Name)
			}
		})
	}
}

// TestParseXMLAttributes verifies attribute parsing from XML
func TestParseXMLAttributes(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected map[string]string
	}{
		{
			name:  "single attribute",
			input: `command="ls"`,
			expected: map[string]string{
				"command": "ls",
			},
		},
		{
			name:  "multiple attributes",
			input: `query="test" max_results="10" offset="5"`,
			expected: map[string]string{
				"query":       "test",
				"max_results": "10", // Will be compared as float64
				"offset":      "5",  // Will be compared as float64
			},
		},
		{
			name:  "attribute with spaces in value",
			input: `command="ls -la /home/user"`,
			expected: map[string]string{
				"command": "ls -la /home/user",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// We can't directly test parseXMLAttributes as it's not exported
			// But we can verify the end result through TryParseTextToolCalls
			input := `<bash ` + tt.input + `></bash>`
			blocks := TryParseTextToolCalls(input)

			require.Len(t, blocks, 1, "Should parse generic XML")
			toolUse, ok := blocks[0].(*message.ToolUseBlock)
			require.True(t, ok)

			// Verify all expected attributes are present
			inputMap, ok := toolUse.Input.(map[string]any)
			require.True(t, ok, "Input should be a map")

			for key, expectedVal := range tt.expected {
				actualVal, exists := inputMap[key]
				assert.True(t, exists, "Attribute %s should exist", key)
				// JSON unmarshal may convert numeric strings to float64
				// Try parsing expected as number first
				var expectedNum float64
				_, numErr := fmt.Sscanf(expectedVal, "%f", &expectedNum)
				if numErr == nil && expectedNum > 0 {
					// Expected value is numeric
					assert.Equal(t, expectedNum, actualVal, "Attribute %s value mismatch", key)
				} else {
					assert.Equal(t, expectedVal, actualVal, "Attribute %s value mismatch", key)
				}
			}
		})
	}
}
