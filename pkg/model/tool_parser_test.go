package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tingly-dev/tingly-agentscope/pkg/message"
)

func TestTryParseTextToolCalls_EmptyText(t *testing.T) {
	blocks := TryParseTextToolCalls("")
	assert.Empty(t, blocks)

	blocks = TryParseTextToolCalls("just plain text")
	assert.Empty(t, blocks)
}

func TestTryParseTextToolCalls_XMLFormat(t *testing.T) {
	text := `<use_tool name="bash">{"command": "ls -la"}</use_tool>`
	blocks := TryParseTextToolCalls(text)

	require.Len(t, blocks, 1)
	block, ok := blocks[0].(*message.ToolUseBlock)
	require.True(t, ok)
	assert.Equal(t, "bash", block.Name)
	assert.NotNil(t, block.Input)
	assert.Equal(t, "ls -la", block.Input.(map[string]any)["command"])
}

func TestTryParseTextToolCalls_XMLFormatWithID(t *testing.T) {
	text := `<use_tool name="bash" id="test-id">{"command": "pwd"}</use_tool>`
	blocks := TryParseTextToolCalls(text)

	require.Len(t, blocks, 1)
	block, ok := blocks[0].(*message.ToolUseBlock)
	require.True(t, ok)
	assert.Equal(t, "bash", block.Name)
	assert.Equal(t, "test-id", block.ID)
}

func TestTryParseTextToolCalls_XMLFormatWithNestedParams(t *testing.T) {
	// Our parser doesn't support nested XML inside use_tool.
	// It supports JSON content or plain text.
	// For nested XML-like structures, use the generic XML format instead.
	text := `<search query="test query" max_results="10"></search>`
	blocks := TryParseTextToolCalls(text)

	require.Len(t, blocks, 1)
	block, ok := blocks[0].(*message.ToolUseBlock)
	require.True(t, ok)
	assert.Equal(t, "search", block.Name)
	assert.Equal(t, "test query", block.Input.(map[string]any)["query"])
	assert.Equal(t, float64(10), block.Input.(map[string]any)["max_results"])
}

func TestTryParseTextToolCalls_XMLFormatMultiple(t *testing.T) {
	text := `<use_tool name="bash">{"command": "ls"}</use_tool>
	Some text in between
	<use_tool name="search">{"query": "test"}</use_tool>`
	blocks := TryParseTextToolCalls(text)

	assert.Len(t, blocks, 2)

	// First tool call
	block1, ok1 := blocks[0].(*message.ToolUseBlock)
	require.True(t, ok1)
	assert.Equal(t, "bash", block1.Name)

	// Second tool call
	block2, ok2 := blocks[1].(*message.ToolUseBlock)
	require.True(t, ok2)
	assert.Equal(t, "search", block2.Name)
}

func TestTryParseTextToolCalls_XMLFormatPlainTextContent(t *testing.T) {
	text := `<use_tool name="echo">This is plain text content</use_tool>`
	blocks := TryParseTextToolCalls(text)

	require.Len(t, blocks, 1)
	block, ok := blocks[0].(*message.ToolUseBlock)
	require.True(t, ok)
	assert.Equal(t, "echo", block.Name)
	// Plain text content is stored directly as string when not JSON
	assert.Equal(t, "This is plain text content", block.Input)
}


func TestParseXMLToolCalls_Malformed(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected int
	}{
		{
			name:     "empty string",
			input:    "",
			expected: 0,
		},
		{
			name:     "no tags",
			input:    "just text",
			expected: 0,
		},
		{
			name:     "incomplete tag",
			input:    "<use_tool name=\"test\">",
			expected: 0,
		},
		{
			name:     "missing name",
			input:    "<use_tool>content</use_tool>",
			expected: 0,
		},
		{
			name:     "wrong closing tag",
			input:    "<use_tool name=\"test\">content</wrong>",
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocks := parseXMLToolCalls(tt.input)
			assert.Len(t, blocks, tt.expected)
		})
	}
}

func TestParseJSONToolCalls_Malformed(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected int
	}{
		{
			name:     "empty string",
			input:    "",
			expected: 0,
		},
		{
			name:     "plain text",
			input:    "not json",
			expected: 0,
		},
		{
			name:     "invalid json",
			input:    "{invalid}",
			expected: 0,
		},
		{
			name:     "json array without tool fields",
			input:    `[{"a": "b"}, {"c": "d"}]`,
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			blocks := parseJSONToolCalls(tt.input)
			assert.Len(t, blocks, tt.expected)
		})
	}
}

func TestTryParseTextToolCalls_XMLFailsJSONWorks(t *testing.T) {
	// XML parsing fails, JSON should work
	text := `[{"type": "tool_use", "id": "test", "name": "bash", "input": {"command": "ls"}}]`
	blocks := TryParseTextToolCalls(text)

	require.Len(t, blocks, 1)
	block, ok := blocks[0].(*message.ToolUseBlock)
	require.True(t, ok)
	assert.Equal(t, "bash", block.Name)
}

func BenchmarkParseXMLToolCalls(b *testing.B) {
	text := `<use_tool name="bash">{"command": "ls -la /home/user"}</use_tool>`
	for i := 0; i < b.N; i++ {
		parseXMLToolCalls(text)
	}
}

func BenchmarkParseJSONToolCalls(b *testing.B) {
	text := `{"tool": "bash", "parameters": {"command": "ls -la /home/user"}}`
	for i := 0; i < b.N; i++ {
		parseJSONToolCalls(text)
	}
}

func BenchmarkTryParseTextToolCalls_XML(b *testing.B) {
	text := `<use_tool name="bash">{"command": "ls"}</use_tool>`
	for i := 0; i < b.N; i++ {
		TryParseTextToolCalls(text)
	}
}

func BenchmarkTryParseTextToolCalls_JSON(b *testing.B) {
	text := `{"tool": "bash", "parameters": {"command": "ls"}}`
	for i := 0; i < b.N; i++ {
		TryParseTextToolCalls(text)
	}
}
