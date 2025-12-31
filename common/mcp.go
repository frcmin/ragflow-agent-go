// Copyright 2025 The InfiniFlow Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package common

// Note: MCPServerType, MCPServerTypeSSE, MCPServerTypeStreamableHTTP
// are defined in constants.go

// ValidMCPServerTypes contains all valid MCP server types
var ValidMCPServerTypes = map[MCPServerType]bool{
	MCPServerTypeSSE:            true,
	MCPServerTypeStreamableHTTP: true,
}

// MCPServer represents an MCP server configuration
type MCPServer struct {
	ID          string            `json:"id" gorm:"primaryKey;size:32"`
	TenantID    string            `json:"tenant_id" gorm:"size:32;index"`
	Name        string            `json:"name" gorm:"size:255"`
	ServerType  MCPServerType     `json:"server_type" gorm:"size:32"`
	URL         string            `json:"url" gorm:"size:1024"`
	Description string            `json:"description" gorm:"type:text"`
	Headers     map[string]string `json:"headers" gorm:"type:json"`
	Variables   map[string]string `json:"variables" gorm:"type:json"`
	CreateDate  string            `json:"create_date"`
	UpdateDate  string            `json:"update_date"`
}

// MCPTool represents a tool provided by an MCP server
type MCPTool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
}

// MCPToolResult represents the result of an MCP tool call
type MCPToolResult struct {
	Content []MCPToolContent `json:"content"`
	IsError bool             `json:"isError"`
}

// MCPToolContent represents content in MCP tool result
type MCPToolContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// MCPToolToOpenAITool converts MCP tool metadata to OpenAI tool format
func MCPToolToOpenAITool(tool MCPTool) map[string]interface{} {
	return map[string]interface{}{
		"type": "function",
		"function": map[string]interface{}{
			"name":        tool.Name,
			"description": tool.Description,
			"parameters":  tool.InputSchema,
		},
	}
}

// MCPToolFromMap creates an MCPTool from a map (for JSON unmarshaling)
func MCPToolFromMap(m map[string]interface{}) MCPTool {
	tool := MCPTool{}
	if name, ok := m["name"].(string); ok {
		tool.Name = name
	}
	if desc, ok := m["description"].(string); ok {
		tool.Description = desc
	}
	if schema, ok := m["inputSchema"].(map[string]interface{}); ok {
		tool.InputSchema = schema
	}
	return tool
}
