package model

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/tingly-dev/tingly-agentscope/pkg/message"
	"github.com/tingly-dev/tingly-agentscope/pkg/types"
)

// TryParseTextToolCalls attempts to parse tool calls from text content.
func TryParseTextToolCalls(text string) []message.ContentBlock {
	if blocks := parseXMLToolCalls(text); len(blocks) > 0 {
		return blocks
	}
	if blocks := parseJSONToolCalls(text); len(blocks) > 0 {
		return blocks
	}
	return nil
}

// parseXMLToolCalls parses tool calls from XML format.
// Supports two formats:
// 1. <use_tool name="tool_name" [id="tool_id"]>content</use_tool>
// 2. <tool_name arg_key="arg_value">...</tool_name> (generic XML format)
func parseXMLToolCalls(text string) []message.ContentBlock {
	var blocks []message.ContentBlock

	// Try format 1: <use_tool name="..." [id="..."]>content</use_tool>
	useToolRegex := regexp.MustCompile(`<use_tool\s+name="([^"]+)"(?:\s+id="([^"]+)")?\s*>([\s\S]*?)</use_tool>`)
	matches := useToolRegex.FindAllStringSubmatch(text, -1)

	for _, match := range matches {
		if len(match) >= 3 {
			toolName := match[1]
			toolID := match[2]
			content := match[3]

			// Generate ID if not provided
			if toolID == "" {
				toolID = types.GenerateID()
			}

			// Parse content as JSON if possible, otherwise use as plain text
			var input any
			if err := json.Unmarshal([]byte(content), &input); err != nil {
				// If not valid JSON, try to extract structured data
				input = parseToolContent(content)
			}

			blocks = append(blocks, &message.ToolUseBlock{
				ID:    toolID,
				Name:  toolName,
				Input: input,
			})
		}
	}

	// If we found matches with use_tool format, return them
	if len(blocks) > 0 {
		return blocks
	}

	// Try format 2: Generic XML format <tool_name [arg_key="arg_value"]>content</tool_name>
	// This pattern matches: <tag_name [attributes]>content</tag_name>
	// Note: Go regexp doesn't support backreferences, so we match opening and extract tag name
	// We need to match both with and without attributes
	genericToolRegex := regexp.MustCompile(`<([a-zA-Z_][a-zA-Z0-9_]*)(?:\s+([^>]*))?>([\s\S]*?)</[a-zA-Z_][a-zA-Z0-9_]*>`)
	genericMatches := genericToolRegex.FindAllStringSubmatch(text, -1)

	for _, match := range genericMatches {
		if len(match) >= 4 {
			openTagName := match[1]
			attributes := match[2] // May be empty string if no attributes
			content := strings.TrimSpace(match[3])

			// Extract the closing tag name from the original text to verify they match
			fullMatch := match[0]
			closingTagStart := strings.LastIndex(fullMatch, "</")
			if closingTagStart == -1 {
				continue
			}
			closingTagName := fullMatch[closingTagStart+2 : len(fullMatch)-1]

			// Verify opening and closing tags match
			if openTagName != closingTagName {
				continue
			}

			// Special case: use_tool tag requires name attribute
			if openTagName == "use_tool" && attributes == "" {
				// Skip use_tool without name attribute (invalid format)
				continue
			}

			// Parse attributes to extract arguments (if any)
			args := make(map[string]any)
			if attributes != "" {
				args = parseXMLAttributes(attributes)
			}

			// If there's content, try to add it as a special argument
			if content != "" {
				// Check if content is JSON
				var jsonContent any
				if err := json.Unmarshal([]byte(content), &jsonContent); err == nil {
					args["content"] = jsonContent
				} else {
					args["content"] = content
				}
			}

			// Only add if we have either attributes or content
			if len(args) > 0 {
				blocks = append(blocks, &message.ToolUseBlock{
					ID:    types.GenerateID(),
					Name:  openTagName,
					Input: args,
				})
			}
		}
	}

	return blocks
}

// parseXMLAttributes parses XML attributes like key="value" into a map
func parseXMLAttributes(attrs string) map[string]any {
	result := make(map[string]any)

	// Pattern to match key="value" pairs
	attrRegex := regexp.MustCompile(`([a-zA-Z_][a-zA-Z0-9_]*)\s*=\s*"([^"]*)"`)
	matches := attrRegex.FindAllStringSubmatch(attrs, -1)

	for _, match := range matches {
		if len(match) >= 3 {
			key := match[1]
			value := match[2]

			// Try to parse value as JSON, otherwise keep as string
			var jsonValue any
			if err := json.Unmarshal([]byte(value), &jsonValue); err == nil {
				result[key] = jsonValue
			} else {
				result[key] = value
			}
		}
	}

	return result
}

// parseToolContent attempts to parse tool content into structured data
func parseToolContent(content string) any {
	content = strings.TrimSpace(content)

	// Try to parse as JSON first
	var jsonData any
	if err := json.Unmarshal([]byte(content), &jsonData); err == nil {
		return jsonData
	}

	// If not JSON, try to parse as key-value pairs
	// Format: key: value or key=value
	lines := strings.Split(content, "\n")
	result := make(map[string]any)

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		// Try key: value format
		if parts := strings.SplitN(line, ":", 2); len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])

			// Try to parse value as JSON
			var jsonValue any
			if err := json.Unmarshal([]byte(value), &jsonValue); err == nil {
				result[key] = jsonValue
			} else {
				result[key] = value
			}
			continue
		}

		// Try key=value format
		if parts := strings.SplitN(line, "=", 2); len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])

			// Try to parse value as JSON
			var jsonValue any
			if err := json.Unmarshal([]byte(value), &jsonValue); err == nil {
				result[key] = jsonValue
			} else {
				result[key] = value
			}
			continue
		}

		// If no key-value pair found, store as "text" field
		if _, exists := result["text"]; !exists {
			result["text"] = line
		} else {
			// Append to existing text
			result["text"] = fmt.Sprintf("%v\n%s", result["text"], line)
		}
	}

	// If we only have text field, return just the text
	if len(result) == 1 {
		if text, ok := result["text"]; ok {
			return text
		}
	}

	return result
}

// parseJSONToolCalls parses tool calls from JSON array format.
// Expected format: [{"type": "tool_use", "id": "...", "name": "...", "input": {...}}]
func parseJSONToolCalls(text string) []message.ContentBlock {
	text = strings.TrimSpace(text)

	// Check if it looks like a JSON array
	if !strings.HasPrefix(text, "[") || !strings.HasSuffix(text, "]") {
		return nil
	}

	var jsonData []map[string]any
	if err := json.Unmarshal([]byte(text), &jsonData); err != nil {
		return nil
	}

	var blocks []message.ContentBlock
	for _, item := range jsonData {
		// Check if this is a tool_use block
		blockType, ok := item["type"].(string)
		if !ok || blockType != "tool_use" {
			continue
		}

		// Extract required fields
		id, _ := item["id"].(string)
		name, ok := item["name"].(string)
		if !ok || name == "" {
			continue
		}

		// Use generated ID if not provided
		if id == "" {
			id = types.GenerateID()
		}

		// Extract input
		input, _ := item["input"]

		blocks = append(blocks, &message.ToolUseBlock{
			ID:    id,
			Name:  name,
			Input: input,
		})
	}

	return blocks
}
