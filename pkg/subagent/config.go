package subagent

// SubagentConfig defines configuration for a subagent
type SubagentConfig struct {
	// Name is the identifier for this subagent configuration
	Name string `json:"name"`

	// Description describes what this subagent does
	Description string `json:"description"`

	// SystemPrompt is the system prompt that defines the subagent's behavior
	SystemPrompt string `json:"system_prompt"`

	// Tools is an allowlist of tools (nil = all tools allowed, empty slice = none allowed)
	Tools []string `json:"tools,omitempty"`

	// DisallowedTools is a denylist of tools that cannot be used
	DisallowedTools []string `json:"disallowed_tools,omitempty"`

	// Model specifies which model to use ("inherit" for parent's model, or specific model name)
	Model string `json:"model"`

	// MaxTurns is the maximum number of conversation turns allowed
	MaxTurns int `json:"max_turns"`

	// TimeoutSeconds is the maximum execution time in seconds
	TimeoutSeconds int `json:"timeout_seconds"`
}

// DefaultSubagentConfig returns default configuration
func DefaultSubagentConfig() *SubagentConfig {
	return &SubagentConfig{
		Model:          "inherit",
		MaxTurns:       50,
		TimeoutSeconds: 900, // 15 minutes
		DisallowedTools: []string{"task"}, // Prevent recursive nesting
	}
}

// Clone creates a copy with optional overrides
func (c *SubagentConfig) Clone(overrides map[string]interface{}) *SubagentConfig {
	// Deep copy slices to prevent mutation
	var toolsCopy []string
	if c.Tools != nil {
		toolsCopy = make([]string, len(c.Tools))
		copy(toolsCopy, c.Tools)
	}

	var disallowedToolsCopy []string
	if c.DisallowedTools != nil {
		disallowedToolsCopy = make([]string, len(c.DisallowedTools))
		copy(disallowedToolsCopy, c.DisallowedTools)
	}

	cloned := &SubagentConfig{
		Name:            c.Name,
		Description:     c.Description,
		SystemPrompt:    c.SystemPrompt,
		Tools:           toolsCopy,
		DisallowedTools: disallowedToolsCopy,
		Model:           c.Model,
		MaxTurns:        c.MaxTurns,
		TimeoutSeconds:  c.TimeoutSeconds,
	}

	// Apply overrides
	if maxTurns, ok := overrides["max_turns"].(int); ok {
		cloned.MaxTurns = maxTurns
	}
	if systemPrompt, ok := overrides["system_prompt"].(string); ok {
		cloned.SystemPrompt = systemPrompt
	}
	if model, ok := overrides["model"].(string); ok {
		cloned.Model = model
	}
	if timeoutSeconds, ok := overrides["timeout_seconds"].(int); ok {
		cloned.TimeoutSeconds = timeoutSeconds
	}

	// Handle slice overrides
	if tools, ok := overrides["tools"].([]string); ok {
		cloned.Tools = tools
	}
	if disallowedTools, ok := overrides["disallowed_tools"].([]string); ok {
		cloned.DisallowedTools = disallowedTools
	}

	return cloned
}
