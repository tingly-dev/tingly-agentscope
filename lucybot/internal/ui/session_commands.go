package ui

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/tingly-dev/lucybot/internal/session"
)

// handleResumeCommand shows session picker
func (a *App) handleResumeCommand(args string) tea.Cmd {
	a.input.Reset()
	// Always show interactive picker
	return a.showSessionPickerCmd()
}

// showSessionPickerCmd creates a command to show the session picker
func (a *App) showSessionPickerCmd() tea.Cmd {
	return func() tea.Msg {
		sessions, err := a.listSessions()
		if err != nil {
			return SystemMsg{Content: fmt.Sprintf("Error: %v", err)}
		}
		return ShowSessionPickerMsg{Sessions: sessions}
	}
}

// listSessions retrieves all sessions for the current project
func (a *App) listSessions() ([]*session.SessionInfo, error) {
	if a.config == nil {
		return nil, fmt.Errorf("config is nil")
	}

	if !a.config.Session.Enabled {
		return nil, fmt.Errorf("session not enabled")
	}

	// Get sessions from session manager
	if a.agent == nil {
		return nil, fmt.Errorf("agent is nil")
	}

	mgr := a.agent.GetSessionManager()
	if mgr == nil {
		return nil, fmt.Errorf("session manager is nil")
	}

	// Debug: log the project directory being used
	fmt.Fprintf(os.Stderr, "[DEBUG] Listing sessions, project dir: %s\n", mgr.GetProjectDir())

	sessions, err := mgr.List()
	if err != nil {
		return nil, fmt.Errorf("failed to list sessions: %w", err)
	}

	fmt.Fprintf(os.Stderr, "[DEBUG] Found %d sessions\n", len(sessions))
	if len(sessions) > 0 {
		// Show the 5 most recent sessions
		fmt.Fprintf(os.Stderr, "[DEBUG] Most recent sessions:\n")
		for i := 0; i < len(sessions) && i < 5; i++ {
			s := sessions[i]
			title := s.FirstQuery
			if title == "" {
				title = s.Name
			}
			if title == "" {
				title = s.ID
			}
			if len(title) > 60 {
				title = title[:57] + "..."
			}
			fmt.Fprintf(os.Stderr, "[DEBUG]   %s: %s (%d messages)\n", s.ID, title, s.MessageCount)
		}
	}
	return sessions, nil
}

// SystemMsg is a message to display in the system output
type SystemMsg struct {
	Content string
}

// ShowSessionPickerMsg shows the session picker
type ShowSessionPickerMsg struct {
	Sessions []*session.SessionInfo
}

// ResumeSessionMsg requests to resume a session
type ResumeSessionMsg struct {
	SessionID string
}

// FormatSessionItem formats a session info for display
func FormatSessionItem(s *session.SessionInfo) string {
	name := s.Name
	if name == "" {
		name = s.ID
	}
	return fmt.Sprintf("%s - %s (%d messages)\n", name, s.CreatedAt.Format("2006-01-02 15:04"), s.MessageCount)
}
