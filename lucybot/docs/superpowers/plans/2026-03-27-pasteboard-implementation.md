# Implementation Plan: Pasteboard Feature

## Overview
Implement placeholder-based pasteboard for handling large text pastes in the input window.

## Tasks

### Task 1: Create Pasteboard Core Structure
**Priority:** 1
**Estimated complexity:** Low

Create the fundamental data structures and core functionality for the pasteboard system.

**Requirements:**
- Create `internal/ui/pasteboard.go` with:
  - `Pasteboard` struct with entries map and nextID
  - `PasteEntry` struct with ID, Content, Lines, Chars
  - `NewPasteboard()` constructor
  - `Add(content string) PasteEntry` method
  - `Get(id int) (string, bool)` method
  - Helper functions for line/char counting
- Add unit tests for all pasteboard methods
- Test coverage goal: 90%+

**Acceptance criteria:**
- Pasteboard can store and retrieve entries
- ID generation works correctly (1, 2, 3, ...)
- Line counting handles various line ending styles (\n, \r\n, \r)

---

### Task 2: Implement Paste Detection
**Priority:** 2
**Estimated complexity:** Medium

Implement detection for bracketed paste mode and rate-based paste detection.

**Requirements:**
- Create `PasteDetector` struct in `internal/ui/input.go` (or separate file)
- Implement bracketed paste mode detection:
  - Detect `\x1b[200~` start sequence
  - Detect `\x1b[201~` end sequence
  - Buffer content between sequences
- Implement rate-based fallback detection:
  - Monitor `tea.KeyRunes` messages
  - Track timing and character count
  - Trigger paste if >50 chars within 100ms with newlines
- Add method: `IsPaste() bool` to check if current input is a paste
- Add method: `GetPasteContent() string` to retrieve buffered content
- Add unit tests for detection logic

**Acceptance criteria:**
- Bracketed paste detection works in supported terminals
- Rate-based detection catches pastes in terminals without bracketed paste
- Fast typing (normal input) doesn't trigger false positives
- Both single-line and multi-line content handled correctly

---

### Task 3: Integrate Paste Detection with Input Component
**Priority:** 3
**Estimated complexity:** Medium

Modify the Input component to use paste detection and create placeholders.

**Requirements:**
- Add `pasteboard *Pasteboard` field to Input struct
- Add `pasteDetector *PasteDetector` field to Input struct
- Modify `Input.Update()` to handle paste detection:
  - Check for paste on KeyRunes messages
  - If paste detected AND (contains newlines AND >100 chars):
    - Store in pasteboard
    - Insert `<<PASTE:N>>` token into textarea
  - Otherwise: paste normally
- Ensure paste detection doesn't interfere with normal typing
- Add integration tests

**Acceptance criteria:**
- Large multi-line pastes create placeholders
- Single-line and small pastes work normally
- Normal typing is not affected
- Popups (@ mentions, / commands) still work with placeholders present

---

### Task 4: Implement Placeholder Rendering
**Priority:** 4
**Estimated complexity:** Medium

Replace placeholder tokens with human-readable display text in the UI.

**Requirements:**
- Add `expandPlaceholders(text string, pb *Pasteboard) string` function
- Implement regex pattern: `<<PASTE:(\d+)>>`
- Replace tokens with `[Pasted text #N - X Lines]` format
- Handle large line counts: "10000+ Lines" for very large pastes
- Modify `Input.View()` to:
  - Get raw textarea value
  - Expand placeholders for display
  - Render with expanded text
  - Restore raw value (don't modify actual content)
- Handle edge cases: malformed tokens, missing IDs
- Add unit tests

**Acceptance criteria:**
- Placeholders display correctly in input area
- Very large pastes show capped line counts
- Malformed tokens don't crash the renderer
- User can type before/after/between placeholders

---

### Task 5: Implement Tab Expansion
**Priority:** 5
**Estimated complexity:** Medium

Allow users to expand placeholders back to full text using Tab key.

**Requirements:**
- Add `tryExpandPlaceholder() bool` method to Input
- Check if cursor is at start of `<<PASTE:N>>` token
- If yes: replace token with actual content from pasteboard
- Move cursor to end of expanded content
- Modify `Input.Update()` for `tea.KeyTab`:
  - Skip if popup visible (existing behavior)
  - Try placeholder expansion first
  - Fall through to normal Tab if no placeholder at cursor
- Handle case where pasteboard entry no longer exists (graceful handling)
- Add unit and integration tests

**Acceptance criteria:**
- Tab on placeholder expands it to full text
- Tab not on placeholder uses normal behavior
- Cursor positioning correct after expansion
- Expanded text is editable
- Multiple pastes expand independently

---

### Task 6: Implement Submit Resolution
**Priority:** 6
**Estimated complexity:** Low

Resolve all placeholders to actual content when user submits query.

**Requirements:**
- Add `GetValueForSubmit() string` method to Input
- Implement `resolvePlaceholders(text string, pb *Pasteboard) string`
- Replace all `<<PASTE:N>>` tokens with actual content
- Handle missing pasteboard IDs gracefully (leave token or show warning)
- Modify `app.handleSubmit()` to use `GetValueForSubmit()` instead of `Value()`
- Ensure resolved text is what gets saved to session
- Add unit tests

**Acceptance criteria:**
- Submitted queries contain full resolved text
- Chat history shows expanded content (not placeholders)
- Session files save resolved text
- Missing pasteboard entries handled gracefully

---

### Task 7: Add Edge Case Handling
**Priority:** 7
**Estimated complexity:** Low

Handle edge cases and error conditions.

**Requirements:**
- Empty/whitespace-only pastes: don't create placeholder
- Very large pastes (>10000 lines): cap display at "10000+ Lines"
- User manually types `<<PASTE:999>>`: handle gracefully on submit
- Paste after typing: "Hello " + paste → "Hello [Pasted text #1]"
- Multiple pastes in sequence: separate placeholders for each
- Add error logging for pasteboard failures
- Add tests for all edge cases

**Acceptance criteria:**
- All edge cases handled without crashing
- Appropriate fallback behavior for errors
- Tests cover all identified edge cases

---

### Task 8: Update Tests and Documentation
**Priority:** 8
**Estimated complexity:** Low

Ensure existing tests still pass and document new behavior.

**Requirements:**
- Run existing test suite and fix any breakage
- Update input component tests to handle placeholders
- Add integration test for full paste workflow
- Update placeholder text to mention Tab expansion
- Update any relevant documentation
- Test with various terminals (bracketed paste support)

**Acceptance criteria:**
- All existing tests pass
- New integration test passes
- User-facing documentation updated
- Manual testing successful on multiple terminals

---

## File Changes Summary

**New files:**
- `internal/ui/pasteboard.go` - Pasteboard core functionality

**Modified files:**
- `internal/ui/input.go` - Add paste detection, placeholders, Tab expansion
- `internal/ui/app.go` - Update handleSubmit to use GetValueForSubmit
- `internal/ui/input_test.go` - Add new tests

**Potential new files (optional):**
- `internal/ui/paste_detector.go` - If separation is cleaner

---

## Dependencies

- No external dependencies required
- Uses existing `github.com/charmbracelet/bubbletea` patterns
- Regex for token parsing (standard library)

---

## Testing Strategy

1. **Unit tests** for each new component (pasteboard, detector, expander)
2. **Integration tests** for full paste → placeholder → expand → submit flow
3. **Manual testing** on different terminals:
   - iTerm2 (bracketed paste)
   - Windows Terminal
   - GNOME Terminal
   - tmux sessions

---

## Rollout Considerations

- Pasteboard is per-session only (no persistence complexity)
- Feature is additive (doesn't break existing input behavior)
- Fallback to normal paste if detection fails (graceful degradation)
