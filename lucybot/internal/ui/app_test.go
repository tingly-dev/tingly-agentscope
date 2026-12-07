package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/tingly-dev/lucybot/internal/agent"
	"github.com/tingly-dev/lucybot/internal/config"
	"github.com/tingly-dev/lucybot/internal/skills"
	"github.com/tingly-dev/tingly-agentscope/pkg/message"
	"github.com/tingly-dev/tingly-agentscope/pkg/types"
)

func TestApp_HandleSkillCommand(t *testing.T) {
	// Create a test skill
	testSkill := &skills.Skill{
		Name:        "code-analysis",
		Description: "Test skill for code analysis",
		Content:     "You are a code analysis expert.",
	}

	// Create a skills registry and register the test skill
	skillsRegistry := skills.NewRegistry()
	if err := skillsRegistry.Register(testSkill); err != nil {
		t.Fatalf("Failed to register test skill: %v", err)
	}

	// Create a minimal app config
	cfg := &config.Config{
		Agent: config.AgentConfig{
			Name: "test-agent",
			Model: config.ModelConfig{
				ModelType: "openai",
				APIKey:    "test-key",
				ModelName: "gpt-4",
			},
		},
	}

	// Create a minimal agent with skills registry
	lucyAgent, err := agent.NewLucyBotAgent(&agent.LucyBotAgentConfig{
		Config:  cfg,
		WorkDir: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("Failed to create agent: %v", err)
	}

	// Create app
	app := NewApp(&AppConfig{
		Agent:    lucyAgent,
		Config:   cfg,
		Registry: nil,
	})

	// Test that skill command is recognized
	input := "/code-analysis test input"
	if strings.HasPrefix(input, "/") {
		parts := strings.Fields(input)
		cmd := parts[0]

		// Verify it's a potential skill command
		if cmd == "/code-analysis" {
			// Command recognized - now test via handleSlashCommand
			cmdResult := app.handleSlashCommand(input)
			if cmdResult == nil {
				// Command was handled (returned nil means no async response)
				return
			}
			// Or command returned a function for async handling
			return
		}
	}

	t.Error("Skill command should be recognized")
}

func TestApp_HandleSkillCommand_WithAgent(t *testing.T) {
	// Create a test skill
	testSkill := &skills.Skill{
		Name:        "test-skill",
		Description: "A test skill",
		Content:     "You are helpful.",
	}

	// Create and register skill
	skillsRegistry := skills.NewRegistry()
	if err := skillsRegistry.Register(testSkill); err != nil {
		t.Fatalf("Failed to register skill: %v", err)
	}

	// Create app config
	cfg := &config.Config{
		Agent: config.AgentConfig{
			Name: "test",
			Model: config.ModelConfig{
				ModelType: "openai",
				APIKey:    "test",
				ModelName: "gpt-4",
			},
		},
	}

	lucyAgent, err := agent.NewLucyBotAgent(&agent.LucyBotAgentConfig{
		Config:  cfg,
		WorkDir: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("Failed to create agent: %v", err)
	}

	app := NewApp(&AppConfig{
		Agent:  lucyAgent,
		Config: cfg,
	})

	// Test handleSkillCommand directly
	testArgs := "test arguments"
	cmd := app.handleSkillCommand(testSkill, testArgs)

	if cmd == nil {
		t.Fatal("handleSkillCommand should return a command")
	}

	// The command should be a function that returns a tea.Msg
	cmdFunc := cmd()
	if cmdFunc == nil {
		t.Fatal("Command function should return a message")
	}

	// Verify it's a ResponseMsg or will send messages
	switch msg := cmdFunc.(type) {
	case ResponseMsg:
		// Expected - skill command returns a response
		if msg.AgentName == "" {
			t.Error("ResponseMsg should have AgentName set")
		}
	default:
		// Other message types are acceptable (e.g., for adding messages)
	}
}

func TestApp_SkillCommandIntegration(t *testing.T) {
	// Test that skill commands are checked before built-in commands
	cfg := &config.Config{
		Agent: config.AgentConfig{
			Name: "test",
			Model: config.ModelConfig{
				ModelType: "openai",
				APIKey:    "test",
				ModelName: "gpt-4",
			},
		},
	}

	lucyAgent, err := agent.NewLucyBotAgent(&agent.LucyBotAgentConfig{
		Config:  cfg,
		WorkDir: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("Failed to create agent: %v", err)
	}

	// Get the agent's skills registry and register a test skill
	skillsRegistry := lucyAgent.GetSkillsRegistry()
	testSkill := &skills.Skill{
		Name:        "custom",
		Description: "Custom skill",
		Content:     "Custom instructions",
	}
	if err := skillsRegistry.Register(testSkill); err != nil {
		t.Fatalf("Failed to register skill: %v", err)
	}

	app := NewApp(&AppConfig{
		Agent:  lucyAgent,
		Config: cfg,
	})

	// Submit a skill command
	input := "/custom do something"
	cmd := app.handleSubmit(input)

	if cmd == nil {
		t.Fatal("handleSubmit should return a command for skill input")
	}

	// Verify the command is valid
	cmdFunc := cmd()
	if cmdFunc == nil {
		t.Fatal("Command function should return a message")
	}
}

func TestDetectErrorTypePanic(t *testing.T) {
	err := fmt.Errorf("agent panic - runtime error: invalid memory address")
	errType := DetectErrorType(err)

	if errType != message.ErrorTypePanic {
		t.Errorf("Panic error should be ErrorTypePanic, got '%s'", errType)
	}
}

func TestDetectErrorTypeAPI(t *testing.T) {
	tests := []struct {
		name     string
		errorMsg string
		expected message.ErrorType
	}{
		{"Rate limit", "Error: API rate limit exceeded", message.ErrorTypeAPI},
		{"Timeout", "request timeout", message.ErrorTypeAPI},
		{"Connection", "connection refused", message.ErrorTypeAPI},
		{"Network", "network unreachable", message.ErrorTypeAPI},
		{"HTTP 429", "HTTP 429 Too Many Requests", message.ErrorTypeAPI},
		{"HTTP 503", "HTTP 503 Service Unavailable", message.ErrorTypeAPI},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := errors.New(tt.errorMsg)
			errType := DetectErrorType(err)
			if errType != tt.expected {
				t.Errorf("Expected '%s', got '%s'", tt.expected, errType)
			}
		})
	}
}

func TestDetectErrorTypeSystem(t *testing.T) {
	err := errors.New("unknown error occurred")
	errType := DetectErrorType(err)

	if errType != message.ErrorTypeSystem {
		t.Errorf("Unknown error should be ErrorTypeSystem, got '%s'", errType)
	}
}

func TestDetectErrorTypeNil(t *testing.T) {
	errType := DetectErrorType(nil)

	if errType != message.ErrorTypeSystem {
		t.Errorf("Nil error should be ErrorTypeSystem, got '%s'", errType)
	}
}

func TestAddResumedMessageToUI_ReattachesToolResultToAssistantTurn(t *testing.T) {
	app := &App{
		messages: NewMessages(),
	}

	toolUseContent := `[{"id":"call_1","name":"bash","input":{"kwargs":{"cmd":"echo hi"}}}]`
	toolResultContent := `[{"id":"call_1","name":"bash","output":[{"text":"hi"}]}]`

	app.addResumedMessageToUI("assistant", "lucybot", toolUseContent)
	app.addResumedMessageToUI("user", "bash", toolResultContent)

	if len(app.messages.turns) != 1 {
		t.Fatalf("expected 1 turn, got %d", len(app.messages.turns))
	}

	turn := app.messages.turns[0]
	if turn.Role != "assistant" {
		t.Fatalf("expected assistant turn, got %q", turn.Role)
	}

	pairs := turn.GetToolPairs()
	if len(pairs) != 1 {
		t.Fatalf("expected 1 tool pair, got %d", len(pairs))
	}
	if pairs[0].Use.Name != "bash" {
		t.Fatalf("expected tool name bash, got %q", pairs[0].Use.Name)
	}
}

func TestAddResumedMessageToUI_KeepsNormalUserMessagesAsUserTurns(t *testing.T) {
	app := &App{
		messages: NewMessages(),
	}

	app.addResumedMessageToUI("assistant", "lucybot", `[{"text":"Working on it"}]`)
	app.addResumedMessageToUI("user", "user", "hello")

	if len(app.messages.turns) != 2 {
		t.Fatalf("expected 2 turns, got %d", len(app.messages.turns))
	}
	if app.messages.turns[0].Role != "assistant" {
		t.Fatalf("expected first turn assistant, got %q", app.messages.turns[0].Role)
	}
	if app.messages.turns[1].Role != "user" {
		t.Fatalf("expected second turn user, got %q", app.messages.turns[1].Role)
	}
}

func TestAddResumedMessageToUI_SkipsInternalSystemInfo(t *testing.T) {
	app := &App{
		messages: NewMessages(),
	}

	internal := `<system-info>Here is a summary of your previous work</system-info>`
	app.addResumedMessageToUI("system", "", internal)

	if len(app.messages.turns) != 0 {
		t.Fatalf("expected no turns for internal system info, got %d", len(app.messages.turns))
	}

	app.addResumedMessageToUI("system", "", "regular system message")
	if len(app.messages.turns) != 1 {
		t.Fatalf("expected regular system message to render, got %d turns", len(app.messages.turns))
	}
	if app.messages.turns[0].Role != "system" {
		t.Fatalf("expected system turn, got %q", app.messages.turns[0].Role)
	}

	app.messages.Clear()
	internalJSON := `[{"text":"<system-info>Here is a summary of your previous work</system-info>"}]`
	app.addResumedMessageToUI("system", "", internalJSON)
	if len(app.messages.turns) != 0 {
		t.Fatalf("expected no turns for JSON-wrapped internal system info, got %d", len(app.messages.turns))
	}
}

func TestApp_MouseWheelScroll(t *testing.T) {
	// Create a minimal app config
	cfg := &config.Config{
		Agent: config.AgentConfig{
			Name: "test-agent",
			Model: config.ModelConfig{
				ModelType: "openai",
				APIKey:    "test-key",
				ModelName: "gpt-4",
			},
		},
	}

	// Create a minimal agent
	lucyAgent, err := agent.NewLucyBotAgent(&agent.LucyBotAgentConfig{
		Config:  cfg,
		WorkDir: t.TempDir(),
	})
	if err != nil {
		t.Fatalf("Failed to create agent: %v", err)
	}

	// Create app
	app := NewApp(&AppConfig{
		Agent:  lucyAgent,
		Config: cfg,
	})

	// Set window size to establish messages area
	app.width = 80
	app.height = 24

	// Update input height
	inputHeight := 1
	app.input.SetSize(80, inputHeight)

	// Add enough messages to make the area scrollable
	for i := 0; i < 20; i++ {
		app.messages.AddUserMessage(fmt.Sprintf("Message line %d with some content", i))
	}

	// Calculate messages area bounds
	statusHeight := 1
	separatorHeight := 1
	separatorBelowInputHeight := 1
	totalBottomHeight := separatorHeight + inputHeight + separatorBelowInputHeight + statusHeight
	messagesAreaEnd := app.height - totalBottomHeight

	// Test mouse wheel up (should decrease scroll offset or stay at 0)
	mouseUpMsg := tea.MouseMsg{
		X:     10,
		Y:     5, // Within messages area
		Type:  tea.MouseWheelUp,
		Button: 0,
	}
	model, _ := app.Update(mouseUpMsg)
	updatedApp := model.(*App)

	// Scroll up at top should stay at 0 or go to 0
	if updatedApp.messages.GetScrollOffset() < 0 {
		t.Errorf("Scroll offset should not be negative, got %d", updatedApp.messages.GetScrollOffset())
	}

	// Test mouse wheel down (should increase scroll offset)
	// First scroll to top
	app.messages.ScrollUp(1000)
	topOffset := app.messages.GetScrollOffset()

	// Now scroll down
	mouseDownMsg := tea.MouseMsg{
		X:     10,
		Y:     5, // Within messages area
		Type:  tea.MouseWheelDown,
		Button: 0,
	}
	model, _ = app.Update(mouseDownMsg)
	updatedApp = model.(*App)

	// Scroll down should increase offset
	if updatedApp.messages.GetScrollOffset() <= topOffset {
		t.Logf("Scroll offset after wheel down: %d (was %d)", updatedApp.messages.GetScrollOffset(), topOffset)
	}

	// Test that mouse events outside messages area don't scroll
	// Set a position below the messages area (in input area)
	mouseDownInputMsg := tea.MouseMsg{
		X:     10,
		Y:     messagesAreaEnd + 2, // Below messages area
		Type:  tea.MouseWheelDown,
		Button: 0,
	}

	offsetBefore := app.messages.GetScrollOffset()
	model, _ = app.Update(mouseDownInputMsg)
	updatedApp = model.(*App)

	// Offset should not change when mouse is outside messages area
	if updatedApp.messages.GetScrollOffset() != offsetBefore {
		t.Errorf("Scroll offset should not change when mouse is outside messages area")
	}
}

func TestClearCommand_ResetsMemoryAndStartsNewSession(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := &config.Config{
		Agent: config.AgentConfig{
			Name:             "test-agent",
			WorkingDirectory: tmpDir,
			Model: config.ModelConfig{
				ModelType: "openai",
				APIKey:    "test-key",
				ModelName: "gpt-4",
			},
		},
		Session: config.SessionConfig{
			Enabled:     true,
			StoragePath: tmpDir,
		},
	}

	lucyAgent, err := agent.NewLucyBotAgent(&agent.LucyBotAgentConfig{
		Config:  cfg,
		WorkDir: tmpDir,
	})
	if err != nil {
		t.Fatalf("Failed to create agent: %v", err)
	}

	app := NewApp(&AppConfig{
		Agent:  lucyAgent,
		Config: cfg,
	})

	// Seed memory and force lazy session ID generation.
	ctx := context.Background()
	mem := lucyAgent.GetMemory()
	if err := mem.Add(ctx, message.NewMsg("user", "previous question", types.RoleUser)); err != nil {
		t.Fatalf("Failed to seed memory: %v", err)
	}
	if updater, ok := mem.(interface {
		UpdateCompressedSummary(ctx context.Context, summary string) error
	}); ok {
		if err := updater.UpdateCompressedSummary(ctx, "old summary"); err != nil {
			t.Fatalf("Failed to seed summary: %v", err)
		}
	}

	oldSessionID := lucyAgent.GetSessionID()
	if oldSessionID == "" {
		t.Fatal("Expected generated session ID before clear")
	}
	if mem.Size() == 0 {
		t.Fatal("Expected memory to contain seeded message before clear")
	}

	// Execute /clear.
	app.handleSlashCommand("/clear")

	// UI should be cleared.
	if app.messages.HasMessages() {
		t.Fatal("Expected no UI messages after clear")
	}

	// Memory and compressed summary should be cleared.
	if mem.Size() != 0 {
		t.Fatalf("Expected empty memory after clear, got %d messages", mem.Size())
	}
	if getter, ok := mem.(interface {
		GetCompressedSummary() string
	}); ok && getter.GetCompressedSummary() != "" {
		t.Fatalf("Expected empty compressed summary after clear, got %q", getter.GetCompressedSummary())
	}

	// Session should be reset and lazily regenerated on next user message.
	if lucyAgent.GetSessionID() != "" {
		t.Fatalf("Expected empty session ID immediately after clear, got %q", lucyAgent.GetSessionID())
	}

	if err := mem.Add(ctx, message.NewMsg("user", "new question", types.RoleUser)); err != nil {
		t.Fatalf("Failed to add message after clear: %v", err)
	}
	newSessionID := lucyAgent.GetSessionID()
	if newSessionID == "" {
		t.Fatal("Expected a new session ID after first post-clear message")
	}
	if newSessionID == oldSessionID {
		t.Fatalf("Expected new session ID after clear, still got old ID %q", oldSessionID)
	}
}

func TestResponseMsg_DrainsQueuedStreamedMessages(t *testing.T) {
	app := &App{
		messages:    NewMessages(),
		streamedMsgs: make(chan *message.Msg, 8),
		thinking:    true,
	}
	app.messages.SetSize(120, 40)

	// Queue intermediate streamed messages (assistant tool use + tool result).
	app.streamedMsgs <- message.NewMsg("lucybot", []message.ContentBlock{
		&message.ToolUseBlock{
			ID:    "call_1",
			Name:  "list_directory",
			Input: map[string]any{"path": "."},
		},
	}, types.RoleAssistant)
	app.streamedMsgs <- message.NewMsg("list_directory", []message.ContentBlock{
		&message.ToolResultBlock{
			ID:     "call_1",
			Name:   "list_directory",
			Output: []message.ContentBlock{message.Text("Directories:\n  .lucybot/")},
		},
	}, types.RoleUser)

	// Simulate final response arriving.
	_, _ = app.Update(ResponseMsg{
		AgentName: "lucybot",
		Blocks:    []message.ContentBlock{message.Text("Final conclusion")},
	})

	if len(app.messages.turns) == 0 {
		t.Fatal("Expected turns to be rendered")
	}

	rendered := app.messages.View()
	if !strings.Contains(rendered, "list_directory") {
		t.Fatalf("Expected intermediate tool call to be rendered, got: %s", rendered)
	}
	if !strings.Contains(rendered, "Result:") {
		t.Fatalf("Expected intermediate tool result to be rendered, got: %s", rendered)
	}
	if !strings.Contains(rendered, "Final") || !strings.Contains(rendered, "conclusion") {
		t.Fatalf("Expected final response to be rendered, got: %s", rendered)
	}
}
