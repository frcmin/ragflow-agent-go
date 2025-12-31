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

package component

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"ragflow/api/db/services"
	"ragflow/common"
)

// ToolMeta defines the metadata for a tool
type ToolMeta struct {
	Name        string                            `json:"name"`
	Description string                            `json:"description"`
	Parameters  map[string]map[string]interface{} `json:"parameters"`
}

// AgentParam defines parameters for the Agent component (with tools support)
type AgentParam struct {
	*LLMParam
	Meta            ToolMeta                 `json:"meta"`
	FunctionName    string                   `json:"function_name"`
	Tools           []map[string]interface{} `json:"tools"`
	MCP             []map[string]interface{} `json:"mcp"`
	MaxRounds       int                      `json:"max_rounds"`
	Description     string                   `json:"description"`
	MaxRetries      int                      `json:"max_retries"`
	DelayAfterError float64                  `json:"delay_after_error"`
}

// NewAgentParam creates a new AgentParam
func NewAgentParam() *ComponentParamBase {
	base := NewLLMParam()

	// Initialize inputs from meta parameters (like Python's _init_inputs)
	base.Inputs["user_prompt"] = map[string]interface{}{
		"type":        "string",
		"description": "This is the order you need to send to the agent.",
		"default":     "",
		"required":    true,
	}
	base.Inputs["reasoning"] = map[string]interface{}{
		"type":        "string",
		"description": "Supervisor's reasoning for choosing the this agent. Explain why this agent is being invoked and what is expected of it.",
		"required":    true,
	}
	base.Inputs["context"] = map[string]interface{}{
		"type":        "string",
		"description": "All relevant background information, prior facts, decisions, and state needed by the agent to solve the current query. Should be as detailed and self-contained as possible.",
		"required":    true,
	}

	// Agent-specific parameters
	base.Inputs["function_name"] = "agent"
	base.Inputs["tools"] = []interface{}{}
	base.Inputs["mcp"] = []interface{}{}
	base.Inputs["max_rounds"] = 5
	base.Inputs["description"] = ""
	base.Inputs["max_retries"] = 3
	base.Inputs["delay_after_error"] = 1.0
	return base
}

// Check validates the AgentParam
func (p *AgentParam) Check() error {
	if p.LLMParam != nil {
		if err := p.LLMParam.Check(); err != nil {
			return err
		}
	}
	if p.MaxRounds < 0 {
		return fmt.Errorf("max_rounds must be non-negative")
	}
	return nil
}

// GetMeta returns the tool metadata for the agent
func (p *AgentParam) GetMeta() ToolMeta {
	if p.Meta.Name == "" {
		p.Meta = ToolMeta{
			Name:        "agent",
			Description: "This is an agent for a specific task.",
			Parameters: map[string]map[string]interface{}{
				"user_prompt": {
					"type":        "string",
					"description": "This is the order you need to send to the agent.",
					"default":     "",
					"required":    true,
				},
				"reasoning": {
					"type":        "string",
					"description": "Supervisor's reasoning for choosing the this agent. Explain why this agent is being invoked and what is expected of it.",
					"required":    true,
				},
				"context": {
					"type":        "string",
					"description": "All relevant background information, prior facts, decisions, and state needed by the agent to solve the current query. Should be as detailed and self-contained as possible.",
					"required":    true,
				},
			},
		}
	}
	return p.Meta
}

// Agent implements the Agent component with tools support
// This is the Go equivalent of Python's agent_with_tools.py
type Agent struct {
	*LLM
	agentParam   *AgentParam
	tools        map[string]ComponentInterface
	toolMeta     []map[string]interface{}
	mcpSessions  map[string]*common.MCPToolCallSession // MCP tool name -> session
	mcpToolNames map[string]string                     // MCP tool name -> original MCP server tool name
}

// NewAgent creates a new Agent component
func NewAgent(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	// Create LLM base
	llmBase := NewLLM(canvas, id, param).(*LLM)

	// Create AgentParam, reusing llmBase.param which has already loaded from DSL
	agentParam := &AgentParam{
		LLMParam:        llmBase.param, // Use the already-loaded LLMParam from LLM base
		FunctionName:    "agent",
		Tools:           []map[string]interface{}{},
		MCP:             []map[string]interface{}{},
		MaxRounds:       5,
		MaxRetries:      3,
		DelayAfterError: 1.0,
	}

	// Load Agent-specific params from inputs
	if v, ok := param.Inputs["function_name"].(string); ok {
		agentParam.FunctionName = v
	}
	if v, ok := param.Inputs["tools"].([]interface{}); ok {
		for _, t := range v {
			if tm, ok := t.(map[string]interface{}); ok {
				agentParam.Tools = append(agentParam.Tools, tm)
			}
		}
	}
	if v, ok := param.Inputs["mcp"].([]interface{}); ok {
		for _, m := range v {
			if mm, ok := m.(map[string]interface{}); ok {
				agentParam.MCP = append(agentParam.MCP, mm)
			}
		}
	}
	if v, ok := param.Inputs["max_rounds"].(float64); ok {
		agentParam.MaxRounds = int(v)
	}
	if v, ok := param.Inputs["max_rounds"].(int); ok {
		agentParam.MaxRounds = v
	}
	if v, ok := param.Inputs["description"].(string); ok {
		agentParam.Description = v
	}
	if v, ok := param.Inputs["max_retries"].(float64); ok {
		agentParam.MaxRetries = int(v)
	} else if v, ok := param.Inputs["max_retries"].(int); ok {
		agentParam.MaxRetries = v
	}
	if v, ok := param.Inputs["delay_after_error"].(float64); ok {
		agentParam.DelayAfterError = v
	}

	agent := &Agent{
		LLM:          llmBase,
		agentParam:   agentParam,
		tools:        make(map[string]ComponentInterface),
		toolMeta:     []map[string]interface{}{},
		mcpSessions:  make(map[string]*common.MCPToolCallSession),
		mcpToolNames: make(map[string]string),
	}

	// Load tools
	agent.loadTools()

	return agent
}

// loadTools loads tool objects from the tools configuration
func (a *Agent) loadTools() {
	for _, cpnConfig := range a.agentParam.Tools {
		tool, err := a.loadToolObj(cpnConfig)
		if err != nil {
			common.Warnf("Failed to load tool: %v", err)
			continue
		}
		if tool == nil {
			continue
		}

		// Get tool meta
		meta := a.getToolMeta(tool)
		if funcName, ok := meta["function"].(map[string]interface{}); ok {
			if name, ok := funcName["name"].(string); ok {
				a.tools[name] = tool
				a.toolMeta = append(a.toolMeta, meta)
			}
		}
	}

	// Load MCP tools
	a.loadMCPTools()
}

// loadToolObj loads a single tool object from configuration
func (a *Agent) loadToolObj(cpnConfig map[string]interface{}) (ComponentInterface, error) {
	componentName, ok := cpnConfig["component_name"].(string)
	if !ok {
		return nil, fmt.Errorf("component_name not found in tool config")
	}

	// Get params
	params, _ := cpnConfig["params"].(map[string]interface{})

	// Create param using registry
	param, err := DefaultRegistry.CreateParam(componentName + "Param")
	if err != nil {
		param = NewComponentParamBase()
	}
	param.Update(params)

	// Check param
	if checker, ok := interface{}(param).(interface{ Check() error }); ok {
		if err := checker.Check(); err != nil {
			a.SetOutput("_ERROR", componentName+fmt.Sprintf(" configuration error: %v", err))
			return nil, err
		}
	}

	// Create component ID
	toolName, _ := cpnConfig["name"].(string)
	toolName = strings.ReplaceAll(toolName, " ", "_")
	cpnID := fmt.Sprintf("%s-->%s", a.GetID(), toolName)

	// Create component using registry
	tool, err := DefaultRegistry.CreateComponent(componentName, a.Canvas, cpnID, param)
	if err != nil {
		return nil, err
	}

	return tool, nil
}

// loadMCPTools loads MCP tools from the MCP configuration
// Python equivalent:
//
//	for mcp in self._param.mcp:
//	    _, mcp_server = MCPServerService.get_by_id(mcp["mcp_id"])
//	    tool_call_session = MCPToolCallSession(mcp_server, mcp_server.variables)
//	    for tnm, meta in mcp["tools"].items():
//	        self.tool_meta.append(mcp_tool_metadata_to_openai_tool(meta))
//	        self.tools[tnm] = tool_call_session
func (a *Agent) loadMCPTools() {
	for _, mcpConfig := range a.agentParam.MCP {
		mcpID, ok := mcpConfig["mcp_id"].(string)
		if !ok {
			common.Warnf("MCP config missing mcp_id: %v", mcpConfig)
			continue
		}

		// Get MCP server from database
		mcpServer, err := services.GetMCPServerByID(mcpID)
		if err != nil {
			common.Warnf("Failed to get MCP server %s: %v", mcpID, err)
			continue
		}

		// Create MCP tool call session
		session := common.NewMCPToolCallSession(mcpServer, mcpServer.Variables)

		// Get tools from config
		tools, ok := mcpConfig["tools"].(map[string]interface{})
		if !ok {
			common.Warnf("MCP config missing tools: %v", mcpConfig)
			continue
		}

		// Register each MCP tool
		for toolName, toolMetaRaw := range tools {
			// Convert tool meta to OpenAI format
			var mcpTool common.MCPTool
			if metaMap, ok := toolMetaRaw.(map[string]interface{}); ok {
				mcpTool = common.MCPToolFromMap(metaMap)
			} else {
				common.Warnf("Invalid MCP tool meta for %s: %v", toolName, toolMetaRaw)
				continue
			}

			// Convert to OpenAI tool format
			openAITool := common.MCPToolToOpenAITool(mcpTool)
			a.toolMeta = append(a.toolMeta, openAITool)

			// Store session for this tool
			a.mcpSessions[toolName] = session
			a.mcpToolNames[toolName] = mcpTool.Name

			common.Debugf("Loaded MCP tool: %s from server %s", toolName, mcpServer.Name)
		}
	}
}

// getToolMeta gets metadata from a tool component
func (a *Agent) getToolMeta(tool ComponentInterface) map[string]interface{} {
	// Try to call GetMeta if available
	if metaGetter, ok := tool.(interface{ GetMeta() map[string]interface{} }); ok {
		return metaGetter.GetMeta()
	}

	// Default meta
	return map[string]interface{}{
		"function": map[string]interface{}{
			"name":        tool.GetComponentName(),
			"description": "",
			"parameters":  map[string]interface{}{},
		},
	}
}

// GetMeta returns the agent's tool metadata
func (a *Agent) GetMeta() map[string]interface{} {
	// Get function name from ID
	parts := strings.Split(a.GetID(), "-->")
	functionName := parts[len(parts)-1]
	a.agentParam.FunctionName = functionName

	meta := a.agentParam.GetMeta()
	result := map[string]interface{}{
		"function": map[string]interface{}{
			"name":        functionName,
			"description": meta.Description,
			"parameters": map[string]interface{}{
				"type":       "object",
				"properties": meta.Parameters,
				"required":   []string{"user_prompt", "reasoning", "context"},
			},
		},
	}

	return result
}

// GetInputForm returns the input form definition
func (a *Agent) GetInputForm() map[string]interface{} {
	res := make(map[string]interface{})

	// Get input elements from base
	for k, v := range a.GetInputElements() {
		if vm, ok := v.(map[string]interface{}); ok {
			res[k] = map[string]interface{}{
				"type": "line",
				"name": vm["name"],
			}
		}
	}

	// Add input forms from tools
	for _, tool := range a.tools {
		if formGetter, ok := tool.(interface{ GetInputForm() map[string]interface{} }); ok {
			for k, v := range formGetter.GetInputForm() {
				res[k] = v
			}
		}
	}

	return res
}

// getOutputSchema gets the structured output schema if configured
func (a *Agent) getOutputSchema() map[string]interface{} {
	outputs := a.Param.Outputs
	if outputs == nil {
		return nil
	}

	structured, ok := outputs["structured"].(map[string]interface{})
	if !ok {
		return nil
	}

	// Check if it has properties
	if props, ok := structured["properties"].(map[string]interface{}); ok && len(props) > 0 {
		return structured
	}

	// Check nested schema
	for _, key := range []string{"schema", "structured"} {
		if nested, ok := structured[key].(map[string]interface{}); ok {
			if props, ok := nested["properties"].(map[string]interface{}); ok && len(props) > 0 {
				return nested
			}
		}
	}

	return nil
}

// Invoke executes the Agent component
func (a *Agent) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	a.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if a.CheckIfCanceled("Agent processing") {
		return a.outputAll(), nil
	}

	// Handle user_prompt from kwargs
	if userPrompt, ok := kwargs["user_prompt"]; ok && userPrompt != nil {
		usrPmt := ""
		if reasoning, ok := kwargs["reasoning"].(string); ok && reasoning != "" {
			usrPmt += "\nREASONING:\n" + reasoning + "\n"
		}
		if context, ok := kwargs["context"].(string); ok && context != "" {
			usrPmt += "\nCONTEXT:\n" + context + "\n"
		}
		if usrPmt != "" {
			usrPmt += "\nQUERY:\n" + fmt.Sprintf("%v", userPrompt) + "\n"
		} else {
			usrPmt = fmt.Sprintf("%v", userPrompt)
		}
		a.agentParam.LLMParam.Prompts = []map[string]interface{}{
			{"role": "user", "content": usrPmt},
		}
	}

	// If no tools, just use LLM invoke
	// Check if there are any tools (component tools or MCP tools)
	// Python: if not self.tools:
	if len(a.tools) == 0 && len(a.mcpSessions) == 0 {
		if a.CheckIfCanceled("Agent processing") {
			return a.outputAll(), nil
		}
		return a.LLM.Invoke(ctx, kwargs)
	}

	// Prepare prompt and messages
	prompt, msg := a.preparePromptAndMessages(kwargs)

	// Get output schema if configured
	outputSchema := a.getOutputSchema()
	schemaPrompt := ""
	if outputSchema != nil {
		schemaBytes, _ := json.MarshalIndent(outputSchema, "", "  ")
		schemaPrompt = fmt.Sprintf("Output JSON matching this schema:\n%s", string(schemaBytes))
	}

	// Check if downstream is Message component and should use streaming
	// Python: if any([self._canvas.get_component_obj(cid).component_name.lower()=="message" for cid in downstreams]) and not (ex and ex["goto"]) and not output_schema:
	downstreams := a.Canvas.GetComponentDownstream(a.GetID())
	ex := a.ExceptionHandler()
	hasMessageDownstream := false
	for _, cid := range downstreams {
		if cpnInstance := a.Canvas.GetComponentInstance(cid); cpnInstance != nil {
			if cpn, ok := cpnInstance.(ComponentInterface); ok {
				if strings.ToLower(cpn.GetComponentName()) == "message" {
					hasMessageDownstream = true
					break
				}
			}
		}
	}

	// Use streaming if downstream is Message, no exception goto, and no schema
	exHasGoto := ex != nil && ex["goto"] != nil && ex["goto"] != ""
	if hasMessageDownstream && !exHasGoto && outputSchema == nil {
		// Set streaming output function
		a.SetOutput("content", a.createStreamFuncWithTools(prompt, msg))
		return a.outputAll(), nil
	}

	// Execute ReAct loop with tools (non-streaming)
	answer, useTools, err := a.reactWithTools(ctx, prompt, msg, schemaPrompt)
	if err != nil {
		a.SetOutput("_ERROR", err.Error())
		return a.outputAll(), err
	}

	// Handle errors in answer
	if strings.Contains(answer, "**ERROR**") {
		common.Errorf("Agent._chat got error. response: %s", answer)
		if defaultVal := a.getExceptionDefaultValue(); defaultVal != "" {
			a.SetOutput("content", defaultVal)
		} else {
			a.SetOutput("_ERROR", answer)
		}
		return a.outputAll(), nil
	}

	// Handle structured output
	if outputSchema != nil {
		obj, err := a.parseStructuredOutput(answer)
		if err != nil {
			a.SetOutput("_ERROR", err.Error())
			return a.outputAll(), nil
		}
		a.SetOutput("structured", obj)
		if len(useTools) > 0 {
			a.SetOutput("use_tools", useTools)
		}
		return a.outputAll(), nil
	}

	a.SetOutput("content", answer)
	if len(useTools) > 0 {
		a.SetOutput("use_tools", useTools)
	}

	return a.outputAll(), nil
}

// preparePromptAndMessages prepares the system prompt and messages for the agent
// Python equivalent: prompt, msg, user_defined_prompt = self._prepare_prompt_variables()
func (a *Agent) preparePromptAndMessages(kwargs map[string]interface{}) (string, []map[string]interface{}) {
	// Step 1: Get input element values into args (like Python's _prepare_prompt_variables)
	args := make(map[string]interface{})
	var inputElements map[string]interface{}

	// Use debug_inputs if available, otherwise get_input_elements
	if a.Param.DebugInputs != nil && len(a.Param.DebugInputs) > 0 {
		inputElements = a.Param.DebugInputs
	} else {
		inputElements = a.GetInputElements()
	}

	for k, o := range inputElements {
		if om, ok := o.(map[string]interface{}); ok {
			val := om["value"]
			// Convert non-string values to JSON string
			if strVal, ok := val.(string); ok {
				args[k] = strVal
			} else if val != nil {
				if jsonBytes, err := json.Marshal(val); err == nil {
					args[k] = string(jsonBytes)
				} else {
					args[k] = fmt.Sprintf("%v", val)
				}
			} else {
				args[k] = ""
			}
			a.SetInputValue(k, args[k])
		}
	}

	// Step 2: Build messages from history (Python: msg = history[:-1])
	history := a.Canvas.GetHistory(a.Param.MessageHistoryWindowSize)
	messages := []map[string]interface{}{}
	if len(history) > 1 {
		// Exclude the last message (like Python's [:-1])
		messages = append(messages, history[:len(history)-1]...)
	} else if len(history) == 1 {
		// If only one message, keep it
		messages = append(messages, history...)
	}

	// Step 3: Process prompts (Python: _sys_prompt_and_msg)
	// Ensure prompts is a list
	prompts := a.agentParam.LLMParam.Prompts
	if prompts == nil {
		prompts = []map[string]interface{}{}
	}

	for _, p := range prompts {
		pCopy := make(map[string]interface{})
		for k, v := range p {
			pCopy[k] = v
		}

		// Skip if last message has same role
		if len(messages) > 0 {
			lastRole := messages[len(messages)-1]["role"]
			if lastRole == pCopy["role"] {
				continue
			}
		}

		// Format content with args (variable substitution)
		if content, ok := pCopy["content"].(string); ok {
			pCopy["content"] = a.stringFormat(content, args)
		}
		messages = append(messages, pCopy)
	}

	// Step 4: Format system prompt with args
	sysPrompt := a.agentParam.LLMParam.SysPrompt
	if sysPrompt == "" {
		// Default system prompt for agent
		sysPrompt = "You are a helpful AI assistant with access to tools."
	}
	sysPrompt = a.stringFormat(sysPrompt, args)

	return sysPrompt, messages
}

// stringFormat replaces {key} placeholders with values from args
// Python equivalent: self.string_format(content, args)
func (a *Agent) stringFormat(template string, args map[string]interface{}) string {
	result := template
	for k, v := range args {
		placeholder := "{" + k + "}"
		if strVal, ok := v.(string); ok {
			result = strings.ReplaceAll(result, placeholder, strVal)
		} else if v != nil {
			result = strings.ReplaceAll(result, placeholder, fmt.Sprintf("%v", v))
		}
	}
	return result
}

// reactWithTools executes the ReAct loop with tool calling
func (a *Agent) reactWithTools(ctx context.Context, prompt string, history []map[string]interface{}, schemaPrompt string) (string, []map[string]interface{}, error) {
	useTools := []map[string]interface{}{}
	answer := ""

	// Build system message with tool descriptions
	toolDescriptions := a.buildToolDescriptions()
	systemPrompt := prompt
	if toolDescriptions != "" {
		systemPrompt += "\n\nAvailable tools:\n" + toolDescriptions
	}
	if schemaPrompt != "" {
		systemPrompt += "\n\n" + schemaPrompt
	}

	// Create message history with system prompt
	messages := []map[string]interface{}{
		{"role": "system", "content": systemPrompt},
	}
	messages = append(messages, history...)

	// ReAct loop
	for round := 0; round <= a.agentParam.MaxRounds; round++ {
		if a.CheckIfCanceled("Agent ReAct loop") {
			return answer, useTools, nil
		}

		// TODO: Implement actual LLM call with tool use
		// For now, simulate a direct response
		common.Debugf("Agent ReAct round %d/%d", round+1, a.agentParam.MaxRounds)

		// Placeholder: Generate response using LLM
		response := a.generateResponse(ctx, messages)

		// Check if response contains tool calls
		toolCalls := a.parseToolCalls(response)
		if len(toolCalls) == 0 {
			// No tool calls, this is the final answer
			answer = response
			break
		}

		// Execute tool calls
		for _, toolCall := range toolCalls {
			name, _ := toolCall["name"].(string)
			args, _ := toolCall["arguments"].(map[string]interface{})

			if name == "complete_task" {
				// Task complete, generate final answer
				answer = a.generateFinalAnswer(ctx, messages)
				return answer, useTools, nil
			}

			// Execute tool
			result, err := a.executeTool(ctx, name, args)
			if err != nil {
				messages = append(messages, map[string]interface{}{
					"role":    "user",
					"content": fmt.Sprintf("Tool error: %v", err),
				})
				continue
			}

			useTools = append(useTools, map[string]interface{}{
				"name":      name,
				"arguments": args,
				"results":   result,
			})

			// Add tool result to messages
			messages = append(messages, map[string]interface{}{
				"role":    "assistant",
				"content": response,
			})
			messages = append(messages, map[string]interface{}{
				"role":    "user",
				"content": fmt.Sprintf("Tool '%s' returned: %v", name, result),
			})
		}
	}

	if answer == "" {
		// Max rounds exceeded, generate final answer
		answer = a.generateFinalAnswer(ctx, messages)
	}

	return answer, useTools, nil
}

// AgentToolSession implements llm.ToolCallSession for the Agent
// Python: MCP sessions and component tools are combined into one session
type AgentToolSession struct {
	agent *Agent
}

// ToolCall implements llm.ToolCallSession.ToolCall
// Routes tool calls to either MCP sessions or component tools
func (s *AgentToolSession) ToolCall(name string, args map[string]interface{}) (interface{}, error) {
	return s.agent.executeTool(context.Background(), name, args)
}

// bindToolsToModel binds tools to the chat model
// Python: self.chat_mdl.bind_tools(mcp_sessions, self.tool_meta)
func (a *Agent) bindToolsToModel() error {
	if a.LLM.chatMdl == nil {
		return fmt.Errorf("chat model not initialized")
	}

	// Create session adapter
	session := &AgentToolSession{agent: a}

	// Bind tools to the chat model
	return a.LLM.chatMdl.BindTools(session, a.toolMeta)
}

// createStreamFuncWithTools creates a StreamFunc for streaming output with tools
// Python equivalent: partial(self.stream_output_with_tools_async, prompt, deepcopy(msg), user_defined_prompt)
func (a *Agent) createStreamFuncWithTools(prompt string, msg []map[string]interface{}) StreamFunc {
	return func() <-chan string {
		ch := make(chan string, 100)
		// Bind tools to the chat model before streaming
		if err := a.bindToolsToModel(); err != nil {
			common.Warnf("failed to bind tools: %v", err)
		}
		go a.streamOutputWithTools(prompt, msg, ch)
		return ch
	}
}

// streamOutputWithTools streams output through the ReAct loop
// Python equivalent: async def stream_output_with_tools_async
func (a *Agent) streamOutputWithTools(prompt string, msg []map[string]interface{}, ch chan<- string) {
	defer close(ch)

	ctx := context.Background()

	// If we have tools (component tools or MCP), use ChatStreamWithTools
	if len(a.tools) != 0 || len(a.mcpSessions) != 0 {
		// Bind tools to the model first
		if err := a.bindToolsToModel(); err != nil {
			common.Warnf("failed to bind tools: %v", err)
		}

		// Build messages with system prompt
		messages := []map[string]interface{}{
			{"role": "system", "content": prompt},
		}
		if msg[0]["role"] == "system" {
			msg = msg[1:]
		}
		messages = append(messages, msg...)

		// Call streaming with tools
		streamCh, err := a.LLM.chatMdl.ChatStreamWithTools(ctx, messages, a.toolMeta, nil)
		if err != nil {
			common.Errorf("ChatStreamWithTools error: %v", err)
			ch <- fmt.Sprintf("**ERROR**: %v", err)
			return
		}

		// Forward chunks to output channel
		answer := ""
		for chunk := range streamCh {
			if a.CheckIfCanceled("Agent streaming") {
				return
			}
			ch <- chunk
			answer += chunk
		}
		a.SetOutput("content", answer)
		return
	}

	// Build system message
	toolDescriptions := a.buildToolDescriptions()
	systemPrompt := prompt
	if toolDescriptions != "" {
		systemPrompt += "\n\nAvailable tools:\n" + toolDescriptions
	}

	// Create message history with system prompt
	messages := []map[string]interface{}{
		{"role": "system", "content": systemPrompt},
	}
	messages = append(messages, msg...)

	answer := ""
	useTools := []map[string]interface{}{}

	// ReAct loop with streaming
	for round := 0; round <= a.agentParam.MaxRounds; round++ {
		if a.CheckIfCanceled("Agent streaming") {
			return
		}

		// Get LLM response
		response := a.generateResponse(ctx, messages)

		// Check for completion signal
		if strings.Contains(response, "COMPLETE_TASK") || !strings.Contains(response, "{") {
			// Add instruction for final answer
			messages = append(messages, map[string]interface{}{
				"role":    "user",
				"content": "Respond with a formal answer. FORGET(DO NOT mention) about `COMPLETE_TASK`. The language for the response MUST be as the same as the first user request.",
			})

			// Stream the final response using streaming LLM call
			for chunk := range a.generateResponseStreamly(messages) {
				if a.CheckIfCanceled("Agent streaming") {
					return
				}

				if strings.Contains(chunk, "**ERROR**") {
					if defaultVal := a.getExceptionDefaultValue(); defaultVal != "" {
						a.SetOutput("content", defaultVal)
						ch <- defaultVal
					} else {
						a.SetOutput("_ERROR", chunk)
					}
					return
				}

				// Stream each chunk
				ch <- chunk
				answer += chunk
			}
			break
		}

		// Parse tool calls
		toolCalls := a.parseToolCalls(response)
		if len(toolCalls) == 0 {
			// No tool calls, stream response directly
			ch <- response
			answer += response
			break
		}

		// Execute tools
		for _, tc := range toolCalls {
			name, _ := tc["name"].(string)
			args, _ := tc["arguments"].(map[string]interface{})

			result, err := a.executeTool(ctx, name, args)
			if err != nil {
				messages = append(messages, map[string]interface{}{
					"role":    "user",
					"content": fmt.Sprintf("Tool error: %v", err),
				})
				continue
			}

			useTools = append(useTools, map[string]interface{}{
				"name":      name,
				"arguments": args,
				"results":   result,
			})

			messages = append(messages, map[string]interface{}{
				"role":    "assistant",
				"content": response,
			})
			messages = append(messages, map[string]interface{}{
				"role":    "user",
				"content": fmt.Sprintf("Tool '%s' returned: %v", name, result),
			})
		}
	}

	a.SetOutput("content", answer)
	if len(useTools) > 0 {
		a.SetOutput("use_tools", useTools)
	}
}

// buildToolDescriptions builds a description of available tools
func (a *Agent) buildToolDescriptions() string {
	if len(a.toolMeta) == 0 {
		return ""
	}

	var descriptions []string
	for _, meta := range a.toolMeta {
		if fn, ok := meta["function"].(map[string]interface{}); ok {
			name, _ := fn["name"].(string)
			desc, _ := fn["description"].(string)
			descriptions = append(descriptions, fmt.Sprintf("- %s: %s", name, desc))
		}
	}

	return strings.Join(descriptions, "\n")
}

// generateResponse generates a response using the LLM
// Python: Uses self.chat_mdl.chat() or similar
func (a *Agent) generateResponse(ctx context.Context, messages []map[string]interface{}) string {
	if len(messages) == 0 {
		return ""
	}

	// Use the LLM's generate method (inherited from LLM base)
	ans, err := a.LLM.generate(messages, nil)
	if err != nil {
		common.Errorf("Agent generateResponse error: %v", err)
		return fmt.Sprintf("**ERROR**: %v", err)
	}
	return ans
}

// generateResponseStreamly generates a streaming response using the LLM
// Python: async for delta_ans in self._generate_streamly_async(msg)
func (a *Agent) generateResponseStreamly(messages []map[string]interface{}) <-chan string {
	// Use the LLM's generateStreamly method (inherited from LLM base)
	return a.LLM.generateStreamly(messages, nil)
}

// generateFinalAnswer generates the final answer
func (a *Agent) generateFinalAnswer(ctx context.Context, messages []map[string]interface{}) string {
	// Add instruction for final answer
	messages = append(messages, map[string]interface{}{
		"role":    "user",
		"content": "Please provide a comprehensive final answer based on all the information gathered.",
	})
	return a.generateResponse(ctx, messages)
}

// parseToolCalls parses tool calls from the LLM response
func (a *Agent) parseToolCalls(response string) []map[string]interface{} {
	// Try to parse JSON array from response
	var toolCalls []map[string]interface{}

	// Remove code blocks
	cleaned := regexp.MustCompile("```.*").ReplaceAllString(response, "")

	if err := json.Unmarshal([]byte(cleaned), &toolCalls); err != nil {
		return nil
	}

	return toolCalls
}

// executeTool executes a tool by name
// Supports both component tools and MCP tools
func (a *Agent) executeTool(ctx context.Context, name string, args map[string]interface{}) (interface{}, error) {
	// First check if it's a component tool
	if tool, ok := a.tools[name]; ok {
		// Invoke the tool
		outputs, err := tool.Invoke(ctx, args)
		if err != nil {
			return nil, err
		}

		// Return the content or full outputs
		if content, ok := outputs["content"]; ok {
			return content, nil
		}
		return outputs, nil
	}

	// Check if it's an MCP tool
	if session, ok := a.mcpSessions[name]; ok {
		// Get the original tool name (may be different from the key)
		toolName := name
		if originalName, ok := a.mcpToolNames[name]; ok {
			toolName = originalName
		}

		// Call MCP tool
		result, err := session.ToolCallAsync(ctx, toolName, args)
		if err != nil {
			return nil, fmt.Errorf("MCP tool error: %w", err)
		}
		return result, nil
	}

	return nil, fmt.Errorf("tool not found: %s", name)
}

// parseStructuredOutput parses and validates structured output
func (a *Agent) parseStructuredOutput(answer string) (interface{}, error) {
	// Clean the answer
	cleaned := regexp.MustCompile(`^.*</think>`).ReplaceAllString(answer, "")
	cleaned = regexp.MustCompile(`^.*`+"```json").ReplaceAllString(cleaned, "")
	cleaned = regexp.MustCompile("```\\n*$").ReplaceAllString(cleaned, "")

	var obj interface{}
	if err := json.Unmarshal([]byte(cleaned), &obj); err != nil {
		return nil, fmt.Errorf("the answer cannot be parsed as JSON: %v", err)
	}

	return obj, nil
}

// getExceptionDefaultValue returns the default value for exceptions
func (a *Agent) getExceptionDefaultValue() string {
	if a.Param.Outputs != nil {
		if ex, ok := a.Param.Outputs["exception_handling"].(map[string]interface{}); ok {
			if defaultVal, ok := ex["default_value"].(string); ok {
				return defaultVal
			}
		}
	}
	return ""
}

// Reset resets the agent and all its tools
// Python equivalent: def reset(self, only_output=False)
func (a *Agent) Reset(onlyOutput bool) {
	// Reset outputs
	for k := range a.Param.Outputs {
		if output, ok := a.Param.Outputs[k].(map[string]interface{}); ok {
			output["value"] = nil
		}
	}

	// Reset tools (component tools)
	for _, tool := range a.tools {
		if resetter, ok := tool.(interface{ Reset(bool) }); ok {
			resetter.Reset(onlyOutput)
		}
	}

	// Reset MCP sessions
	for _, session := range a.mcpSessions {
		session.Reset()
	}

	if onlyOutput {
		return
	}

	// Reset inputs
	for k := range a.Param.Inputs {
		if input, ok := a.Param.Inputs[k].(map[string]interface{}); ok {
			input["value"] = nil
		}
	}
	a.Param.DebugInputs = nil
}

// GetComponentName returns the component name
func (a *Agent) GetComponentName() string {
	return "Agent"
}

// Thoughts returns the current thinking status
func (a *Agent) Thoughts() string {
	totalTools := len(a.tools) + len(a.mcpSessions)
	return fmt.Sprintf("Using %d tools (%d components, %d MCP) with max %d rounds",
		totalTools, len(a.tools), len(a.mcpSessions), a.agentParam.MaxRounds)
}
