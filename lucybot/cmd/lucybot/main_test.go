package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tingly-dev/lucybot/internal/config"
)

func TestInitConfigWithSkills(t *testing.T) {
	// Create a temporary directory
	tmpDir, err := os.MkdirTemp("", "lucybot-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	// Create a bundled skills directory for testing
	bundledSkills := filepath.Join(tmpDir, "bundled", "skills")
	if err := os.MkdirAll(filepath.Join(bundledSkills, "test-skill"), 0755); err != nil {
		t.Fatal(err)
	}
	skillContent := []byte("---\nname: test-skill\ndescription: Test\n---\n# Test")
	if err := os.WriteFile(filepath.Join(bundledSkills, "test-skill", "SKILL.md"), skillContent, 0644); err != nil {
		t.Fatal(err)
	}

	// Save current getBundledSkillsPathFunc and restore after test
	originalFunc := getBundledSkillsPathFunc
	defer func() { getBundledSkillsPathFunc = originalFunc }()

	// Mock getBundledSkillsPathFunc to return our test directory
	getBundledSkillsPathFunc = func() string {
		abs, _ := filepath.Abs(bundledSkills)
		return abs
	}

	// We can't easily test the full interactive init-config,
	// but we can test the installSkills function directly
	targetDir := filepath.Join(tmpDir, "skills")

	if err := installSkills(targetDir); err != nil {
		t.Fatalf("installSkills failed: %v", err)
	}

	// Check that skills were copied
	skillPath := filepath.Join(targetDir, "test-skill", "SKILL.md")
	if _, err := os.Stat(skillPath); os.IsNotExist(err) {
		t.Errorf("Skill was not copied to target directory")
	}

	// Verify content
	content, err := os.ReadFile(skillPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(content, []byte("name: test-skill")) {
		t.Errorf("Skill content is incorrect")
	}

	// Test idempotency - running again should skip existing
	if err := installSkills(targetDir); err != nil {
		t.Fatalf("installSkills failed on second run: %v", err)
	}
}

func TestWriteDefaultAgentFile(t *testing.T) {
	tmpDir := t.TempDir()
	agentPath := filepath.Join(tmpDir, "agents", "default.toml")

	if err := writeDefaultAgentFile(agentPath, "openai", "gpt-4o"); err != nil {
		t.Fatalf("writeDefaultAgentFile failed: %v", err)
	}

	data, err := os.ReadFile(agentPath)
	if err != nil {
		t.Fatalf("failed to read agent file: %v", err)
	}
	content := string(data)

	if !strings.Contains(content, `name = "default"`) {
		t.Fatalf("expected default agent name in file, got: %s", content)
	}
	if !strings.Contains(content, `model_type = "openai"`) {
		t.Fatalf("expected model_type in file, got: %s", content)
	}
	if !strings.Contains(content, `model_name = "gpt-4o"`) {
		t.Fatalf("expected model_name in file, got: %s", content)
	}
	if !strings.Contains(content, config.DefaultAgentSystemPrompt) {
		t.Fatalf("expected default system prompt in file")
	}
}

func TestApplyDefaultAgentDefinition(t *testing.T) {
	tmpHome := t.TempDir()
	oldHome := os.Getenv("HOME")
	defer os.Setenv("HOME", oldHome)
	if err := os.Setenv("HOME", tmpHome); err != nil {
		t.Fatalf("failed to set HOME: %v", err)
	}

	defaultAgentPath := filepath.Join(tmpHome, ".lucybot", "agents", "default.toml")
	if err := writeDefaultAgentFile(defaultAgentPath, "anthropic", "claude-3-5-sonnet"); err != nil {
		t.Fatalf("failed to write default agent file: %v", err)
	}

	cfg := config.GetDefaultConfig()
	cfg.Agent.Name = "lucybot"
	cfg.Agent.Model.ModelType = "openai"
	cfg.Agent.Model.ModelName = "gpt-4o"
	cfg.Agent.SystemPrompt = ""

	if err := applyDefaultAgentDefinition(cfg); err != nil {
		t.Fatalf("applyDefaultAgentDefinition failed: %v", err)
	}

	if cfg.Agent.Name != "default" {
		t.Fatalf("expected agent name 'default', got %q", cfg.Agent.Name)
	}
	if cfg.Agent.Model.ModelType != "anthropic" {
		t.Fatalf("expected model type 'anthropic', got %q", cfg.Agent.Model.ModelType)
	}
	if cfg.Agent.Model.ModelName != "claude-3-5-sonnet" {
		t.Fatalf("expected model name from default agent file, got %q", cfg.Agent.Model.ModelName)
	}
	if cfg.Agent.SystemPrompt == "" {
		t.Fatal("expected non-empty system prompt loaded from default agent file")
	}
}
