package tool

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFiltered_AllowlistOnly(t *testing.T) {
	tk := NewToolkit()

	// Register some tools
	for i := 0; i < 5; i++ {
		name := string(rune('a' + i))
		err := tk.RegisterFunction(name, func(ctx context.Context, args map[string]any) (*ToolResponse, error) {
			return TextResponse("ok"), nil
		}, &RegisterOptions{
			GroupName:        "basic",
			FuncDescription:  "Test function",
			FuncName:         name,
		})
		require.NoError(t, err)
	}

	// Filter with allowlist
	filtered := tk.Filtered([]string{"a", "b", "c"}, nil)
	list := filtered.List()

	assert.ElementsMatch(t, []string{"a", "b", "c"}, list)
}

func TestFiltered_DenylistOnly(t *testing.T) {
	tk := NewToolkit()

	// Register some tools
	toolNames := []string{"read", "write", "bash", "ls", "task"}
	for _, name := range toolNames {
		err := tk.RegisterFunction(name, func(ctx context.Context, args map[string]any) (*ToolResponse, error) {
			return TextResponse("ok"), nil
		}, &RegisterOptions{
			GroupName:        "basic",
			FuncDescription:  "Test function",
			FuncName:         name,
		})
		require.NoError(t, err)
	}

	// Filter with denylist
	filtered := tk.Filtered(nil, []string{"task", "bash"})
	list := filtered.List()

	assert.ElementsMatch(t, []string{"read", "write", "ls"}, list)
}

func TestFiltered_BothAllowlistAndDenylist(t *testing.T) {
	tk := NewToolkit()

	// Register some tools
	toolNames := []string{"read", "write", "bash", "ls", "task"}
	for _, name := range toolNames {
		err := tk.RegisterFunction(name, func(ctx context.Context, args map[string]any) (*ToolResponse, error) {
			return TextResponse("ok"), nil
		}, &RegisterOptions{
			GroupName:        "basic",
			FuncDescription:  "Test function",
			FuncName:         name,
		})
		require.NoError(t, err)
	}

	// Filter with both allowlist and denylist
	// Allowlist: read, write, bash
	// Denylist: bash
	// Expected: read, write (bash is in denylist)
	filtered := tk.Filtered([]string{"read", "write", "bash"}, []string{"bash"})
	list := filtered.List()

	assert.ElementsMatch(t, []string{"read", "write"}, list)
}

func TestFiltered_EmptyFilters(t *testing.T) {
	tk := NewToolkit()

	// Register some tools
	toolNames := []string{"read", "write", "bash"}
	for _, name := range toolNames {
		err := tk.RegisterFunction(name, func(ctx context.Context, args map[string]any) (*ToolResponse, error) {
			return TextResponse("ok"), nil
		}, &RegisterOptions{
			GroupName:        "basic",
			FuncDescription:  "Test function",
			FuncName:         name,
		})
		require.NoError(t, err)
	}

	// No filters - should return all tools
	filtered := tk.Filtered(nil, nil)
	list := filtered.List()

	assert.ElementsMatch(t, toolNames, list)
}

func TestFiltered_NonExistentToolInAllowlist(t *testing.T) {
	tk := NewToolkit()

	// Register some tools
	err := tk.RegisterFunction("read", func(ctx context.Context, args map[string]any) (*ToolResponse, error) {
		return TextResponse("ok"), nil
	}, &RegisterOptions{
		GroupName:        "basic",
		FuncDescription:  "Test function",
		FuncName:         "read",
	})
	require.NoError(t, err)

	// Filter with allowlist containing non-existent tools
	filtered := tk.Filtered([]string{"read", "nonexistent", "another"}, nil)
	list := filtered.List()

	assert.ElementsMatch(t, []string{"read"}, list)
}

func TestFiltered_WithInactiveGroups(t *testing.T) {
	tk := NewToolkit()

	// Create tool groups
	err := tk.CreateToolGroup("file_ops", "File operations", false, "")
	require.NoError(t, err)

	err = tk.CreateToolGroup("system", "System operations", false, "")
	require.NoError(t, err)

	// Register tools to different groups
	tools := map[string]string{
		"read":   "file_ops",
		"write":  "file_ops",
		"bash":   "system",
		"ls":     "basic",
		"pwd":    "basic",
	}

	for name, group := range tools {
		err := tk.RegisterFunction(name, func(ctx context.Context, args map[string]any) (*ToolResponse, error) {
			return TextResponse("ok"), nil
		}, &RegisterOptions{
			GroupName:        group,
			FuncDescription:  "Test function",
			FuncName:         name,
		})
		require.NoError(t, err)
	}

	// Filter without activating groups
	filtered := tk.Filtered(nil, nil)
	schemas := filtered.GetSchemas()

	// Only basic group tools should be included
	assert.Len(t, schemas, 2)
	schemaNames := make([]string, len(schemas))
	for i, schema := range schemas {
		schemaNames[i] = schema.Function.Name
	}
	assert.ElementsMatch(t, []string{"ls", "pwd"}, schemaNames)

	// Now activate file_ops group
	tk.UpdateToolGroups([]string{"file_ops"}, true)
	schemas = filtered.GetSchemas()

	// Should have basic + file_ops tools
	assert.Len(t, schemas, 4)
	schemaNames = make([]string, len(schemas))
	for i, schema := range schemas {
		schemaNames[i] = schema.Function.Name
	}
	assert.Contains(t, schemaNames, "ls")
	assert.Contains(t, schemaNames, "pwd")
	assert.Contains(t, schemaNames, "read")
	assert.Contains(t, schemaNames, "write")
}

func TestFiltered_DenylistPriority(t *testing.T) {
	tk := NewToolkit()

	// Register tools
	toolNames := []string{"a", "b", "c"}
	for _, name := range toolNames {
		err := tk.RegisterFunction(name, func(ctx context.Context, args map[string]any) (*ToolResponse, error) {
			return TextResponse("ok"), nil
		}, &RegisterOptions{
			GroupName:        "basic",
			FuncDescription:  "Test function",
			FuncName:         name,
		})
		require.NoError(t, err)
	}

	// Denylist should take priority over allowlist
	filtered := tk.Filtered([]string{"a", "b", "c"}, []string{"b"})
	list := filtered.List()

	assert.NotContains(t, list, "b")
	assert.Contains(t, list, "a")
	assert.Contains(t, list, "c")
}

func TestFiltered_GetSchemas(t *testing.T) {
	tk := NewToolkit()

	// Register tools
	toolNames := []string{"read", "write", "bash"}
	for _, name := range toolNames {
		err := tk.RegisterFunction(name, func(ctx context.Context, args map[string]any) (*ToolResponse, error) {
			return TextResponse("ok"), nil
		}, &RegisterOptions{
			GroupName:        "basic",
			FuncDescription:  "Test function " + name,
			FuncName:         name,
		})
		require.NoError(t, err)
	}

	// Get schemas with filter
	filtered := tk.Filtered([]string{"read", "write"}, nil)
	schemas := filtered.GetSchemas()

	assert.Len(t, schemas, 2)
	schemaNames := make([]string, len(schemas))
	for i, schema := range schemas {
		schemaNames[i] = schema.Function.Name
		assert.Equal(t, "Test function "+schema.Function.Name, schema.Function.Description)
	}
	assert.ElementsMatch(t, []string{"read", "write"}, schemaNames)
}

func TestFiltered_IndependentViews(t *testing.T) {
	tk := NewToolkit()

	// Register tools
	toolNames := []string{"a", "b", "c", "d"}
	for _, name := range toolNames {
		err := tk.RegisterFunction(name, func(ctx context.Context, args map[string]any) (*ToolResponse, error) {
			return TextResponse("ok"), nil
		}, &RegisterOptions{
			GroupName:        "basic",
			FuncDescription:  "Test function",
			FuncName:         name,
		})
		require.NoError(t, err)
	}

	// Create multiple independent filtered views
	view1 := tk.Filtered([]string{"a", "b"}, nil)
	view2 := tk.Filtered([]string{"c", "d"}, nil)
	view3 := tk.Filtered(nil, []string{"a", "c"})

	list1 := view1.List()
	list2 := view2.List()
	list3 := view3.List()

	assert.ElementsMatch(t, []string{"a", "b"}, list1)
	assert.ElementsMatch(t, []string{"c", "d"}, list2)
	assert.ElementsMatch(t, []string{"b", "d"}, list3)
}
