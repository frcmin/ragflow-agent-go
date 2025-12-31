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

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// ToolCallSession is an interface for calling tools
type ToolCallSession interface {
	ToolCall(name string, arguments map[string]interface{}) (string, error)
	ToolCallAsync(ctx context.Context, name string, arguments map[string]interface{}) (string, error)
	GetTools() ([]MCPTool, error)
	Close() error
}

// headerTransport wraps http.RoundTripper to add custom headers
type headerTransport struct {
	base    http.RoundTripper
	headers map[string]string
}

func (t *headerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	for k, v := range t.headers {
		req.Header.Set(k, v)
	}
	return t.base.RoundTrip(req)
}

// MCPToolCallSession implements ToolCallSession for MCP servers using official Go SDK
type MCPToolCallSession struct {
	mcpServer       *MCPServer
	serverVariables map[string]string
	client          *mcp.Client
	session         *mcp.ClientSession
	mu              sync.Mutex
	closed          bool
}

// NewMCPToolCallSession creates a new MCP tool call session
func NewMCPToolCallSession(mcpServer *MCPServer, serverVariables map[string]string) *MCPToolCallSession {
	if serverVariables == nil {
		serverVariables = mcpServer.Variables
	}

	return &MCPToolCallSession{
		mcpServer:       mcpServer,
		serverVariables: serverVariables,
		closed:          false,
	}
}

// substituteVariables replaces template variables in a string
func (s *MCPToolCallSession) substituteVariables(input string) string {
	result := input
	for k, v := range s.serverVariables {
		result = strings.ReplaceAll(result, "${"+k+"}", v)
		result = strings.ReplaceAll(result, "$"+k, v)
	}
	return result
}

// buildHeaders builds HTTP headers with variable substitution
func (s *MCPToolCallSession) buildHeaders() map[string]string {
	headers := make(map[string]string)
	for h, v := range s.mcpServer.Headers {
		nh := s.substituteVariables(h)
		nv := s.substituteVariables(v)
		if strings.TrimSpace(nh) != "" && strings.TrimSpace(strings.TrimPrefix(nv, "Bearer")) != "" {
			headers[nh] = nv
		}
	}
	return headers
}

// buildHTTPClient builds an HTTP client with custom headers
func (s *MCPToolCallSession) buildHTTPClient() *http.Client {
	headers := s.buildHeaders()
	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: &headerTransport{
			base:    http.DefaultTransport,
			headers: headers,
		},
	}
}

// connect establishes connection to the MCP server using official SDK
func (s *MCPToolCallSession) connect(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.session != nil {
		return nil // Already connected
	}

	// Create MCP client
	s.client = mcp.NewClient(&mcp.Implementation{
		Name:    "ragflow-go",
		Version: "v1.0.0",
	}, nil)

	url := strings.TrimSpace(s.mcpServer.URL)
	httpClient := s.buildHTTPClient()

	var transport mcp.Transport

	switch s.mcpServer.ServerType {
	case MCPServerTypeSSE:
		// SSE transport
		transport = &mcp.SSEClientTransport{
			Endpoint:   url,
			HTTPClient: httpClient,
		}
	case MCPServerTypeStreamableHTTP:
		// Streamable HTTP transport
		transport = &mcp.StreamableClientTransport{
			Endpoint:   url,
			HTTPClient: httpClient,
		}
	default:
		return fmt.Errorf("unsupported MCP server type: %s", s.mcpServer.ServerType)
	}

	// Connect to the server
	var err error
	s.session, err = s.client.Connect(ctx, transport, nil)
	if err != nil {
		return fmt.Errorf("failed to connect to MCP server: %w", err)
	}

	return nil
}

// ToolCall calls a tool on the MCP server synchronously
func (s *MCPToolCallSession) ToolCall(name string, arguments map[string]interface{}) (string, error) {
	return s.ToolCallAsync(context.Background(), name, arguments)
}

// ToolCallAsync calls a tool on the MCP server asynchronously
func (s *MCPToolCallSession) ToolCallAsync(ctx context.Context, name string, arguments map[string]interface{}) (string, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return "", fmt.Errorf("session is closed")
	}
	s.mu.Unlock()

	// Ensure connected
	if err := s.connect(ctx); err != nil {
		return "", err
	}

	// Convert arguments to map[string]any
	args := make(map[string]any)
	for k, v := range arguments {
		args[k] = v
	}

	// Call the tool using official SDK
	params := &mcp.CallToolParams{
		Name:      name,
		Arguments: args,
	}

	result, err := s.session.CallTool(ctx, params)
	if err != nil {
		return "", fmt.Errorf("failed to call tool '%s': %w", name, err)
	}

	if result.IsError {
		if len(result.Content) > 0 {
			if textContent, ok := result.Content[0].(*mcp.TextContent); ok {
				return "", fmt.Errorf("MCP tool error: %s", textContent.Text)
			}
		}
		return "", fmt.Errorf("MCP tool error: unknown")
	}

	// Extract text content from result
	if len(result.Content) > 0 {
		if textContent, ok := result.Content[0].(*mcp.TextContent); ok {
			return textContent.Text, nil
		}
	}

	return "Unsupported content type", nil
}

// GetTools retrieves the list of available tools from the MCP server
func (s *MCPToolCallSession) GetTools() ([]MCPTool, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, fmt.Errorf("session is closed")
	}
	s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Ensure connected
	if err := s.connect(ctx); err != nil {
		return nil, err
	}

	// List tools using official SDK
	result, err := s.session.ListTools(ctx, &mcp.ListToolsParams{})
	if err != nil {
		return nil, fmt.Errorf("failed to list tools: %w", err)
	}

	// Convert to MCPTool
	tools := make([]MCPTool, 0, len(result.Tools))
	for _, t := range result.Tools {
		tool := MCPTool{
			Name:        t.Name,
			Description: t.Description,
		}
		// Convert input schema if available
		if t.InputSchema != nil {
			if schemaMap, ok := t.InputSchema.(map[string]interface{}); ok {
				tool.InputSchema = schemaMap
			}
		}
		tools = append(tools, tool)
	}

	return tools, nil
}

// Close closes the MCP session
func (s *MCPToolCallSession) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil
	}

	s.closed = true

	if s.session != nil {
		if err := s.session.Close(); err != nil {
			Warnf("Error closing MCP session: %v", err)
		}
		s.session = nil
	}

	return nil
}

// Reset resets the session state (for reuse)
func (s *MCPToolCallSession) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.session != nil {
		s.session.Close()
		s.session = nil
	}
	s.closed = false
}
