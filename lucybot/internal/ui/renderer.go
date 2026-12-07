package ui

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/charmbracelet/glamour"
	"github.com/charmbracelet/lipgloss"
	"github.com/tingly-dev/lucybot/internal/tools"
	"github.com/tingly-dev/tingly-agentscope/pkg/message"
	"github.com/tingly-dev/tingly-agentscope/pkg/types"
)

// ResultLabelStyle is the style for result labels
var ResultLabelStyle = lipgloss.NewStyle().
	Foreground(lipgloss.Color("#7aa2f7")).
	Bold(true)

// StructuredThought represents JSON thought format
type StructuredThought struct {
	Thought string `json:"thought"`
	Intent  string `json:"intent,omitempty"`
	Action  string `json:"action,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// MessageRenderer renders AgentScope messages with rich formatting
type MessageRenderer struct {
	width           int
	enableTree      bool
	showToolResults bool
	fullTextMode    bool // Show all content without truncation
}

// NewMessageRenderer creates a new message renderer
func NewMessageRenderer(width int) *MessageRenderer {
	return &MessageRenderer{
		width:           width,
		enableTree:      true,
		showToolResults: true,
	}
}

// Render renders a complete message to string
func (r *MessageRenderer) Render(msg *message.Msg) string {
	var sb strings.Builder

	// Handle string content (legacy/simple messages)
	if text, ok := msg.Content.(string); ok {
		r.renderStringContent(&sb, text, msg.Role)
		return sb.String()
	}

	// Handle content blocks
	blocks := r.extractContentBlocks(msg)
	if len(blocks) == 0 {
		return sb.String()
	}

	renderedText := false
	for _, block := range blocks {
		switch b := block.(type) {
		case *message.TextBlock:
			r.renderTextBlock(&sb, b, renderedText)
			renderedText = true
		case *message.ToolUseBlock:
			r.renderToolUseBlock(&sb, b)
			renderedText = false
		case *message.ToolResultBlock:
			if r.showToolResults {
				r.renderToolResultBlock(&sb, b)
			}
		}
	}

	return sb.String()
}

// extractContentBlocks extracts content blocks from message
func (r *MessageRenderer) extractContentBlocks(msg *message.Msg) []message.ContentBlock {
	if blocks, ok := msg.Content.([]message.ContentBlock); ok {
		return blocks
	}
	return nil
}

// renderStringContent renders simple string content
func (r *MessageRenderer) renderStringContent(sb *strings.Builder, content string, role types.Role) {
	switch role {
	case types.RoleUser:
		sb.WriteString(UserStyle.Render("You"))
		sb.WriteString("\n")
		sb.WriteString(ContentStyle.Render(content))
	case types.RoleAssistant:
		sb.WriteString(AssistantStyle.Render("Assistant"))
		sb.WriteString("\n")
		sb.WriteString(ContentStyle.Render(content))
	default:
		sb.WriteString(SystemStyle.Render(string(role)))
		sb.WriteString("\n")
		sb.WriteString(ContentStyle.Render(content))
	}
}

// renderTextBlock renders a text content block
func (r *MessageRenderer) renderTextBlock(sb *strings.Builder, block *message.TextBlock, isFollowUp bool) {
	text := strings.TrimSpace(block.Text)
	if text == "" {
		return
	}

	// Add spacing for follow-up text blocks
	if isFollowUp {
		sb.WriteString("\n")
	}

	// Try to parse as structured JSON (thought/intent format)
	if r.tryRenderStructuredThought(sb, text) {
		return
	}

	// Render with model symbol
	sb.WriteString(ModelSymbolStyle.Render(ModelSymbol))
	sb.WriteString(" ")
	sb.WriteString(AgentEmojiStyle.Render("🤖"))
	sb.WriteString(" ")
	sb.WriteString(AssistantStyle.Render("Assistant"))
	sb.WriteString("\n")

	// Render markdown content and trim leading/trailing newlines
	rendered := r.renderMarkdown(text)
	rendered = strings.Trim(rendered, "\n")

	// Don't write anything if content is empty after trimming
	if rendered == "" {
		return
	}

	lines := strings.Split(rendered, "\n")
	for _, line := range lines {
		// Skip empty lines
		if line == "" {
			continue
		}
		sb.WriteString(ModelIndent)
		sb.WriteString(line)
		sb.WriteString("\n")
	}
}

// tryRenderStructuredThought attempts to render JSON thought structure
func (r *MessageRenderer) tryRenderStructuredThought(sb *strings.Builder, text string) bool {
	var thought StructuredThought
	if err := json.Unmarshal([]byte(text), &thought); err != nil {
		return false
	}

	if thought.Thought == "" {
		return false
	}

	// Render tree structure
	sb.WriteString(TreeBranchStyle.Render(TreeBranch))
	sb.WriteString(" ")
	sb.WriteString(AssistantStyle.Render("Thought"))
	sb.WriteString("\n")

	sb.WriteString(TreeVerticalStyle.Render(TreeVertical))
	sb.WriteString(ContentStyle.Render(wrapText(thought.Thought, r.width-4)))
	sb.WriteString("\n")

	// Render intent if present
	if thought.Intent != "" {
		sb.WriteString(TreeBranchStyle.Render(TreeBranch))
		sb.WriteString(" ")
		sb.WriteString(ToolParamKeyStyle.Render("Intent"))
		sb.WriteString(": ")
		sb.WriteString(ContentStyle.Render(thought.Intent))
		sb.WriteString("\n")
	}

	// Render action if present
	if thought.Action != "" {
		sb.WriteString(TreeEndStyle.Render(TreeEnd))
		sb.WriteString(" ")
		sb.WriteString(ToolParamKeyStyle.Render("Action"))
		sb.WriteString(": ")
		sb.WriteString(ContentStyle.Render(thought.Action))
		sb.WriteString("\n")
	}

	return true
}

// renderToolUseBlock renders a tool use block
func (r *MessageRenderer) renderToolUseBlock(sb *strings.Builder, block *message.ToolUseBlock) {
	// Skip rendering the finish tool - it's used internally and shouldn't be shown
	if block.Name == "finish" {
		return
	}

	sb.WriteString("\n")
	sb.WriteString(ToolSymbolStyle.Render(ToolSymbol))
	sb.WriteString(" ")

	// Format tool call
	// Convert input from any to map[string]types.JSONSerializable
	var inputMap map[string]types.JSONSerializable
	if m, ok := block.Input.(map[string]any); ok {
		inputMap = make(map[string]types.JSONSerializable, len(m))
		for k, v := range m {
			inputMap[k] = v
		}
	}
	toolCall := r.formatToolCall(block.Name, inputMap)
	sb.WriteString(toolCall)
}

// formatToolCall formats a tool call with parameters
func (r *MessageRenderer) formatToolCall(name string, input map[string]types.JSONSerializable) string {
	var sb strings.Builder

	sb.WriteString(ToolNameStyle.Render(name))
	sb.WriteString("(")

	// Format parameters in deterministic order
	keys := make([]string, 0, len(input))
	for key := range input {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	first := true
	for _, key := range keys {
		value := input[key]
		if !first {
			sb.WriteString(", ")
		}
		first = false

		sb.WriteString(ToolParamKeyStyle.Render(key))
		sb.WriteString(": ")

		// Format value with truncation
		valueStr := r.formatValue(value)
		if len(valueStr) > MaxParamLength {
			valueStr = valueStr[:MaxParamLength-3] + "..."
		}
		sb.WriteString(ToolParamValueStyle.Render(valueStr))
	}

	sb.WriteString(")")
	return sb.String()
}

// formatValue formats a JSON value for display
func (r *MessageRenderer) formatValue(value types.JSONSerializable) string {
	if value == nil {
		return "null"
	}

	switch v := value.(type) {
	case string:
		// Quote strings
		if strings.ContainsAny(v, " \t\n\r\"") {
			return `"` + v + `"`
		}
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		return fmt.Sprintf("%g", v)
	case int:
		return fmt.Sprintf("%d", v)
	case []interface{}:
		// Serialize arrays as JSON
		if bytes, err := json.Marshal(v); err == nil {
			return string(bytes)
		}
		return "[...]"
	case map[string]interface{}:
		// Serialize maps as JSON
		if bytes, err := json.Marshal(v); err == nil {
			return string(bytes)
		}
		return "{...}"
	default:
		return "..."
	}
}

// renderToolResultBlock renders a tool result block
func (r *MessageRenderer) renderToolResultBlock(sb *strings.Builder, block *message.ToolResultBlock) {
	// Extract text content from output blocks
	output := r.extractToolOutput(block)
	if output == "" {
		return
	}

	sb.WriteString("\n")

	// Check if this is an edit/patch tool that should show full output
	isFullOutput := r.isFullOutputTool(block.Name)

	// Render result symbol
	sb.WriteString(ResultSymbolStyle.Render(ResultIndent + ResultSymbol + " "))

	// Process and render output
	lines := strings.Split(output, "\n")

	if !isFullOutput && len(lines) > DefaultResultLines {
		// Truncate output
		for i := 0; i < DefaultResultLines; i++ {
			line := r.truncateLine(lines[i])
			if i == 0 {
				sb.WriteString(ContentStyle.Render(line))
			} else {
				sb.WriteString("\n" + ResultIndent + "  " + ContentStyle.Render(line))
			}
		}
		// Add truncation indicator
		remaining := len(lines) - DefaultResultLines
		sb.WriteString("\n" + ResultIndent + "  ")
		sb.WriteString(ResultTruncatedStyle.Render("... +" + r.formatInt(remaining) + " lines"))
	} else {
		// Show full output
		for i, line := range lines {
			line = r.truncateLine(line)
			if i == 0 {
				sb.WriteString(ContentStyle.Render(line))
			} else {
				sb.WriteString("\n" + ResultIndent + "  " + ContentStyle.Render(line))
			}
		}
	}
}

// extractToolOutput extracts text from tool result output blocks
func (r *MessageRenderer) extractToolOutput(block *message.ToolResultBlock) string {
	var result strings.Builder
	for _, content := range block.Output {
		if textBlock, ok := content.(*message.TextBlock); ok {
			if result.Len() > 0 {
				result.WriteString("\n")
			}
			result.WriteString(textBlock.Text)
		}
	}
	return result.String()
}

// isFullOutputTool checks if a tool should show full output
func (r *MessageRenderer) isFullOutputTool(name string) bool {
	return tools.IsFullOutputTool(name)
}

// truncateLine truncates a line if it's too long
func (r *MessageRenderer) truncateLine(line string) string {
	if len(line) > MaxLineLength {
		return line[:MaxLineLength-3] + "..."
	}
	return line
}

// formatInt formats an integer as string
func (r *MessageRenderer) formatInt(n int) string {
	return fmt.Sprintf("%d", n)
}

// SetWidth updates the renderer width
func (r *MessageRenderer) SetWidth(width int) {
	r.width = width
}

// SetFullTextMode updates the full text mode setting
func (r *MessageRenderer) SetFullTextMode(enabled bool) {
	r.fullTextMode = enabled
}

// renderMarkdown renders markdown text to formatted string
func (r *MessageRenderer) renderMarkdown(text string) string {
	// Create glamour renderer with a fixed dark style
	// Use WithStandardStyle instead of WithAutoStyle to avoid OSC 11 sequences
	// that query terminal background color and leak into input
	renderer, err := glamour.NewTermRenderer(
		glamour.WithStandardStyle("dark"),
		glamour.WithWordWrap(r.width-4),
	)
	if err != nil {
		// Fall back to plain text
		return text
	}

	rendered, err := renderer.Render(text)
	if err != nil {
		return text
	}

	return rendered
}

// Pre-compiled regex patterns for performance
var (
	// Diff detection patterns with multiline flag
	diffPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?m)^diff --git`),
		regexp.MustCompile(`(?m)^\+\+\+ `),
		regexp.MustCompile(`(?m)^--- `),
		regexp.MustCompile(`(?m)^@@ -\d+,\d+ \+\d+,\d+ @@`),
	}

	// Code block extraction pattern (DOTALL mode for multiline matching)
	codeBlockRegex = regexp.MustCompile("(?s)```(\\w+)?\\n(.*?)```")

	// Language detection patterns
	goPattern         = regexp.MustCompile(`package\s+\w+|func\s+\w+\(|import\s+"`)
	pythonPattern     = regexp.MustCompile(`def\s+\w+\(|import\s+\w+|print\(|class\s+\w+:`)
	javascriptPattern = regexp.MustCompile(`const\s+|let\s+|var\s+|function\s+|=>`)
	phpPattern        = regexp.MustCompile(`<\?php|\$\w+\s*=`)
	cPattern          = regexp.MustCompile(`^\s*#include|int\s+main\s*\(`)
)

// isDiffContent checks if content is a git diff
func isDiffContent(text string) bool {
	for _, pattern := range diffPatterns {
		if pattern.MatchString(text) {
			return true
		}
	}
	return false
}

// extractCodeBlock extracts language and code from markdown code block
func extractCodeBlock(text string) (lang, code string) {
	matches := codeBlockRegex.FindStringSubmatch(text)
	if len(matches) >= 3 {
		return matches[1], matches[2]
	}
	return "", text
}

// detectLanguage attempts to detect the programming language
func detectLanguage(code string) string {
	// Simple heuristics for language detection
	if goPattern.MatchString(code) {
		return "go"
	}
	if pythonPattern.MatchString(code) {
		return "python"
	}
	if javascriptPattern.MatchString(code) {
		return "javascript"
	}
	if phpPattern.MatchString(code) {
		return "php"
	}
	if cPattern.MatchString(code) {
		return "c"
	}
	return ""
}

// RenderTurn renders a complete InteractionTurn to string
func (r *MessageRenderer) RenderTurn(turn *InteractionTurn) string {
	var sb strings.Builder

	// Render based on role
	switch turn.Role {
	case "user":
		r.renderUserTurn(&sb, turn)
	case "assistant":
		r.renderAssistantTurn(&sb, turn)
	case "system":
		r.renderSystemTurn(&sb, turn)
	}

	return sb.String()
}

// renderUserTurn renders a user turn
func (r *MessageRenderer) renderUserTurn(sb *strings.Builder, turn *InteractionTurn) {
	// Extract text content
	textBlocks := turn.GetTextBlocks()
	if len(textBlocks) > 0 {
		content := textBlocks[0].Text

		// Create user query style with light grey background
		userQueryStyle := lipgloss.NewStyle().
			Foreground(lipgloss.Color("#c0caf5")).
			Background(lipgloss.Color("#3b4261")).
			Padding(0, 1)

		// Prefix with "> " and apply highlighting style
		sb.WriteString(userQueryStyle.Render("> " + content))
	}
}

// renderAssistantTurn renders an assistant turn
func (r *MessageRenderer) renderAssistantTurn(sb *strings.Builder, turn *InteractionTurn) {
	// Check if this turn has any meaningful content (text or non-finish tools)
	hasContent := false
	for _, block := range turn.Blocks {
		switch b := block.(type) {
		case *message.TextBlock:
			if strings.TrimSpace(b.Text) != "" {
				hasContent = true
				break
			}
		case *message.ThinkingBlock:
			if strings.TrimSpace(b.Thinking) != "" {
				hasContent = true
				break
			}
		case *message.ToolUseBlock:
			// Skip finish tool - it's internal use only
			if b.Name != "finish" {
				hasContent = true
				break
			}
		case *message.ErrorBlock:
			hasContent = true
			break
		}
		if hasContent {
			break
		}
	}

	// Don't render anything if there's no meaningful content
	if !hasContent {
		return
	}

	// Get tool pairs for rendering
	toolPairs := turn.GetToolPairs()
	toolPairMap := make(map[string]*ToolPair)
	for i := range toolPairs {
		toolPairMap[toolPairs[i].Use.ID] = &toolPairs[i]
	}

	// Render blocks in order
	renderedText := false
	lastWasTool := false

	for _, block := range turn.Blocks {
		switch b := block.(type) {
		case *message.TextBlock:
			// Add spacing before text if we had content before
			if renderedText || lastWasTool {
				sb.WriteString("\n")
			}
			r.renderTextBlockInTurn(sb, b, len(toolPairs) > 0)
			renderedText = true
			lastWasTool = false

		case *message.ThinkingBlock:
			// Add spacing before thinking if we had content before
			if renderedText || lastWasTool {
				sb.WriteString("\n")
			}
			r.renderThinkingBlockInTurn(sb, b)
			renderedText = true
			lastWasTool = false

		case *message.ToolUseBlock:
			// Add spacing before tool if we rendered text
			if renderedText {
				sb.WriteString("\n")
			}
			r.renderToolUseBlockInTurn(sb, b)

			// Check if we have a result for this tool
			if pair, ok := toolPairMap[b.ID]; ok {
				r.renderToolResultBlockInTurn(sb, pair.Result)
			}

			renderedText = false
			lastWasTool = true

		case *message.ErrorBlock:
			// Add spacing if needed
			if renderedText || lastWasTool {
				sb.WriteString("\n")
			}
			r.renderErrorBlock(sb, b)
			renderedText = false
			lastWasTool = true
		}
	}
}

// renderThinkingBlockInTurn renders a thinking block within an assistant turn.
func (r *MessageRenderer) renderThinkingBlockInTurn(sb *strings.Builder, block *message.ThinkingBlock) {
	thinking := strings.TrimSpace(block.Thinking)
	if thinking == "" {
		return
	}

	// Render markdown and keep same indentation as text blocks.
	rendered := strings.Trim(r.renderMarkdown(thinking), "\n")
	if rendered == "" {
		return
	}

	lines := strings.Split(rendered, "\n")
	for i, line := range lines {
		if line == "" {
			continue
		}
		if i == 0 {
			sb.WriteString(ModelSymbolStyle.Render(ModelSymbol))
			sb.WriteString(" ")
		} else {
			sb.WriteString(ModelIndent)
		}
		sb.WriteString(line)
		sb.WriteString("\n")
	}
}

// renderSystemTurn renders a system turn
func (r *MessageRenderer) renderSystemTurn(sb *strings.Builder, turn *InteractionTurn) {
	sb.WriteString(SystemStyle.Render("System"))
	sb.WriteString("\n")

	textBlocks := turn.GetTextBlocks()
	if len(textBlocks) > 0 {
		content := textBlocks[0].Text
		sb.WriteString(ContentStyle.Render(content))
	}
}

// renderTextBlockInTurn renders a text block within a turn
func (r *MessageRenderer) renderTextBlockInTurn(sb *strings.Builder, block *message.TextBlock, hasTools bool) {
	text := strings.TrimSpace(block.Text)
	if text == "" {
		return
	}

	// Try to parse as structured thought (JSON)
	if r.tryRenderStructuredThought(sb, text) {
		return
	}

	// Render with markdown
	rendered := r.renderMarkdown(text)
	// Trim leading/trailing newlines from markdown rendering
	rendered = strings.Trim(rendered, "\n")

	// Don't write anything if content is empty after trimming
	if rendered == "" {
		return
	}

	lines := strings.Split(rendered, "\n")

	firstLine := true
	for _, line := range lines {
		// Skip empty lines
		if line == "" {
			continue
		}
		if firstLine {
			sb.WriteString(ModelSymbolStyle.Render(ModelSymbol))
			sb.WriteString(" ")
			firstLine = false
		} else {
			sb.WriteString(ModelIndent)
		}
		sb.WriteString(line)
		sb.WriteString("\n")
	}
}

// renderToolUseBlockInTurn renders a tool use within a turn
func (r *MessageRenderer) renderToolUseBlockInTurn(sb *strings.Builder, block *message.ToolUseBlock) {
	// Skip rendering the finish tool - it's used internally and shouldn't be shown
	if block.Name == "finish" {
		return
	}

	// Tool symbol and call
	sb.WriteString(ToolSymbolStyle.Render(ToolSymbol))
	sb.WriteString(" ")

	// Format tool call - convert input from any to map[string]types.JSONSerializable
	var inputMap map[string]types.JSONSerializable
	if m, ok := block.Input.(map[string]any); ok {
		inputMap = make(map[string]types.JSONSerializable, len(m))
		for k, v := range m {
			inputMap[k] = v
		}
	}
	toolCall := r.formatToolCall(block.Name, inputMap)
	sb.WriteString(toolCall)
	sb.WriteString("\n")
}

// renderToolResultBlockInTurn renders a tool result within a turn
func (r *MessageRenderer) renderToolResultBlockInTurn(sb *strings.Builder, block *message.ToolResultBlock) {
	// Extract text content
	output := r.extractToolOutput(block)
	if output == "" {
		return
	}

	// Result indicator with tree indentation
	sb.WriteString(ResultIndent)
	sb.WriteString(TreeEndStyle.Render(TreeEnd))
	sb.WriteString(" ")
	sb.WriteString(ResultLabelStyle.Render("Result:"))
	sb.WriteString("\n")

	// Check render mode
	showFull := r.fullTextMode || r.isFullOutputTool(block.Name)
	contentType := DetectContentType(output)

	if showFull {
		r.renderFullResult(sb, output, contentType)
	} else {
		r.renderTruncatedResult(sb, output, contentType)
	}
}

// renderFullResult renders complete tool output
func (r *MessageRenderer) renderFullResult(sb *strings.Builder, output string, contentType ContentType) {
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		sb.WriteString(ResultIndent)
		sb.WriteString("   ")
		sb.WriteString(r.truncateLine(line))
		sb.WriteString("\n")
	}
}

// renderTruncatedResult renders truncated tool output
func (r *MessageRenderer) renderTruncatedResult(sb *strings.Builder, output string, contentType ContentType) {
	lines := strings.Split(output, "\n")

	const defaultLines = 3
	showLines := defaultLines
	if len(lines) <= showLines {
		showLines = len(lines)
	}

	for i := 0; i < showLines; i++ {
		sb.WriteString(ResultIndent)
		sb.WriteString("   ")
		sb.WriteString(r.truncateLine(lines[i]))
		sb.WriteString("\n")
	}

	if len(lines) > defaultLines {
		omitted := len(lines) - defaultLines
		sb.WriteString(ResultIndent)
		sb.WriteString("   ")
		sb.WriteString(ResultTruncatedStyle.Render(fmt.Sprintf("… +%d lines", omitted)))
		sb.WriteString("\n")
	}
}

// renderErrorBlock renders an error block with tree structure
func (r *MessageRenderer) renderErrorBlock(sb *strings.Builder, block *message.ErrorBlock) {
	// Determine icon and label based on error type
	var icon, label string
	var style lipgloss.Style

	switch block.ErrorType {
	case message.ErrorTypePanic:
		icon = "💥"
		label = "Panic:"
		style = ErrorLabelStyle
	case message.ErrorTypeWarning:
		icon = "⚠️"
		label = "Warning:"
		style = ErrorWarningStyle
	case message.ErrorTypeAPI:
		icon = "❌"
		label = "API Error:"
		style = ErrorLabelStyle
	default: // ErrorTypeSystem
		icon = "❌"
		label = "Error:"
		style = ErrorLabelStyle
	}

	// Render with tree structure
	sb.WriteString(ResultIndent)
	sb.WriteString(TreeEndStyle.Render(TreeEnd))
	sb.WriteString(" ")
	sb.WriteString(ErrorIconStyle.Render(icon))
	sb.WriteString(" ")
	sb.WriteString(style.Render(label))
	sb.WriteString(" ")

	// Calculate available width for error message
	// Account for tree structure indentation: ResultIndent (4) + TreeEnd (2) + spaces (2) + icon (1-2) + label (5-12) + space (1)
	// Using 20 as a safe approximation
	availableWidth := r.width - 20
	if availableWidth < 20 {
		availableWidth = 20 // Minimum width to prevent breaking
	}

	// Wrap the error message
	wrappedMessage := wrapText(block.Message, availableWidth)
	lines := strings.Split(wrappedMessage, "\n")

	// Render first line
	if len(lines) > 0 {
		sb.WriteString(ContentStyle.Render(lines[0]))
	}

	// Render continuation lines with additional indentation
	continuationIndent := ResultIndent + ErrorContinuationIndent
	for i := 1; i < len(lines); i++ {
		sb.WriteString("\n")
		sb.WriteString(continuationIndent)
		sb.WriteString(ContentStyle.Render(lines[i]))
	}

	sb.WriteString("\n")
}
