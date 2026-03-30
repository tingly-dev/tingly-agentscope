package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/tingly-dev/lucybot/internal/session"
)

// SessionPickerMsg is sent when a session is selected
type SessionPickerMsg struct {
	SessionID string
	Session   *session.Session
}

// SessionPickerCloseMsg is sent when the picker is closed without selection
type SessionPickerCloseMsg struct{}

// SessionDeletedMsg is sent when a session is deleted
type SessionDeletedMsg struct {
	SessionID string
}

// sessionPickerModel is the Bubble Tea model for session selection
type sessionPickerModel struct {
	list           list.Model
	sessions       []*session.SessionInfo
	store          session.Store
	quitting       bool
	deleteConfirm  bool
	selectedID     string
	confirmChoice  int // 0 = No, 1 = Yes
}

// newSessionPickerModel creates a new session picker model for testing
func newSessionPickerModel(sessions []*session.SessionInfo) *sessionPickerModel {
	items := make([]list.Item, len(sessions))
	for i, s := range sessions {
		items[i] = sessionItem{*s}
	}

	l := list.New(items, list.NewDefaultDelegate(), 0, 0)
	l.Title = "Available Sessions"
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(false)
	l.DisableQuitKeybindings()

	return &sessionPickerModel{
		list:     l,
		sessions: sessions,
	}
}

// newSessionPicker creates a new session picker
func newSessionPicker(sessions []*session.SessionInfo, store session.Store) *sessionPickerModel {
	items := make([]list.Item, len(sessions))
	for i, s := range sessions {
		items[i] = sessionItem{*s}
	}

	l := list.New(items, list.NewDefaultDelegate(), 0, 0)
	l.Title = "Available Sessions"
	l.SetShowStatusBar(false)
	l.SetFilteringEnabled(false)
	l.DisableQuitKeybindings()

	return &sessionPickerModel{
		list:     l,
		sessions: sessions,
		store:    store,
	}
}

// Init implements tea.Model
func (m *sessionPickerModel) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model
func (m *sessionPickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// If showing delete confirmation, handle those keys first
	if m.deleteConfirm {
		switch msg := msg.(type) {
		case tea.KeyMsg:
			switch msg.Type {
			case tea.KeyLeft, tea.KeyRight, tea.KeyUp, tea.KeyDown:
				// Toggle between Yes (1) and No (0)
				m.confirmChoice = 1 - m.confirmChoice
				return m, nil
			case tea.KeyEnter, tea.KeySpace:
				// Confirm choice
				if m.confirmChoice == 1 {
					// User selected Yes - proceed with deletion
					// Capture session ID before clearing state
					sessionID := m.selectedID
					m.deleteConfirm = false
					m.selectedID = ""
					m.confirmChoice = 0
					// Return immediately with the deletion command - don't let list handle this key
					return m, func() tea.Msg {
						return SessionDeletedMsg{SessionID: sessionID}
					}
				}
				// User selected No - cancel deletion
				m.deleteConfirm = false
				m.selectedID = ""
				m.confirmChoice = 0
				// Return immediately to prevent list from handling this key
				return m, nil
			case tea.KeyEsc:
				// Cancel deletion
				m.deleteConfirm = false
				m.selectedID = ""
				m.confirmChoice = 0
				return m, nil
			}
		}
		return m, nil
	}

	switch msg := msg.(type) {
	case SessionDeletedMsg:
		// Clear delete confirmation state when deletion is complete
		m.deleteConfirm = false
		m.selectedID = ""
		m.confirmChoice = 0
		return m, nil

	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyCtrlC, tea.KeyEsc:
			m.quitting = true
			return m, tea.Quit

		case tea.KeyEnter, tea.KeySpace:
			// Confirm selection with Enter or Spacebar
			if m.list.Cursor() >= 0 && m.list.Cursor() < len(m.sessions) {
				selected := m.sessions[m.list.Cursor()]
				return m, func() tea.Msg {
					return SessionPickerMsg{SessionID: selected.ID}
				}
			}

		case tea.KeyDelete:
			// Show delete confirmation dialog
			if m.list.Cursor() >= 0 && m.list.Cursor() < len(m.sessions) {
				m.deleteConfirm = true
				m.selectedID = m.sessions[m.list.Cursor()].ID
				m.confirmChoice = 0 // Default to No
				return m, nil
			}
		}
	}

	var cmd tea.Cmd
	m.list, cmd = m.list.Update(msg)
	return m, cmd
}

// View implements tea.Model
func (m *sessionPickerModel) View() string {
	if m.quitting {
		return ""
	}

	// If showing delete confirmation, overlay it
	if m.deleteConfirm {
		listView := m.list.View()
		confirmDialog := m.renderDeleteConfirm()
		return "\n" + listView + "\n\n " + m.renderHint() + "\n" + confirmDialog
	}

	// Normal view
	listView := m.list.View()
	return "\n" + listView + "\n\n " + m.renderHint() + "\n"
}

func (m *sessionPickerModel) renderHint() string {
	if m.deleteConfirm {
		return "←/→: choose  •  Enter/Space: confirm  •  Esc: cancel"
	}
	return " ↑/↓: navigate  •  Space/Enter: select  •  Delete: delete  •  Esc: cancel"
}

func (m *sessionPickerModel) renderDeleteConfirm() string {
	// Get selected session info
	var sessionTitle string
	for _, s := range m.sessions {
		if s.ID == m.selectedID {
			sessionTitle = truncateString(s.FirstQuery, 40)
			if sessionTitle == "" {
				sessionTitle = s.Name
			}
			if sessionTitle == "" {
				sessionTitle = s.ID
			}
			break
		}
	}

	// Dialog styles
	dialogStyle := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("#f7768e")). // Red border for warning
		Background(lipgloss.Color("#1a1b26")).
		Padding(1, 2)

	titleStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#f7768e")). // Red
		MarginBottom(1)

	warningStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#ff9e64")). // Orange
		MarginBottom(1)

	contentStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#c0caf5")). // Light gray
		MarginBottom(1)

	sessionStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#7aa2f7")). // Blue
		Italic(true).
		MarginBottom(1)

	// Choice styles
	choiceStyle := lipgloss.NewStyle().
		Foreground(lipgloss.Color("#565f89")) // Gray

	selectedChoiceStyle := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#7dcfff")). // Cyan
		Background(lipgloss.Color("#3d59a1")). // Blue background
		Padding(0, 1)

	// Build dialog
	var content strings.Builder
	content.WriteString(titleStyle.Render("⚠️  Delete Session?"))
	content.WriteString("\n")
	content.WriteString(warningStyle.Render("This action cannot be undone!"))
	content.WriteString("\n")
	content.WriteString(contentStyle.Render("Are you sure you want to delete:"))
	content.WriteString("\n")
	content.WriteString(sessionStyle.Render("  \"" + sessionTitle + "\""))
	content.WriteString("\n\n")

	// Render choices
	yesStyle := choiceStyle
	noStyle := choiceStyle
	if m.confirmChoice == 1 {
		yesStyle = selectedChoiceStyle
	} else {
		noStyle = selectedChoiceStyle
	}

	// Center the choices
	choices := "  " + noStyle.Render("No") + "     " + yesStyle.Render("Yes") + "  "
	content.WriteString(choices)

	return dialogStyle.Render(content.String())
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	if maxLen <= 3 {
		return s[:maxLen]
	}
	return s[:maxLen-3] + "..."
}

// DeleteSessionMsg is sent to delete a session
type DeleteSessionMsg struct {
	SessionID string
}

// sessionItem implements list.Item for sessions
type sessionItem struct {
	session.SessionInfo
}

func (i sessionItem) Title() string {
	// Use FirstQuery as the title if available, otherwise fall back to Name
	title := i.FirstQuery
	if title == "" {
		title = i.Name
	}
	// If still empty, use agent name
	if title == "" && i.AgentName != "" {
		title = i.AgentName
	}
	// If still empty, use ID
	if title == "" {
		title = i.ID
	}
	// Truncate title to fit within picker window
	// Reserve space for agent name prefix and description
	return truncate(title, 60)
}

func (i sessionItem) Description() string {
	// Show agent name, message count, date, and last message preview
	lastMsgPreview := formatLastMessage(i.LastMessage)
	return fmt.Sprintf("%s • %d messages • %s • %s",
		i.AgentName,
		i.MessageCount,
		formatDate(i.CreatedAt),
		lastMsgPreview)
}

func (i sessionItem) FilterValue() string {
	return i.Name + " " + i.AgentName
}

func formatDate(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	return t.Format("2006-01-02 15:04")
}

func formatLastMessage(msg string) string {
	if msg == "" {
		return "No messages"
	}
	if len(msg) > 50 {
		return msg[:47] + "..."
	}
	return msg
}
