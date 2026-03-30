package subagent

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRegistryRegisterAndGet(t *testing.T) {
	r := NewRegistry()

	config := &SubagentConfig{
		Name:            "test-agent",
		Description:     "Test agent",
		SystemPrompt:    "You are a test agent",
		MaxTurns:        50,
		TimeoutSeconds:  900,
	}

	err := r.Register(config)
	assert.NoError(t, err)

	retrieved, ok := r.Get("test-agent")
	assert.True(t, ok)
	assert.Equal(t, "Test agent", retrieved.Description)
}

func TestRegistryGetNonExistent(t *testing.T) {
	r := NewRegistry()

	_, ok := r.Get("non-existent")
	assert.False(t, ok)
}

func TestRegistryRegisterEmptyName(t *testing.T) {
	r := NewRegistry()

	config := &SubagentConfig{
		Name: "",
	}

	err := r.Register(config)
	assert.Error(t, err)
}

func TestRegistryRegisterNilConfig(t *testing.T) {
	r := NewRegistry()

	err := r.Register(nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot be nil")
}

func TestRegistryRegisterDuplicate(t *testing.T) {
	r := NewRegistry()

	config := &SubagentConfig{
		Name:            "duplicate-agent",
		Description:     "Test agent",
		SystemPrompt:    "You are a test agent",
		MaxTurns:        50,
		TimeoutSeconds:  900,
	}

	// First registration should succeed
	err := r.Register(config)
	assert.NoError(t, err)

	// Second registration with the same name should fail
	err = r.Register(config)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "already registered")
}

func TestRegistryRegisterInvalidConfig(t *testing.T) {
	r := NewRegistry()

	// Test with invalid MaxTurns
	config1 := &SubagentConfig{
		Name:           "invalid-turns",
		MaxTurns:       0,
		TimeoutSeconds: 900,
	}

	err := r.Register(config1)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "max_turns")

	// Test with invalid TimeoutSeconds
	config2 := &SubagentConfig{
		Name:           "invalid-timeout",
		MaxTurns:       50,
		TimeoutSeconds: 0,
	}

	err = r.Register(config2)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "timeout_seconds")
}

func TestRegistryHas(t *testing.T) {
	r := NewRegistry()

	// Initially, the agent should not exist
	assert.False(t, r.Has("test-agent"))

	// Register the agent
	r.Register(&SubagentConfig{
		Name:            "test-agent",
		MaxTurns:        50,
		TimeoutSeconds:  900,
	})

	// Now it should exist
	assert.True(t, r.Has("test-agent"))

	// Non-existent agent should still return false
	assert.False(t, r.Has("non-existent"))

	// After unregistering, should return false
	r.Unregister("test-agent")
	assert.False(t, r.Has("test-agent"))
}

func TestRegistryList(t *testing.T) {
	r := NewRegistry()

	r.Register(&SubagentConfig{Name: "agent-1", MaxTurns: 50, TimeoutSeconds: 900})
	r.Register(&SubagentConfig{Name: "agent-2", MaxTurns: 50, TimeoutSeconds: 900})

	names := r.List()
	assert.Len(t, names, 2)
	assert.Contains(t, names, "agent-1")
	assert.Contains(t, names, "agent-2")
}

func TestRegistryUnregister(t *testing.T) {
	r := NewRegistry()

	r.Register(&SubagentConfig{Name: "to-remove", MaxTurns: 50, TimeoutSeconds: 900})
	_, ok := r.Get("to-remove")
	assert.True(t, ok)

	r.Unregister("to-remove")
	_, ok = r.Get("to-remove")
	assert.False(t, ok)
}

func TestGetRegistryReturnsBuiltins(t *testing.T) {
	r := GetRegistry()

	_, ok := r.Get("general-purpose")
	assert.True(t, ok)

	_, ok = r.Get("bash")
	assert.True(t, ok)
}

func TestRegistryGetReturnsCopy(t *testing.T) {
	r := NewRegistry()

	config := &SubagentConfig{
		Name:            "original",
		Description:     "Original description",
		SystemPrompt:    "Original prompt",
		Tools:           []string{"tool1", "tool2"},
		DisallowedTools: []string{"tool3"},
		Model:           "inherit",
		MaxTurns:        50,
		TimeoutSeconds:  900,
	}

	err := r.Register(config)
	assert.NoError(t, err)

	retrieved, ok := r.Get("original")
	assert.True(t, ok)

	// Modify the retrieved copy
	retrieved.Description = "Modified description"
	retrieved.Tools[0] = "modified_tool"

	// Get again and verify original is unchanged
	secondGet, ok := r.Get("original")
	assert.True(t, ok)
	assert.Equal(t, "Original description", secondGet.Description)
	assert.Equal(t, "tool1", secondGet.Tools[0])
}
