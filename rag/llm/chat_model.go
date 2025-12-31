// Copyright 2025 The InfiniFlow Authors. All Rights Reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// ...existing license header...

package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"ragflow/common"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	openai "github.com/sashabaranov/go-openai"
)

// LLMErrorCode represents error codes for LLM errors
// Python: class LLMErrorCode(StrEnum)
type LLMErrorCode string

const (
	ErrorRateLimit      LLMErrorCode = "RATE_LIMIT_EXCEEDED"
	ErrorAuthentication LLMErrorCode = "AUTH_ERROR"
	ErrorInvalidRequest LLMErrorCode = "INVALID_REQUEST"
	ErrorServer         LLMErrorCode = "SERVER_ERROR"
	ErrorTimeout        LLMErrorCode = "TIMEOUT"
	ErrorConnection     LLMErrorCode = "CONNECTION_ERROR"
	ErrorModel          LLMErrorCode = "MODEL_ERROR"
	ErrorMaxRounds      LLMErrorCode = "ERROR_MAX_ROUNDS"
	ErrorContentFilter  LLMErrorCode = "CONTENT_FILTERED"
	ErrorQuota          LLMErrorCode = "QUOTA_EXCEEDED"
	ErrorMaxRetries     LLMErrorCode = "MAX_RETRIES_EXCEEDED"
	ErrorGeneric        LLMErrorCode = "GENERIC_ERROR"
)

// ReActMode for function calling mode
// Python: class ReActMode(StrEnum)
type ReActMode string

const (
	ReActFunctionCall ReActMode = "function_call"
	ReActReact        ReActMode = "react"
)

const (
	ErrorPrefix          = "**ERROR**"
	LengthNotificationCN = "······\n由于大模型的上下文窗口大小限制，回答已经被大模型截断。"
	LengthNotificationEN = "...\nThe answer is truncated by your chosen LLM due to its limitation on context length."
)

// AllowedGenConfKeys lists allowed generation configuration keys
// Python: allowed_conf in _clean_conf
var AllowedGenConfKeys = map[string]bool{
	"temperature": true, "max_completion_tokens": true, "top_p": true,
	"stream": true, "stream_options": true, "stop": true, "n": true,
	"presence_penalty": true, "frequency_penalty": true, "functions": true,
	"function_call": true, "logit_bias": true, "user": true,
	"response_format": true, "seed": true, "tools": true, "tool_choice": true,
	"logprobs": true, "top_logprobs": true, "extra_headers": true,
}

// ToolCall represents a function call from LLM
type ToolCall struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// ToolCallSession interface for executing tool calls
type ToolCallSession interface {
	ToolCall(name string, args map[string]interface{}) (interface{}, error)
}

// ChatModel interface for chat models
// Python: class Base(ABC) in chat_model.py
type ChatModel interface {
	Chat(ctx context.Context, system string, history []map[string]interface{}, genConf map[string]interface{}) (string, int, error)
	ChatStreamly(ctx context.Context, system string, history []map[string]interface{}, genConf map[string]interface{}) (<-chan StreamChunk, error)
	ChatWithTools(ctx context.Context, system string, history []map[string]interface{}, genConf map[string]interface{}) (string, int, error)
	ChatStreamlyWithTools(ctx context.Context, system string, history []map[string]interface{}, genConf map[string]interface{}) (<-chan StreamChunk, error)
	BindTools(session ToolCallSession, tools []map[string]interface{})
	GetModelName() string
}

// StreamChunk represents a streaming response chunk
type StreamChunk struct {
	Content    string
	TokenCount int
	IsError    bool
	IsFinal    bool
}

// BaseChatModel is the base implementation using OpenAI-compatible API
// Python: class Base(ABC) in chat_model.py
type BaseChatModel struct {
	client          *openai.Client
	modelName       string
	maxRetries      int
	baseDelay       float64
	maxRounds       int
	isTools         bool
	tools           []openai.Tool
	toolCallSession ToolCallSession
	mu              sync.RWMutex
}

// NewBaseChatModel creates a new base chat model
// Python: Base.__init__ in chat_model.py
func NewBaseChatModel(apiKey, modelName, baseURL string, opts ...ChatModelOption) *BaseChatModel {
	timeout := getEnvInt("LLM_TIMEOUT_SECONDS", 600)
	maxRetries := getEnvInt("LLM_MAX_RETRIES", 5)
	baseDelay := getEnvFloat("LLM_BASE_DELAY", 2.0)

	config := openai.DefaultConfig(apiKey)
	if baseURL != "" {
		config.BaseURL = baseURL
	}
	config.HTTPClient = &http.Client{
		Timeout: time.Duration(timeout) * time.Second,
	}

	model := &BaseChatModel{
		client:     openai.NewClientWithConfig(config),
		modelName:  modelName,
		maxRetries: maxRetries,
		baseDelay:  baseDelay,
		maxRounds:  5,
		isTools:    false,
	}

	for _, opt := range opts {
		opt(model)
	}
	return model
}

type ChatModelOption func(*BaseChatModel)

func WithMaxRetries(n int) ChatModelOption {
	return func(m *BaseChatModel) { m.maxRetries = n }
}

func WithMaxRounds(n int) ChatModelOption {
	return func(m *BaseChatModel) { m.maxRounds = n }
}

// GetModelName returns the model name
func (b *BaseChatModel) GetModelName() string {
	return b.modelName
}

// getDelay returns randomized delay for retry
// Python: _get_delay
func (b *BaseChatModel) getDelay() time.Duration {
	delay := b.baseDelay * (10 + rand.Float64()*140)
	return time.Duration(delay * float64(time.Second))
}

// classifyError classifies an error into error codes
// Python: _classify_error
func (b *BaseChatModel) classifyError(err error) LLMErrorCode {
	errStr := strings.ToLower(err.Error())

	keywordsMapping := []struct {
		keywords []string
		code     LLMErrorCode
	}{
		{[]string{"quota", "capacity", "credit", "billing", "balance", "欠费"}, ErrorQuota},
		{[]string{"rate limit", "429", "tpm limit", "too many requests", "requests per minute"}, ErrorRateLimit},
		{[]string{"auth", "key", "apikey", "401", "forbidden", "permission"}, ErrorAuthentication},
		{[]string{"invalid", "bad request", "400", "format", "malformed", "parameter"}, ErrorInvalidRequest},
		{[]string{"server", "503", "502", "504", "500", "unavailable"}, ErrorServer},
		{[]string{"timeout", "timed out"}, ErrorTimeout},
		{[]string{"connect", "network", "unreachable", "dns"}, ErrorConnection},
		{[]string{"filter", "content", "policy", "blocked", "safety", "inappropriate"}, ErrorContentFilter},
		{[]string{"model", "not found", "does not exist", "not available"}, ErrorModel},
		{[]string{"max rounds"}, ErrorMaxRounds},
	}

	for _, mapping := range keywordsMapping {
		pattern := "(" + strings.Join(mapping.keywords, "|") + ")"
		if matched, _ := regexp.MatchString(pattern, errStr); matched {
			return mapping.code
		}
	}
	return ErrorGeneric
}

// cleanConf cleans generation configuration
// Python: _clean_conf
func (b *BaseChatModel) cleanConf(genConf map[string]interface{}) map[string]interface{} {
	delete(genConf, "max_tokens") // Remove max_tokens, use max_completion_tokens

	cleaned := make(map[string]interface{})
	for k, v := range genConf {
		if AllowedGenConfKeys[k] {
			cleaned[k] = v
		}
	}

	// GPT-5 models have inconsistent parameter support
	modelLower := strings.ToLower(b.modelName)
	if strings.Contains(modelLower, "gpt-5") {
		return make(map[string]interface{})
	}
	return cleaned
}

// retryableErrors returns the set of retryable error codes
// Python: _retryable_errors property
func (b *BaseChatModel) retryableErrors() map[LLMErrorCode]bool {
	return map[LLMErrorCode]bool{
		ErrorRateLimit: true,
		ErrorServer:    true,
	}
}

// shouldRetry checks if error should be retried
// Python: _should_retry
func (b *BaseChatModel) shouldRetry(code LLMErrorCode) bool {
	return b.retryableErrors()[code]
}

// handleException handles exceptions with retry logic
// Python: _exceptions
func (b *BaseChatModel) handleException(err error, attempt int) (string, bool) {
	common.Errorf("[ChatModel] Error: %v", err)
	errorCode := b.classifyError(err)

	if attempt == b.maxRetries {
		errorCode = ErrorMaxRetries
	}

	if b.shouldRetry(errorCode) {
		delay := b.getDelay()
		common.Warnf("[ChatModel] Error: %s. Retrying in %.2fs... (Attempt %d/%d)",
			errorCode, delay.Seconds(), attempt+1, b.maxRetries)
		time.Sleep(delay)
		return "", false // Continue retrying
	}

	msg := fmt.Sprintf("%s: %s - %v", ErrorPrefix, errorCode, err)
	common.Errorf("[ChatModel] Giving up: %s", msg)
	return msg, true // Stop retrying
}

// lengthStop adds length notification
// Python: _length_stop
func (b *BaseChatModel) lengthStop(ans string) string {
	if isChinese(ans) {
		return ans + LengthNotificationCN
	}
	return ans + LengthNotificationEN
}

// BindTools binds tools for function calling
// Python: bind_tools
func (b *BaseChatModel) BindTools(session ToolCallSession, tools []map[string]interface{}) {
	if session == nil || len(tools) == 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()

	b.isTools = true
	b.toolCallSession = session
	b.tools = convertToOpenAITools(tools)
}

// verboseToolUse formats tool call for output
// Python: _verbose_tool_use
func (b *BaseChatModel) verboseToolUse(name string, args interface{}, result interface{}) string {
	data := map[string]interface{}{
		"name":   name,
		"args":   args,
		"result": result,
	}
	jsonBytes, _ := json.Marshal(data)
	return "<tool_call>" + string(jsonBytes) + "</tool_call>"
}

// buildMessages constructs OpenAI messages from history
func (b *BaseChatModel) buildMessages(system string, history []map[string]interface{}) []openai.ChatCompletionMessage {
	messages := make([]openai.ChatCompletionMessage, 0, len(history)+1)

	// Add system message if not already present
	if system != "" {
		hasSystem := len(history) > 0 && history[0]["role"] == "system"
		if !hasSystem {
			messages = append(messages, openai.ChatCompletionMessage{
				Role:    "system",
				Content: system,
			})
		}
	}

	for _, msg := range history {
		role, _ := msg["role"].(string)
		content, _ := msg["content"].(string)
		messages = append(messages, openai.ChatCompletionMessage{
			Role:    role,
			Content: content,
		})
	}
	return messages
}

// applyGenConf applies generation config to request
func (b *BaseChatModel) applyGenConf(req *openai.ChatCompletionRequest, genConf map[string]interface{}) {
	if temp, ok := genConf["temperature"].(float64); ok {
		req.Temperature = float32(temp)
	}
	if topP, ok := genConf["top_p"].(float64); ok {
		req.TopP = float32(topP)
	}
	if maxTokens, ok := genConf["max_completion_tokens"].(int); ok {
		req.MaxTokens = maxTokens
	}
	if presencePenalty, ok := genConf["presence_penalty"].(float64); ok {
		req.PresencePenalty = float32(presencePenalty)
	}
	if frequencyPenalty, ok := genConf["frequency_penalty"].(float64); ok {
		req.FrequencyPenalty = float32(frequencyPenalty)
	}
	if stop, ok := genConf["stop"].([]string); ok {
		req.Stop = stop
	}
}

// Chat sends a chat request with retry
// Python: async_chat
func (b *BaseChatModel) Chat(ctx context.Context, system string, history []map[string]interface{}, genConf map[string]interface{}) (string, int, error) {
	genConf = b.cleanConf(genConf)
	messages := b.buildMessages(system, history)

	req := openai.ChatCompletionRequest{
		Model:    b.modelName,
		Messages: messages,
	}
	b.applyGenConf(&req, genConf)

	common.Debugf("[ChatModel.Chat] model=%s, messages=%s", b.modelName, formatMessagesForLog(messages))

	for attempt := 0; attempt <= b.maxRetries; attempt++ {
		resp, err := b.client.CreateChatCompletion(ctx, req)
		if err != nil {
			errMsg, shouldStop := b.handleException(err, attempt)
			if shouldStop {
				return errMsg, 0, nil // Return error as message per Python behavior
			}
			continue
		}

		if len(resp.Choices) == 0 || resp.Choices[0].Message.Content == "" {
			return "", 0, nil
		}

		ans := strings.TrimSpace(resp.Choices[0].Message.Content)
		if resp.Choices[0].FinishReason == "length" {
			ans = b.lengthStop(ans)
		}
		return ans, resp.Usage.TotalTokens, nil
	}

	return "", 0, fmt.Errorf("shouldn't be here")
}

// ChatStreamly sends a streaming chat request
// Python: async_chat_streamly
func (b *BaseChatModel) ChatStreamly(ctx context.Context, system string, history []map[string]interface{}, genConf map[string]interface{}) (<-chan StreamChunk, error) {
	genConf = b.cleanConf(genConf)
	messages := b.buildMessages(system, history)
	common.Debugf("[ChatModel.ChatStreamly] model=%s, messages=%s", b.modelName, formatMessagesForLog(messages))
	req := openai.ChatCompletionRequest{
		Model:    b.modelName,
		Messages: messages,
		Stream:   true,
	}
	b.applyGenConf(&req, genConf)

	ch := make(chan StreamChunk, 100)

	go func() {
		defer close(ch)
		totalTokens := 0

		for attempt := 0; attempt <= b.maxRetries; attempt++ {
			stream, err := b.client.CreateChatCompletionStream(ctx, req)
			if err != nil {
				errMsg, shouldStop := b.handleException(err, attempt)
				if shouldStop {
					ch <- StreamChunk{Content: errMsg, IsError: true}
					ch <- StreamChunk{TokenCount: totalTokens, IsFinal: true}
					return
				}
				continue
			}

			reasoningStart := false
			for {
				resp, err := stream.Recv()
				if err == io.EOF {
					break
				}
				if err != nil {
					errMsg, shouldStop := b.handleException(err, attempt)
					if shouldStop {
						ch <- StreamChunk{Content: errMsg, IsError: true}
						ch <- StreamChunk{TokenCount: totalTokens, IsFinal: true}
						return
					}
					break
				}

				if len(resp.Choices) == 0 {
					continue
				}

				delta := resp.Choices[0].Delta
				content := delta.Content

				// Handle reasoning content (for models like QWQ)
				// Python: reasoning_content handling
				if content == "" {
					content = ""
				}

				// Track tokens
				totalTokens += estimateTokens(content)

				// Check for length finish reason
				if resp.Choices[0].FinishReason == "length" {
					if isChinese(content) {
						content += LengthNotificationCN
					} else {
						content += LengthNotificationEN
					}
				}

				if content != "" || !reasoningStart {
					ch <- StreamChunk{Content: content}
				}
			}
			stream.Close()

			// Successfully completed
			ch <- StreamChunk{TokenCount: totalTokens, IsFinal: true}
			return
		}
	}()

	return ch, nil
}

// ChatWithTools sends a chat request with tool calling support
// Python: async_chat_with_tools
func (b *BaseChatModel) ChatWithTools(ctx context.Context, system string, history []map[string]interface{}, genConf map[string]interface{}) (string, int, error) {
	if !b.isTools || len(b.tools) == 0 {
		return b.Chat(ctx, system, history, genConf)
	}

	genConf = b.cleanConf(genConf)
	messages := b.buildMessages(system, history)

	ans := ""
	tkCount := 0
	hist := make([]openai.ChatCompletionMessage, len(messages))
	copy(hist, messages)

	for attempt := 0; attempt <= b.maxRetries; attempt++ {
		common.Debugf("[ChatModel.ChatWithTools] model=%s, messages=%s, tools=%s", b.modelName, formatMessagesForLog(messages), formatToolsForLog(b.tools))
		messages = make([]openai.ChatCompletionMessage, len(hist))
		copy(messages, hist)

		for round := 0; round <= b.maxRounds; round++ {
			req := openai.ChatCompletionRequest{
				Model:      b.modelName,
				Messages:   messages,
				Tools:      b.tools,
				ToolChoice: "auto",
			}
			b.applyGenConf(&req, genConf)

			resp, err := b.client.CreateChatCompletion(ctx, req)
			if err != nil {
				errMsg, shouldStop := b.handleException(err, attempt)
				if shouldStop {
					return errMsg, tkCount, nil
				}
				break // retry outer loop
			}

			tkCount += resp.Usage.TotalTokens

			if len(resp.Choices) == 0 {
				return "", tkCount, fmt.Errorf("response structure error")
			}

			message := resp.Choices[0].Message

			// No tool calls - return the response
			if len(message.ToolCalls) == 0 {
				ans += message.Content
				if resp.Choices[0].FinishReason == "length" {
					ans = b.lengthStop(ans)
				}
				return ans, tkCount, nil
			}

			// Process tool calls
			for _, toolCall := range message.ToolCalls {
				name := toolCall.Function.Name
				var args map[string]interface{}
				if err := json.Unmarshal([]byte(toolCall.Function.Arguments), &args); err != nil {
					args = map[string]interface{}{}
				}

				toolResp, err := b.toolCallSession.ToolCall(name, args)
				if err != nil {
					messages = append(messages, openai.ChatCompletionMessage{
						Role:       "tool",
						ToolCallID: toolCall.ID,
						Content:    fmt.Sprintf("Tool call error: %v", err),
					})
					ans += b.verboseToolUse(name, args, err.Error())
				} else {
					// Append assistant message with tool call
					messages = append(messages, openai.ChatCompletionMessage{
						Role:      "assistant",
						ToolCalls: []openai.ToolCall{toolCall},
					})
					// Append tool response
					toolRespStr, _ := json.Marshal(toolResp)
					messages = append(messages, openai.ChatCompletionMessage{
						Role:       "tool",
						ToolCallID: toolCall.ID,
						Content:    string(toolRespStr),
					})
					ans += b.verboseToolUse(name, args, toolResp)
				}
			}
		}

		// Exceeded max rounds
		common.Warnf("[ChatModel] Exceeded max rounds: %d", b.maxRounds)
		messages = append(messages, openai.ChatCompletionMessage{
			Role:    "user",
			Content: fmt.Sprintf("Exceed max rounds: %d", b.maxRounds),
		})

		finalAns, finalTokens, _ := b.Chat(ctx, "", historyFromMessages(messages), genConf)
		ans += finalAns
		tkCount += finalTokens
		return ans, tkCount, nil
	}

	return "", 0, fmt.Errorf("shouldn't be here")
}

// ChatStreamlyWithTools sends streaming chat with tool calling
// Python: async_chat_streamly_with_tools
func (b *BaseChatModel) ChatStreamlyWithTools(ctx context.Context, system string, history []map[string]interface{}, genConf map[string]interface{}) (<-chan StreamChunk, error) {
	if !b.isTools || len(b.tools) == 0 {
		return b.ChatStreamly(ctx, system, history, genConf)
	}

	ch := make(chan StreamChunk, 100)
	go func() {
		defer close(ch)
		b.chatStreamlyWithToolsLoop(ctx, system, history, genConf, ch)
	}()
	return ch, nil
}

// chatStreamlyWithToolsLoop implements the streaming ReAct loop with tools
// Python: async_chat_streamly_with_tools inner loop
func (b *BaseChatModel) chatStreamlyWithToolsLoop(ctx context.Context, system string, history []map[string]interface{}, genConf map[string]interface{}, ch chan<- StreamChunk) {
	genConf = b.cleanConf(genConf)
	messages := b.buildMessages(system, history)
	totalTokens := 0

	// ReAct loop for tool calling
	for round := 0; round <= b.maxRounds; round++ {
		common.Debugf("[ChatModel.ChatStreamlyWithTools] model=%s, messages=%s, tools=%s", b.modelName, formatMessagesForLog(messages), formatToolsForLog(b.tools))
		// Create streaming request with tools
		req := openai.ChatCompletionRequest{
			Model:    b.modelName,
			Messages: messages,
			Stream:   true,
			Tools:    b.tools,
		}
		b.applyGenConf(&req, genConf)

		stream, err := b.client.CreateChatCompletionStream(ctx, req)
		if err != nil {
			ch <- StreamChunk{Content: fmt.Sprintf("**ERROR**: %v", err), IsError: true}
			ch <- StreamChunk{TokenCount: totalTokens, IsFinal: true}
			return
		}

		// Collect streaming response and tool calls
		finalToolCalls := make(map[int]*openai.ToolCall)
		answer := ""

		for {
			resp, err := stream.Recv()
			if err == io.EOF {
				break
			}
			if err != nil {
				ch <- StreamChunk{Content: fmt.Sprintf("**ERROR**: %v", err), IsError: true}
				ch <- StreamChunk{TokenCount: totalTokens, IsFinal: true}
				return
			}

			if len(resp.Choices) == 0 {
				continue
			}

			delta := resp.Choices[0].Delta

			// Handle tool calls in streaming
			if len(delta.ToolCalls) > 0 {
				for _, tc := range delta.ToolCalls {
					idx := *tc.Index
					if _, exists := finalToolCalls[idx]; !exists {
						finalToolCalls[idx] = &openai.ToolCall{
							ID:   tc.ID,
							Type: tc.Type,
							Function: openai.FunctionCall{
								Name:      tc.Function.Name,
								Arguments: tc.Function.Arguments,
							},
						}
					} else {
						// Append arguments
						finalToolCalls[idx].Function.Arguments += tc.Function.Arguments
					}
				}
				continue
			}

			// Handle content
			if delta.Content != "" && len(finalToolCalls) == 0 {
				answer += delta.Content
				ch <- StreamChunk{Content: delta.Content}
				totalTokens += NumTokensFromString(delta.Content)
			}

			// Check finish reason
			if resp.Choices[0].FinishReason == "length" {
				ch <- StreamChunk{Content: "\n[Output truncated due to length limit]"}
			}
		}
		stream.Close()

		// If we got content without tool calls, we're done
		if answer != "" && len(finalToolCalls) == 0 {
			ch <- StreamChunk{TokenCount: totalTokens, IsFinal: true}
			return
		}

		// No tool calls and no answer - something wrong
		if len(finalToolCalls) == 0 {
			ch <- StreamChunk{TokenCount: totalTokens, IsFinal: true}
			return
		}

		// Execute tool calls
		for _, toolCall := range finalToolCalls {
			name := toolCall.Function.Name
			argsStr := toolCall.Function.Arguments

			// Parse arguments
			var args map[string]interface{}
			if err := json.Unmarshal([]byte(argsStr), &args); err != nil {
				args = map[string]interface{}{}
			}

			// Notify about tool call - randomly select message
			if name != "check_mobile" {
				waitMessages := []string{"请稍后。", "请稍等。"}
				ch <- StreamChunk{Content: waitMessages[rand.Intn(len(waitMessages))]}
			}

			// Execute tool via session
			var toolResponse interface{}
			var toolErr error
			if b.toolCallSession != nil {
				toolResponse, toolErr = b.toolCallSession.ToolCall(name, args)
			} else {
				common.Errorf("no tool call session configured")
				toolErr = fmt.Errorf("no tool call session configured")
			}

			if toolErr != nil {
				common.Errorf("tool call error: %v", toolErr)
				ch <- StreamChunk{Content: "处理失败，请重试"}
				return
				/*ch <- StreamChunk{Content: b.verboseToolUse(name, args,
				toolErr.Error())}
				// Append error to history
				messages = append(messages, openai.ChatCompletionMessage{
					Role:      "assistant",
					ToolCalls: []openai.ToolCall{*toolCall},
				})
				messages = append(messages, openai.ChatCompletionMessage{
					Role:       "tool",
					ToolCallID: toolCall.ID,
					Content:    fmt.Sprintf("Tool call error: %v", toolErr),
				})*/
			} else {
				//ch <- StreamChunk{Content: b.verboseToolUse(name, args, toolResponse)}
				// Append tool result to history
				toolResultStr := fmt.Sprintf("%v", toolResponse)
				messages = append(messages, openai.ChatCompletionMessage{
					Role:      "assistant",
					ToolCalls: []openai.ToolCall{*toolCall},
				})
				messages = append(messages, openai.ChatCompletionMessage{
					Role:       "tool",
					ToolCallID: toolCall.ID,
					Content:    toolResultStr,
				})
			}
		}
	}

	// Exceeded max rounds
	common.Warnf("Exceeded max rounds: %d", b.maxRounds)
	//ch <- StreamChunk{Content: fmt.Sprintf("\n[Exceeded max rounds: %d]", b.maxRounds)}
	ch <- StreamChunk{Content: "系统处理失败，请重试。"}
	ch <- StreamChunk{TokenCount: totalTokens, IsFinal: true}
}

// =============================================================================
// Factory-specific Chat Models
// =============================================================================

// GptTurboChat is OpenAI GPT implementation
// Python: class GptTurbo(Base)
type GptTurboChat struct {
	*BaseChatModel
}

func NewGptTurboChat(key, modelName, baseURL string) *GptTurboChat {
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	if modelName == "" {
		modelName = "gpt-3.5-turbo"
	}
	return &GptTurboChat{NewBaseChatModel(key, modelName, baseURL)}
}

// AzureChat is Azure OpenAI implementation
// Python: class AzureChat(Base)
type AzureChat struct {
	*BaseChatModel
}

func NewAzureChat(key, modelName, baseURL string) *AzureChat {
	// Parse key as JSON for api_key and api_version
	var keyData map[string]string
	if err := json.Unmarshal([]byte(key), &keyData); err == nil {
		key = keyData["api_key"]
	}
	return &AzureChat{NewBaseChatModel(key, modelName, baseURL)}
}

// VolcEngineChat for VolcEngine
// Python: class VolcEngineChat(Base)
type VolcEngineChat struct {
	*BaseChatModel
}

func NewVolcEngineChat(key, modelName, baseURL string) *VolcEngineChat {
	if baseURL == "" {
		baseURL = "https://ark.cn-beijing.volces.com/api/v3"
	}
	var keyData map[string]string
	if err := json.Unmarshal([]byte(key), &keyData); err == nil {
		key = keyData["ark_api_key"]
		modelName = keyData["ep_id"] + keyData["endpoint_id"]
	}
	return &VolcEngineChat{NewBaseChatModel(key, modelName, baseURL)}
}

// OpenAIAPIChat for VLLM and OpenAI-API-Compatible
// Python: class OpenAI_APIChat(Base)
type OpenAIAPIChat struct {
	*BaseChatModel
}

func NewOpenAIAPIChat(key, modelName, baseURL string) *OpenAIAPIChat {
	if baseURL == "" {
		panic("url cannot be None")
	}
	modelName = strings.Split(modelName, "___")[0]
	return &OpenAIAPIChat{NewBaseChatModel(key, modelName, baseURL)}
}

// =============================================================================
// Factory Functions
// =============================================================================

// CreateChatModel creates a chat model based on factory name
// Python: ChatModel[factory_name]
func CreateChatModel(factory, apiKey, modelName, baseURL string) ChatModel {
	if baseURL == "" {
		baseURL = getDefaultChatBaseURL(factory)
	}

	common.Debugf("[CreateChatModel] factory=%s, model=%s, base=%s", factory, modelName, baseURL)

	switch factory {
	case "OpenAI":
		return NewGptTurboChat(apiKey, modelName, baseURL)
	case "Azure-OpenAI":
		return NewAzureChat(apiKey, modelName, baseURL)
	case "VolcEngine":
		return NewVolcEngineChat(apiKey, modelName, baseURL)
	case "VLLM", "OpenAI-API-Compatible":
		return NewOpenAIAPIChat(apiKey, modelName, baseURL)
	default:
		// Default to base model with OpenAI-compatible API
		return NewBaseChatModel(apiKey, modelName, baseURL)
	}
}

// getDefaultChatBaseURL returns default base URL for a factory
// Python: FACTORY_DEFAULT_BASE_URL
func getDefaultChatBaseURL(factory string) string {
	defaults := map[string]string{
		"Tongyi-Qianwen": "https://dashscope.aliyuncs.com/compatible-mode/v1",
		"Dashscope":      "https://dashscope.aliyuncs.com/compatible-mode/v1",
		"Moonshot":       "https://api.moonshot.cn/v1",
		"DeepSeek":       "https://api.deepseek.com/v1",
		"SILICONFLOW":    "https://api.siliconflow.cn/v1",
		"OpenRouter":     "https://openrouter.ai/api/v1",
		"ZHIPU-AI":       "https://open.bigmodel.cn/api/paas/v4",
		"OpenAI":         "https://api.openai.com/v1",
		"Ollama":         "http://localhost:11434/v1",
		"LongCat":        "https://api.longcat.chat/openai",
		"StepFun":        "https://api.stepfun.com/v1",
		"CometAPI":       "https://api.cometapi.com/v1",
		"PPIO":           "https://api.ppinfra.com/v3/openai",
		"PerfXCloud":     "https://cloud.perfxlab.cn/v1",
		"Upstage":        "https://api.upstage.ai/v1/solar",
		"NovitaAI":       "https://api.novita.ai/v3/openai",
		"01.AI":          "https://api.lingyiwanwu.com/v1",
		"GiteeAI":        "https://ai.gitee.com/v1/",
		"302.AI":         "https://api.302.ai/v1",
		"Anthropic":      "https://api.anthropic.com/",
		"Jiekou.AI":      "https://api.jiekou.ai/openai",
		"MiniMax":        "https://api.minimaxi.com/v1",
		"DeerAPI":        "https://api.deerapi.com/v1",
	}
	return defaults[factory]
}

// =============================================================================
// Helper Functions
// =============================================================================

func getEnvInt(key string, defaultVal int) int {
	if val := os.Getenv(key); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return defaultVal
}

func getEnvFloat(key string, defaultVal float64) float64 {
	if val := os.Getenv(key); val != "" {
		if f, err := strconv.ParseFloat(val, 64); err == nil {
			return f
		}
	}
	return defaultVal
}

func isChinese(text string) bool {
	for _, r := range text {
		if r >= 0x4e00 && r <= 0x9fff {
			return true
		}
	}
	return false
}

func estimateTokens(text string) int {
	// Rough estimate: ~4 chars per token
	return len(text) / 4
}

func convertToOpenAITools(tools []map[string]interface{}) []openai.Tool {
	result := make([]openai.Tool, 0, len(tools))
	for _, t := range tools {
		toolBytes, _ := json.Marshal(t)
		var tool openai.Tool
		json.Unmarshal(toolBytes, &tool)
		result = append(result, tool)
	}
	return result
}

func historyFromMessages(messages []openai.ChatCompletionMessage) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(messages))
	for _, msg := range messages {
		result = append(result, map[string]interface{}{
			"role":    msg.Role,
			"content": msg.Content,
		})
	}
	return result
}

// formatToolsForLog formats tools for readable logging output
func formatToolsForLog(tools []openai.Tool) string {
	if len(tools) == 0 {
		return "[]"
	}
	var toolInfos []string
	for _, t := range tools {
		if t.Function != nil {
			// Include name, description and parameters
			info := fmt.Sprintf("{name: %s", t.Function.Name)
			if t.Function.Description != "" {
				desc := t.Function.Description
				if len(desc) > 50 {
					desc = desc[:50] + "..."
				}
				info += fmt.Sprintf(", desc: %s", desc)
			}
			if t.Function.Parameters != nil {
				if params, err := json.Marshal(t.Function.Parameters); err == nil {
					paramsStr := string(params)
					if len(paramsStr) > 200 {
						paramsStr = paramsStr[:200] + "..."
					}
					info += fmt.Sprintf(", params: %s", paramsStr)
				}
			}
			info += "}"
			toolInfos = append(toolInfos, info)
		}
	}
	return "[" + strings.Join(toolInfos, ", ") + "]"
}

// formatMessagesForLog formats messages for logging output (full content, newlines replaced)
func formatMessagesForLog(messages []openai.ChatCompletionMessage) string {
	jsonBytes, _ := json.Marshal(messages)
	return string(jsonBytes)
}

// =============================================================================
// Rerank Model (Placeholder)
// =============================================================================

type RerankModel interface {
	Similarity(query string, texts []string) ([]float64, int, error)
}

func CreateRerankModel(factory, apiKey, modelName, baseURL string) RerankModel {
	common.Debugf("[CreateRerankModel] factory=%s, model=%s (not fully implemented)", factory, modelName)
	return nil
}
