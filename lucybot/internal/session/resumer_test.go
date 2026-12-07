package session

import (
	"context"
	"testing"
	"time"

	"github.com/tingly-dev/tingly-agentscope/pkg/memory"
	"github.com/tingly-dev/tingly-agentscope/pkg/message"
	"github.com/tingly-dev/tingly-agentscope/pkg/types"
)

func TestResumer(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONLStore(tmpDir, "")

	// Create a test session
	sessionID := "resume-test"
	msg := JSONLMessage{
		Role:      "user",
		Content:   "Test message",
		Timestamp: time.Now(),
	}
	if err := store.SaveMessage(sessionID, msg); err != nil {
		t.Fatalf("Setup failed: %v", err)
	}

	// Create resumer and load
	resumer := NewResumer(store)
	mem := memory.NewHistory(100)

	loadedCount, err := resumer.LoadIntoMemory(context.Background(), sessionID, mem)
	if err != nil {
		t.Fatalf("LoadIntoMemory failed: %v", err)
	}

	if loadedCount != 1 {
		t.Errorf("Expected 1 message loaded, got %d", loadedCount)
	}

	// Verify message is in memory
	messages := mem.GetMessages()
	if len(messages) != 1 {
		t.Errorf("Expected 1 message in memory, got %d", len(messages))
	}
}

func TestResumerLoadIntoRecordingMemory_DoesNotCreateCopiedSession(t *testing.T) {
	tmpDir := t.TempDir()
	store := NewJSONLStore(tmpDir, "lucybot")
	sessionID := "resume-source"

	// Seed an existing persisted session.
	if err := store.SaveMessage(sessionID, JSONLMessage{
		Role:      "user",
		Content:   "original message",
		Timestamp: time.Now(),
	}); err != nil {
		t.Fatalf("failed to seed session: %v", err)
	}

	recorder := NewRecorder(store, "lucybot", "/tmp/project", "test-model")
	recordingMem := NewRecordingMemory(memory.NewHistory(100), recorder, "")
	resumer := NewResumer(store)

	loadedCount, err := resumer.LoadIntoMemory(context.Background(), sessionID, recordingMem)
	if err != nil {
		t.Fatalf("LoadIntoMemory failed: %v", err)
	}
	if loadedCount != 1 {
		t.Fatalf("expected 1 loaded message, got %d", loadedCount)
	}

	// After resume, no copied session should be created.
	sessions, err := store.List()
	if err != nil {
		t.Fatalf("failed to list sessions: %v", err)
	}
	if len(sessions) != 1 {
		t.Fatalf("expected exactly 1 session after resume, got %d", len(sessions))
	}
	if sessions[0].ID != sessionID {
		t.Fatalf("expected only session %q, got %q", sessionID, sessions[0].ID)
	}

	// New conversation should append to the resumed session once session ID is set.
	recorder.SetSessionID(sessionID, "")
	if err := recordingMem.Add(context.Background(), message.NewMsg("", "follow-up", types.RoleUser)); err != nil {
		t.Fatalf("failed to append follow-up message: %v", err)
	}

	messages, err := store.LoadMessages(sessionID)
	if err != nil {
		t.Fatalf("failed to load messages: %v", err)
	}
	if len(messages) != 2 {
		t.Fatalf("expected 2 messages in resumed session, got %d", len(messages))
	}
}
