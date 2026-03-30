package subagent

import (
	"fmt"
	"sync"
)

// Registry manages subagent configurations
type Registry struct {
	configs map[string]*SubagentConfig
	mu      sync.RWMutex
}

// Global registry instance
var (
	globalRegistry = NewRegistry()
	registryOnce   sync.Once
)

// NewRegistry creates a new registry
func NewRegistry() *Registry {
	return &Registry{
		configs: make(map[string]*SubagentConfig),
	}
}

// GetRegistry returns the global registry instance
func GetRegistry() *Registry {
	registryOnce.Do(func() {
		registerBuiltins(globalRegistry)
	})
	return globalRegistry
}

// Register adds a subagent configuration
func (r *Registry) Register(config *SubagentConfig) error {
	if config == nil {
		return fmt.Errorf("config cannot be nil")
	}

	if config.Name == "" {
		return fmt.Errorf("subagent name cannot be empty")
	}

	// Validate the config
	if err := config.Validate(); err != nil {
		return fmt.Errorf("invalid config for %q: %w", config.Name, err)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Check for duplicates
	if _, exists := r.configs[config.Name]; exists {
		return fmt.Errorf("subagent %q already registered", config.Name)
	}

	r.configs[config.Name] = config
	return nil
}

// Get retrieves a subagent configuration
func (r *Registry) Get(name string) (*SubagentConfig, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	config, ok := r.configs[name]
	if !ok {
		return nil, false
	}

	// Return a copy to prevent mutation
	return config.Clone(nil), true
}

// Has checks if a subagent configuration exists
func (r *Registry) Has(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	_, ok := r.configs[name]
	return ok
}

// List returns all registered subagent names
func (r *Registry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	names := make([]string, 0, len(r.configs))
	for name := range r.configs {
		names = append(names, name)
	}
	return names
}

// Unregister removes a subagent configuration
func (r *Registry) Unregister(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.configs, name)
}

// registerBuiltins registers built-in subagents
func registerBuiltins(r *Registry) {
	// General-purpose subagent
	r.Register(&SubagentConfig{
		Name:        "general-purpose",
		Description: "For ANY non-trivial task - web research, code exploration, file operations, analysis, etc.",
		SystemPrompt: `You are a general-purpose subagent capable of handling complex, multi-step tasks.
You have access to most tools and should work autonomously to complete the assigned task.
Work efficiently and provide clear, concise results.`,
		Tools:           nil, // All tools except disallowed
		DisallowedTools: []string{"task"},
		Model:           "inherit",
		MaxTurns:        50,
		TimeoutSeconds:  900,
	})

	// Bash subagent
	r.Register(&SubagentConfig{
		Name:        "bash",
		Description: "Command execution specialist for running bash commands",
		SystemPrompt: `You are a bash command execution specialist.
Your primary responsibility is executing shell commands safely and efficiently.
Always explain what commands you're running and why.`,
		Tools:           []string{"bash", "ls", "read_file", "write_file", "str_replace"},
		DisallowedTools: []string{"task"},
		Model:           "inherit",
		MaxTurns:        50,
		TimeoutSeconds:  900,
	})
}
