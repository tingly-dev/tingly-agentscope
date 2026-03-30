package ui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"
)

// Input is a custom input component with autocomplete support
type Input struct {
	textarea    textarea.Model
	placeholder string
	width       int
	height      int

	// Popup state
	commandPopup  *Popup
	agentPopup    *Popup
	popupMode     PopupMode
	popupTrigger  string // The character that triggered the popup (@ or /)
	popupStartPos int    // Cursor position when popup was triggered

	// Agents for @ mention
	agents []AgentInfo

	// ESC handling for double-ESC to clear
	escPressed bool

	// Query history
	history *History

	// Pasteboard for large text pastes
	pasteboard    *Pasteboard
	pasteDetector *PasteDetector

	// Manual cursor position tracking
	cursorPos int
}

// Placeholder token format
const (
	placeholderTokenFormat = "<<PASTE:%d>>"
)

// AgentInfo holds information about an agent
type AgentInfo struct {
	Name        string
	Description string
	Model       string
}

// PopupMode indicates which popup is active
type PopupMode int

const (
	PopupModeNone PopupMode = iota
	PopupModeCommand
	PopupModeAgent
)

// NewInput creates a new input component
func NewInput() Input {
	ta := textarea.New()
	ta.Placeholder = "Type your message... (Enter to submit, Ctrl+Enter for new line)"
	ta.ShowLineNumbers = false
	// Use SetPromptFunc to only show ">" on the first line
	ta.SetPromptFunc(2, func(lineIdx int) string {
		if lineIdx == 0 {
			return "> "
		}
		return "  "
	})
	// Configure keymap to handle Ctrl+J for newlines
	// Note: Ctrl+Enter cannot be reliably detected in terminals (same as Enter)
	// Ctrl+J sends ASCII 10 (Line Feed) and IS reliably detected
	ta.KeyMap.InsertNewline = key.NewBinding(key.WithKeys("ctrl+j"), key.WithHelp("ctrl+j", "insert newline"))

	// Add line navigation key bindings
	// Ctrl+A: Move to beginning of line
	// Ctrl+E or End: Move to end of line
	ta.KeyMap.LineStart = key.NewBinding(key.WithKeys("ctrl+a"))
	ta.KeyMap.LineEnd = key.NewBinding(key.WithKeys("ctrl+e", "end"))

	// Add word navigation key bindings
	// Alt+Left/Alt+B or Ctrl+Left: Move to previous word (Emacs-style)
	// Alt+Right/Alt+F or Ctrl+Right: Move to next word (Emacs-style)
	// Note: Ctrl+Left/Right work in some terminals (e.g., iTerm2, Windows Terminal)
	ta.KeyMap.WordBackward = key.NewBinding(key.WithKeys("alt+left", "alt+b", "ctrl+left"))
	ta.KeyMap.WordForward = key.NewBinding(key.WithKeys("alt+right", "alt+f", "ctrl+right"))

	// Add word deletion key bindings
	// Ctrl+W or Alt+Backspace or Ctrl+Backspace: Delete previous word (Emacs-style)
	// Alt+D or Alt+Delete or Ctrl+Delete: Delete next word (Emacs-style)
	// Note: Ctrl+Backspace works in some terminals (e.g., iTerm2, Windows Terminal)
	ta.KeyMap.DeleteWordBackward = key.NewBinding(key.WithKeys("ctrl+w", "alt+backspace", "ctrl+backspace"))
	ta.KeyMap.DeleteWordForward = key.NewBinding(key.WithKeys("alt+d", "alt+delete", "ctrl+delete"))

	ta.Focus()

	return Input{
		textarea:      ta,
		placeholder:   ta.Placeholder,
		commandPopup:  CommandPopup(),
		agentPopup:    AgentPopup(),
		popupMode:     PopupModeNone,
		agents:        []AgentInfo{},
		history:       NewHistory(),
		pasteboard:    NewPasteboard(),
		pasteDetector: NewPasteDetector(),
		cursorPos:     0, // Initialize cursor position
	}
}

// SetAgents sets the available agents for @ mention
func (i *Input) SetAgents(agents []AgentInfo) {
	i.agents = agents

	// Convert to popup items
	items := make([]PopupItem, len(agents))
	for idx, agent := range agents {
		desc := agent.Description
		if desc == "" {
			desc = agent.Model
		}
		items[idx] = PopupItem{
			Title:       "@" + agent.Name,
			Description: desc,
			Icon:        "🤖",
			Value:       agent.Name,
		}
	}
	i.agentPopup.SetItems(items)
}

// SetSize sets the input size
func (i *Input) SetSize(width, height int) {
	i.width = width
	i.height = height
	i.textarea.SetWidth(width)
	i.textarea.SetHeight(height)
}

// Focus focuses the input
func (i *Input) Focus() {
	i.textarea.Focus()
}

// Blur removes focus from the input
func (i *Input) Blur() {
	i.textarea.Blur()
}

// Value returns the current input value
func (i *Input) Value() string {
	return i.textarea.Value()
}

// GetValueForSubmit returns the input value with all placeholder tokens resolved
// This should be called when submitting the query to ensure pasteboard content is included
func (i *Input) GetValueForSubmit() string {
	value := i.textarea.Value()
	// First expand any tokens to display format
	expanded := i.expandPlaceholders(value)
	// Then resolve display format to actual content
	return i.resolvePlaceholders(expanded)
}

// SetValue sets the input value
func (i *Input) SetValue(value string) {
	i.textarea.SetValue(value)
	i.cursorPos = len(value)
}

// Cursor returns the current cursor position
func (i *Input) Cursor() int {
	return i.cursorPos
}

// Reset clears the input
func (i *Input) Reset() {
	i.textarea.SetValue("")
	i.cursorPos = 0
	i.hidePopups()
	// Ensure textarea remains focused after reset
	i.textarea.Focus()
	i.history.Reset()
}

// AddToHistory adds a query to the history
func (i *Input) AddToHistory(query string) {
	i.history.Add(query)
}

// SetHistory replaces the history with the given queries
func (i *Input) SetHistory(queries []string) {
	i.history.SetQueries(queries)
}

// GetHistory returns the history component
func (i *Input) GetHistory() *History {
	return i.history
}

// isCursorOnFirstLine returns true if cursor is on the first line of input
func (i *Input) isCursorOnFirstLine() bool {
	// For bash-style history navigation:
	// - Allow Up to navigate history when input is empty (no matter what)
	// - Also allow when on the first line (no newlines before cursor)
	// - IMPORTANT: If already browsing history, always allow navigation
	if i.history.IsBrowsing() {
		return true
	}
	value := i.textarea.Value()
	if value == "" {
		return true
	}
	return strings.Count(value, "\n") == 0
}

// isCursorOnLastLine returns true if cursor is on the last line of input
func (i *Input) isCursorOnLastLine() bool {
	// For bash-style history navigation:
	// - Allow Down to navigate history when input is empty (no matter what)
	// - Also allow when on the last line (no newlines after cursor)
	// - IMPORTANT: If already browsing history, always allow navigation
	if i.history.IsBrowsing() {
		return true
	}
	value := i.textarea.Value()
	if value == "" {
		return true
	}
	return strings.Count(value, "\n") == 0
}

// ShouldHandleHistoryNavigation returns true if Up/Down should be handled for history navigation
// For bash-style history:
// - "up" should always be handled (to start browsing history or go to previous entry)
// - "down" should only be handled if currently browsing history (to go to next entry)
// If input has multiple lines, Up/Down should move cursor within the textarea, not navigate history
func (i *Input) ShouldHandleHistoryNavigation(direction string) bool {
	// Count newlines in the input
	value := i.textarea.Value()
	newlineCount := strings.Count(value, "\n")

	// If input has multiple lines, let textarea handle cursor movement
	if newlineCount > 0 {
		return false
	}

	// For single-line or empty input:
	// - "up" should always be handled for history navigation
	// - "down" should only be handled if currently browsing history
	if direction == "up" {
		return true
	}
	// direction == "down"
	return i.history.IsBrowsing()
}

// IsPopupVisible returns true if any popup is visible
func (i *Input) IsPopupVisible() bool {
	return i.popupMode != PopupModeNone
}

// GetContentHeight returns the number of lines in the input
func (i *Input) GetContentHeight() int {
	value := i.textarea.Value()
	if value == "" {
		return 1
	}
	lines := strings.Count(value, "\n") + 1
	return lines
}

// GetSelectedPopupItem returns the currently selected popup item
func (i *Input) GetSelectedPopupItem() (PopupItem, bool) {
	switch i.popupMode {
	case PopupModeCommand:
		return i.commandPopup.GetSelected()
	case PopupModeAgent:
		return i.agentPopup.GetSelected()
	default:
		return PopupItem{}, false
	}
}

// hidePopups hides all popups
func (i *Input) hidePopups() {
	i.popupMode = PopupModeNone
	i.commandPopup.Hide()
	i.agentPopup.Hide()
	i.popupTrigger = ""
	i.popupStartPos = 0
}

// showCommandPopup shows the command popup
func (i *Input) showCommandPopup() {
	i.popupMode = PopupModeCommand
	i.commandPopup.SetCommandItems()
	i.commandPopup.Show()
	i.popupTrigger = "/"
	i.popupStartPos = i.Cursor()
}

// showAgentPopup shows the agent popup
func (i *Input) showAgentPopup() {
	if len(i.agents) == 0 {
		return
	}
	i.popupMode = PopupModeAgent
	i.agentPopup.Show()
	i.popupTrigger = "@"
	i.popupStartPos = i.Cursor()
}

// updatePopupFilter updates the popup filter based on current input
func (i *Input) updatePopupFilter() {
	value := i.textarea.Value()

	switch i.popupMode {
	case PopupModeCommand:
		// Filter based on text after "/"
		if strings.HasPrefix(value, "/") {
			prefix := strings.TrimPrefix(value, "/")
			i.commandPopup.Filter(prefix)
		}

	case PopupModeAgent:
		// Find @ position and filter after it
		if idx := strings.LastIndex(value, "@"); idx != -1 && idx < len(value) {
			prefix := value[idx+1:]
			// Only filter if no space after @
			if !strings.Contains(prefix, " ") {
				i.agentPopup.Filter(prefix)
			}
		}
	}
}

// shouldShowPopup checks if we should show a popup based on input
func (i *Input) shouldShowPopup() {
	value := i.textarea.Value()
	cursorPos := i.Cursor()

	// Check for / command trigger at start
	if strings.HasPrefix(value, "/") && cursorPos > 0 {
		// Only show if there's no space yet (still typing command)
		if !strings.Contains(value, " ") {
			if i.popupMode != PopupModeCommand {
				i.showCommandPopup()
			}
		} else {
			i.hidePopups()
		}
		return
	}

	// Check for @ agent trigger
	if idx := strings.LastIndex(value, "@"); idx != -1 && idx < cursorPos {
		// Check that @ is at a word boundary
		if idx > 0 {
			prevChar := value[idx-1]
			if isWordChar(prevChar) {
				i.hidePopups()
				return
			}
		}

		// Check no space between @ and cursor
		afterAt := value[idx+1 : cursorPos]
		if !strings.Contains(afterAt, " ") {
			if i.popupMode != PopupModeAgent {
				i.showAgentPopup()
				i.popupStartPos = idx
			}
			return
		}
	}

	// Hide popups if conditions not met
	if i.popupMode != PopupModeNone {
		i.hidePopups()
	}
}

// insertPopupItem inserts the selected popup item into the input
func (i *Input) insertPopupItem() bool {
	item, ok := i.GetSelectedPopupItem()
	if !ok {
		return false
	}

	value := i.textarea.Value()

	switch i.popupMode {
	case PopupModeCommand:
		// Replace entire input with command
		i.textarea.SetValue("/" + item.Value + " ")
		i.hidePopups()
		return true

	case PopupModeAgent:
		// Insert agent mention at @ position
		if i.popupStartPos >= 0 && i.popupStartPos < len(value) {
			before := value[:i.popupStartPos]
			after := value[i.popupStartPos:]

			// Remove the @ and any typed chars after it
			if idx := strings.Index(after, "@"); idx != -1 {
				after = after[idx+1:]
				// Remove any partial agent name
				if spaceIdx := strings.Index(after, " "); spaceIdx != -1 {
					after = after[spaceIdx:]
				} else {
					after = ""
				}
			}

			i.textarea.SetValue(before + "@" + item.Value + " " + strings.TrimSpace(after))
			i.hidePopups()
			return true
		}
	}

	return false
}

// Init initializes the input
func (i Input) Init() tea.Cmd {
	return textarea.Blink
}

// Update handles messages
func (i Input) Update(msg tea.Msg) (Input, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.KeyMsg:
		// Reset timing-based paste detector on navigation and special keys
		// This prevents false positives from fast typing + navigation
		switch msg.Type {
		case tea.KeyUp, tea.KeyDown, tea.KeyLeft, tea.KeyRight, tea.KeyHome, tea.KeyEnd,
			tea.KeyEnter, tea.KeyTab, tea.KeyShiftTab, tea.KeyEsc, tea.KeyBackspace, tea.KeyDelete:
			i.pasteDetector.Reset()
		}

		switch msg.Type {
		case tea.KeyTab:
			// Tab cycles through popup items or expands placeholders
			if i.IsPopupVisible() {
				if i.popupMode == PopupModeCommand {
					i.commandPopup.Next()
				} else if i.popupMode == PopupModeAgent {
					i.agentPopup.Next()
				}
				return i, nil
			}

			// Try to expand placeholder at cursor position
			if i.tryExpandPlaceholder() {
				return i, nil
			}

			// Fall through to normal Tab behavior (textarea will handle it)

		case tea.KeyShiftTab:
			// Shift+Tab cycles backwards
			if i.IsPopupVisible() {
				if i.popupMode == PopupModeCommand {
					i.commandPopup.Prev()
				} else if i.popupMode == PopupModeAgent {
					i.agentPopup.Prev()
				}
				return i, nil
			}

		case tea.KeyUp:
			// Up arrow cycles backwards through popup items or navigates history
			if i.IsPopupVisible() {
				if i.popupMode == PopupModeCommand {
					i.commandPopup.Prev()
				} else if i.popupMode == PopupModeAgent {
					i.agentPopup.Prev()
				}
				return i, nil
			}
			// If cursor is on first line, navigate to previous history entry
			if i.isCursorOnFirstLine() {
				// Save current input as draft
				if !i.history.IsBrowsing() {
					i.history.SetDraft(i.textarea.Value())
				}
				prevQuery := i.history.Previous()
				i.textarea.SetValue(prevQuery)
				// Move cursor to end
				i.textarea.CursorStart()
				i.textarea.CursorEnd()
				return i, nil
			}
			// Otherwise, let textarea handle it (move to previous line)

		case tea.KeyDown:
			// Down arrow cycles forward through popup items or navigates history
			if i.IsPopupVisible() {
				if i.popupMode == PopupModeCommand {
					i.commandPopup.Next()
				} else if i.popupMode == PopupModeAgent {
					i.agentPopup.Next()
				}
				return i, nil
			}
			// If cursor is on last line, navigate to next history entry
			if i.isCursorOnLastLine() {
				nextQuery := i.history.Next()
				i.textarea.SetValue(nextQuery)
				// Move cursor to end
				i.textarea.CursorStart()
				i.textarea.CursorEnd()
				return i, nil
			}
			// Otherwise, let textarea handle it (move to next line)

		case tea.KeyEnter:
			// If popup visible, select item
			if i.IsPopupVisible() {
				if i.insertPopupItem() {
					return i, nil
				}
			}
			// Otherwise, Enter is handled by parent

		case tea.KeyEsc:
			// Hide popups on Escape, or clear input on double ESC
			if i.IsPopupVisible() {
				i.hidePopups()
				i.escPressed = false
				return i, nil
			}
			if i.escPressed {
				// Double ESC - clear input
				i.Reset()
				i.escPressed = false
				return i, nil
			}
			// First ESC press - set flag
			i.escPressed = true
			return i, nil

		case tea.KeyRunes:
			// Reset ESC flag on any character input
			i.escPressed = false
			// Reset history browsing when user starts typing
			if i.history.IsBrowsing() {
				i.history.Reset()
			}

			// Method 1: Check if this is a paste event via bracketed paste mode (primary)
			if msg.Paste {
				// User pasted content - create placeholder for multi-line content
				pasteContent := string(msg.Runes)
				if i.pasteDetector.IsPaste(pasteContent) {
					// Store content in pasteboard and get display text
					entry := i.pasteboard.Add(pasteContent)
					displayText := formatPlaceholderDisplay(entry.ID, entry.Lines)

					// Insert display text at cursor position
					currentValue := i.textarea.Value()
					cursorPos := i.Cursor()
					before := currentValue[:cursorPos]
					after := currentValue[cursorPos:]
					i.textarea.SetValue(before + displayText + after)

					// Move cursor after display text
					newCursorPos := cursorPos + len(displayText)
					i.textarea.SetCursor(newCursorPos)
					i.cursorPos = newCursorPos

					// Don't fall through to normal processing
					return i, nil
				}
				// For small pastes without newlines, fall through to normal processing
			}

			// Method 2: Timing-based paste detection (fallback for when bracketed paste is not available)
			// This is useful for:
			// - Terminals that don't support bracketed paste mode
			// - Remote sessions over SSH with limited terminal support
			// - Cases where bracketed paste mode got disabled
			if pasteContent := i.pasteDetector.OnKeyRunes(msg.Runes); pasteContent != "" {
				if i.pasteDetector.IsPaste(pasteContent) {
					// Store content in pasteboard and get display text
					entry := i.pasteboard.Add(pasteContent)
					displayText := formatPlaceholderDisplay(entry.ID, entry.Lines)

					// Insert display text at cursor position
					currentValue := i.textarea.Value()
					cursorPos := i.Cursor()
					before := currentValue[:cursorPos]
					after := currentValue[cursorPos:]
					i.textarea.SetValue(before + displayText + after)

					// Move cursor after display text
					newCursorPos := cursorPos + len(displayText)
					i.textarea.SetCursor(newCursorPos)
					i.cursorPos = newCursorPos

					// Reset detector after handling paste
					i.pasteDetector.Reset()

					// Don't fall through to normal processing
					return i, nil
				}
				// Paste detected but not paste-worthy, reset for next input
				i.pasteDetector.Reset()
			}

			// Check for trigger characters (only for single-character, non-paste input)
			if !msg.Paste && len(msg.Runes) == 1 {
				switch msg.Runes[0] {
				case '/':
					// Show command popup when / is typed at start
					if i.Cursor() == 0 {
						i.showCommandPopup()
					}
				case '@':
					// Check if @ is at word boundary
					value := i.textarea.Value()
					cursorPos := i.Cursor()
					if cursorPos == 0 || (cursorPos > 0 && !isWordChar(value[cursorPos-1])) {
						i.showAgentPopup()
						i.popupStartPos = cursorPos
					}
				}
			}
		}
	}

	// Update textarea
	i.textarea, cmd = i.textarea.Update(msg)

	// Update our manual cursor position tracking based on the key pressed
	if msg, ok := msg.(tea.KeyMsg); ok {
		valueLen := len(i.textarea.Value())
		switch msg.Type {
		case tea.KeyRunes:
			// Characters inserted - move cursor forward
			i.cursorPos += len(msg.Runes)
		case tea.KeyBackspace:
			// Character deleted - move cursor backward
			if i.cursorPos > 0 {
				i.cursorPos--
			}
		case tea.KeyDelete:
			// Delete key - cursor stays in place
		case tea.KeyLeft:
			// Left arrow - move cursor backward
			if i.cursorPos > 0 {
				i.cursorPos--
			}
		case tea.KeyRight:
			// Right arrow - move cursor forward
			if i.cursorPos < valueLen {
				i.cursorPos++
			}
		case tea.KeyUp:
			// Up arrow - move to beginning
			i.cursorPos = 0
		case tea.KeyDown:
			// Down arrow - move to end
			i.cursorPos = valueLen
		case tea.KeyHome:
			// Home key - move to beginning
			i.cursorPos = 0
		case tea.KeyEnd:
			// End key - move to end
			i.cursorPos = valueLen
		case tea.KeyEnter:
			// Enter key - move to end (after newline)
			i.cursorPos = valueLen
		}
	}

	// Update popup visibility based on new input
	if msg, ok := msg.(tea.KeyMsg); ok {
		// Only update popups on character changes, not navigation
		switch msg.Type {
		case tea.KeyRunes, tea.KeyBackspace, tea.KeyDelete:
			// Reset history browsing when editing
			if i.history.IsBrowsing() {
				i.history.Reset()
			}
			i.shouldShowPopup()
			i.updatePopupFilter()
		}
	}

	return i, cmd
}

// View renders the input and any visible popups
func (i Input) View() string {
	var views []string

	// Add popup if visible
	switch i.popupMode {
	case PopupModeCommand:
		views = append(views, i.commandPopup.View())
	case PopupModeAgent:
		views = append(views, i.agentPopup.View())
	}

	// Just render the textarea directly - placeholder display text is already in the value
	views = append(views, i.textarea.View())

	return strings.Join(views, "\n")
}

// isWordChar returns true if the character is a word character
func isWordChar(c byte) bool {
	return (c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') ||
		c == '_'
}

// formatPlaceholderDisplay formats the display text for a placeholder
func formatPlaceholderDisplay(id int, lines int) string {
	if lines > maxLinesForExactDisplay {
		return fmt.Sprintf(placeholderDisplayLarge, id, maxLinesForExactDisplay)
	}
	return fmt.Sprintf(placeholderDisplayFormat, id, lines)
}

// formatPlaceholderToken formats a placeholder token for a given paste ID
func formatPlaceholderToken(id int) string {
	return fmt.Sprintf(placeholderTokenFormat, id)
}

// tryExpandPlaceholder attempts to expand a placeholder display text
// Returns true if a placeholder was expanded, false otherwise
func (i *Input) tryExpandPlaceholder() bool {
	value := i.textarea.Value()
	cursorPos := i.Cursor()

	// Pattern to match placeholder display text: [Pasted text #N - X Lines] or [Pasted text #N - X+ Lines]
	displayPattern := regexp.MustCompile(`\[Pasted text #(\d+) - (\d+)(\+)? Lines\]`)

	// Find all placeholder display texts
	matches := displayPattern.FindAllStringSubmatchIndex(value, -1)
	if len(matches) == 0 {
		return false // No placeholders found
	}

	// Check if cursor is within any placeholder display text
	for _, match := range matches {
		// match[0] is start, match[1] is end
		placeholderStart := match[0]
		placeholderEnd := match[1]

		// Check if cursor is within this placeholder
		if cursorPos >= placeholderStart && cursorPos <= placeholderEnd {
			// Extract ID from the full match
			fullMatch := value[placeholderStart:placeholderEnd]
			submatches := displayPattern.FindStringSubmatch(fullMatch)
			if len(submatches) < 2 {
				continue
			}

			idStr := submatches[1]
			id, err := strconv.Atoi(idStr)
			if err != nil {
				continue
			}

			// Get content from pasteboard
			content, ok := i.pasteboard.Get(id)
			if !ok {
				continue // Missing entry, skip
			}

			// Replace placeholder display text with actual content
			before := value[:placeholderStart]
			after := value[placeholderEnd:]
			newValue := before + content + after
			i.textarea.SetValue(newValue)

			return true
		}
	}

	return false
}

// Placeholder display format
const (
	placeholderDisplayFormat = "[Pasted text #%d - %d Lines]"
	placeholderDisplayLarge  = "[Pasted text #%d - %d+ Lines]"
	maxLinesForExactDisplay  = 9999
)

// placeholderTokenPattern is the regex pattern to find placeholder tokens
var placeholderTokenPattern = regexp.MustCompile(`<<PASTE:(\d+)>>`)

// mapCursorPosition maps a cursor position from raw value to display value
// accounting for placeholder expansions
func (i *Input) mapCursorPosition(rawValue string, cursorPos int) int {
	matches := placeholderTokenPattern.FindAllStringSubmatchIndex(rawValue, -1)
	offset := 0

	for _, match := range matches {
		// match[0] is start of placeholder, match[1] is end
		placeholderStart := match[0]
		placeholderEnd := match[1]

		// Extract ID to get display length
		placeholderText := rawValue[placeholderStart:placeholderEnd]
		submatch := placeholderTokenPattern.FindStringSubmatch(placeholderText)
		if len(submatch) < 2 {
			continue
		}

		idStr := submatch[1]
		id, err := strconv.Atoi(idStr)
		if err != nil {
			continue
		}

		// Get the display text for this placeholder
		content, ok := i.pasteboard.Get(id)
		if !ok {
			continue
		}

		// Calculate display text length
		lines := countLines(content)
		var displayText string
		if lines > maxLinesForExactDisplay {
			displayText = fmt.Sprintf(placeholderDisplayLarge, id, maxLinesForExactDisplay)
		} else {
			displayText = fmt.Sprintf(placeholderDisplayFormat, id, lines)
		}

		// If cursor is before this placeholder, no change needed
		if cursorPos <= placeholderStart {
			break
		}

		// Calculate length difference
		rawLength := placeholderEnd - placeholderStart
		displayLength := len(displayText)
		lengthDiff := displayLength - rawLength

		// If cursor is inside or after the placeholder
		if cursorPos > placeholderStart {
			// If cursor is inside placeholder, move to end of display
			if cursorPos < placeholderEnd {
				cursorPos = placeholderStart + displayLength
			} else {
				// Cursor is after placeholder, add the difference
				offset += lengthDiff
			}
		}
	}

	return cursorPos + offset
}

// expandPlaceholders replaces placeholder tokens with display text
func (i *Input) expandPlaceholders(text string) string {
	return placeholderTokenPattern.ReplaceAllStringFunc(text, func(match string) string {
		// Extract ID from token
		matches := placeholderTokenPattern.FindStringSubmatch(match)
		if len(matches) < 2 {
			return match // Malformed token, return as-is
		}

		idStr := matches[1]
		id, err := strconv.Atoi(idStr)
		if err != nil {
			return match // Invalid ID, return as-is
		}

		// Get entry from pasteboard
		content, ok := i.pasteboard.Get(id)
		if !ok {
			return match // Missing entry, return token as-is
		}

		// Count lines for display
		lines := countLines(content)

		// Format display text
		if lines > maxLinesForExactDisplay {
			return fmt.Sprintf(placeholderDisplayLarge, id, maxLinesForExactDisplay)
		}
		return fmt.Sprintf(placeholderDisplayFormat, id, lines)
	})
}

// resolvePlaceholders replaces placeholder display text with actual pasteboard content
// This is used when submitting the query to get the full content
func (i *Input) resolvePlaceholders(text string) string {
	// Pattern to match placeholder display text: [Pasted text #N - X Lines] or [Pasted text #N - X+ Lines]
	displayPattern := regexp.MustCompile(`\[Pasted text #(\d+) - (\d+)(\+)? Lines\]`)

	return displayPattern.ReplaceAllStringFunc(text, func(match string) string {
		// Extract ID from the match
		submatches := displayPattern.FindStringSubmatch(match)
		if len(submatches) < 2 {
			return match // Malformed match, return as-is
		}

		idStr := submatches[1]
		id, err := strconv.Atoi(idStr)
		if err != nil {
			return match // Invalid ID, return as-is
		}

		// Get content from pasteboard
		content, ok := i.pasteboard.Get(id)
		if !ok {
			// Missing entry - leave placeholder as-is (user will see it in the response)
			// This could happen if pasteboard was cleared or entry expired
			return match
		}

		// Return actual content for submission
		return content
	})
}

// isTerminalEscapeSequence checks if the input string contains terminal escape sequence fragments
// that leak into raw mode input. This includes OSC, CSI, and other control sequences.
// Examples: OSC 11 (ESC ] 11 ; rgb : ...), CSI (ESC [ 21 ; 1 R), etc.
func isTerminalEscapeSequence(s string) bool {
	// Empty strings are fine
	if s == "" {
		return false
	}

	// Check for escape character (0x1b) or 8-bit control characters
	if strings.Contains(s, "\x1b") || strings.Contains(s, "\x9b") ||
		strings.Contains(s, "\x9d") || strings.Contains(s, "\x8e") ||
		strings.Contains(s, "\x8f") {
		return true
	}

	// Check for backslash (0x5c) which appears in corrupted sequences like \] \c etc.
	// These are often escape sequence fragments that got corrupted
	if strings.Contains(s, "\x5c") {
		// If there's a backslash followed by brackets, hex chars, or other patterns
		// This indicates corrupted escape sequences
		if matched, _ := regexp.MatchString(`\\+[\]\[]`, s); matched {
			return true
		}
		// Backslash followed by letters like c, x, etc. (\c, \x)
		if matched, _ := regexp.MatchString(`\\+[a-zA-Z]`, s); matched {
			return true
		}
	}

	// Pattern: OSC sequence fragments (start with ] after ESC was consumed)
	// OSC 11 for background color: ]11;rgb:... or just ]]]]] sequences
	if strings.Contains(s, "]") {
		// If it contains typical OSC patterns, filter it
		if matched, _ := regexp.MatchString(`\d+;rgb:`, s); matched {
			return true
		}
		// Multiple ] in sequence suggests OSC fragments
		if matched, _ := regexp.MatchString(`\]{2,}`, s); matched {
			return true
		}
		// ] followed by hex patterns
		if matched, _ := regexp.MatchString(`\][0-9a-fA-F]`, s); matched {
			return true
		}
	}

	// Pattern: CSI sequence fragments like [21;1R or [13;1R (Cursor Position Report)
	// CSI sequences start with [ (after ESC) and end with a letter
	if matched, _ := regexp.MatchString(`\[\d+;\d+[A-Za-z]`, s); matched {
		return true
	}

	// Pattern: Contains "rgb:" which is typical of OSC color responses
	if strings.Contains(s, "rgb:") {
		return true
	}

	// Pattern: Looks like OSC 11 or similar numeric response
	if matched, _ := regexp.MatchString(`^\d+;rgb:`, s); matched {
		return true
	}

	// Pattern: Contains hex color fragments typical of OSC responses
	if matched, _ := regexp.MatchString(`[0-9a-fA-F]{4}/[0-9a-fA-F]{4}`, s); matched {
		return true
	}

	// Pattern: Contains common OSC sequence fragments that shouldn't be typed
	if strings.Contains(s, "0c0c") || strings.Contains(s, ";rgb:") ||
		strings.Contains(s, "/0c") || strings.Contains(s, "c0c/") {
		return true
	}

	// Pattern: Looks like a CSI response variant (e.g., 13;1R, 11;1R)
	if matched, _ := regexp.MatchString(`\d+;\d+[A-Za-z]`, s); matched {
		return true
	}

	// Pattern: Any remaining control characters (0x00-0x1f except common whitespace)
	for _, r := range s {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
			return true
		}
	}

	return false
}
