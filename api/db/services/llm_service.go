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

package services

import (
	"context"
	"fmt"
	"log"
	"ragflow/api/db"
	"ragflow/rag/llm"
	"strings"
)

// LLMType constants
const (
	LLMTypeChat        = "chat"
	LLMTypeEmbedding   = "embedding"
	LLMTypeRerank      = "rerank"
	LLMTypeSpeech2Text = "speech2text"
	LLMTypeImage2Text  = "image2text"
	LLMTypeTTS         = "tts"
)

// LLMBundle wraps an LLM for various operations
// Python: LLMBundle(LLM4Tenant) in llm_service.py
type LLMBundle struct {
	TenantID      string
	LLMType       string
	LLMID         string // llm_name
	LLMFactory    string // llm_factory (e.g. "OpenAI", "Ollama")
	APIKey        string
	APIBase       string
	MaxRetries    int
	RetryInterval float64
	MaxRounds     int
	MaxLength     int
	Lang          string
	IsTools       bool

	// Model instances - Python: self.mdl in LLM4Tenant
	embeddingModel llm.EmbeddingModel
	chatModel      llm.ChatModel // Python: TenantLLMService.model_instance for CHAT type
}

// NewLLMBundle creates a new LLMBundle
// Python: LLM4Tenant.__init__ in tenant_llm_service.py
func NewLLMBundle(tenantID, llmType, llmID string, options ...func(*LLMBundle)) *LLMBundle {
	bundle := &LLMBundle{
		TenantID:      tenantID,
		LLMType:       llmType,
		LLMID:         llmID,
		MaxRetries:    3,
		RetryInterval: 1.0,
		MaxRounds:     5,
		MaxLength:     8192,
		Lang:          "Chinese",
	}

	for _, opt := range options {
		opt(bundle)
	}

	// Load LLM config from database (Python: TenantLLMService.get_model_config)
	bundle.loadConfig()

	return bundle
}

// loadConfig loads configuration from database
// Python: TenantLLMService.get_model_config in tenant_llm_service.py
func (b *LLMBundle) loadConfig() {
	// Python: split_model_name_and_factory
	// Format: model_name@factory_name (e.g., "text-embedding-v3@Tongyi-Qianwen")
	modelName, factoryName := splitModelNameAndFactory(b.LLMID)

	// Try to get LLM config from tenant_llm table
	var tenantLLM db.TenantLLM
	query := db.GetDB().DB().Where("tenant_id = ?", b.TenantID)

	// Search by llm_name (model name part)
	if modelName != "" {
		query = query.Where("llm_name = ?", modelName)
		// If factory is specified, also filter by it
		if factoryName != "" {
			query = query.Where("llm_factory = ?", factoryName)
		}
	} else {
		// Otherwise, search by model_type
		query = query.Where("model_type = ?", b.LLMType)
	}

	result := query.First(&tenantLLM)
	if result.Error == nil {
		b.LLMFactory = tenantLLM.LLMFactory
		b.APIKey = tenantLLM.APIKey
		b.APIBase = tenantLLM.APIBase
		b.LLMID = tenantLLM.LLMName // Use the actual model name from DB
		if tenantLLM.MaxTokens > 0 {
			b.MaxLength = tenantLLM.MaxTokens
		}
		log.Printf("Loaded LLM config for %s/%s: factory=%s, model=%s", b.LLMType, b.LLMID, b.LLMFactory, b.LLMID)
	} else {
		// Retry without factory filter (for some cases fid mismatch)
		if factoryName != "" && modelName != "" {
			result = db.GetDB().DB().Where("tenant_id = ? AND llm_name = ?", b.TenantID, modelName).First(&tenantLLM)
			if result.Error == nil {
				b.LLMFactory = tenantLLM.LLMFactory
				b.APIKey = tenantLLM.APIKey
				b.APIBase = tenantLLM.APIBase
				b.LLMID = tenantLLM.LLMName
				if tenantLLM.MaxTokens > 0 {
					b.MaxLength = tenantLLM.MaxTokens
				}
				log.Printf("Loaded LLM config (retry) for %s/%s: factory=%s", b.LLMType, b.LLMID, b.LLMFactory)
				return
			}
		}
		log.Printf("Warning: Could not load LLM config for tenant=%s, type=%s, name=%s@%s: %v",
			b.TenantID, b.LLMType, modelName, factoryName, result.Error)
	}
}

// splitModelNameAndFactory splits "model_name@factory_name" format
// Python: TenantLLMService.split_model_name_and_factory
func splitModelNameAndFactory(modelName string) (string, string) {
	if modelName == "" {
		return "", ""
	}

	arr := strings.Split(modelName, "@")
	if len(arr) < 2 {
		// No @ separator, return as-is
		return modelName, ""
	}
	if len(arr) > 2 {
		// Multiple @ separators: join all but last as model name, last as factory
		return strings.Join(arr[0:len(arr)-1], "@"), arr[len(arr)-1]
	}

	// Format: model_name@factory_name
	return arr[0], arr[1]
}

// WithMaxRetries sets the max retries option
func WithMaxRetries(n int) func(*LLMBundle) {
	return func(b *LLMBundle) {
		b.MaxRetries = n
	}
}

// WithRetryInterval sets the retry interval option
func WithRetryInterval(interval float64) func(*LLMBundle) {
	return func(b *LLMBundle) {
		b.RetryInterval = interval
	}
}

// WithMaxRounds sets the max rounds option
func WithMaxRounds(n int) func(*LLMBundle) {
	return func(b *LLMBundle) {
		b.MaxRounds = n
	}
}

// Chat sends a chat request to the LLM
// Python: LLMBundle.chat -> async_chat in llm_service.py
func (b *LLMBundle) Chat(ctx context.Context, messages []map[string]interface{}, options map[string]interface{}) (string, error) {
	if b.LLMType != LLMTypeChat {
		return "", fmt.Errorf("LLMBundle is not configured for chat")
	}

	// Initialize chat model if needed (Python: self.mdl)
	if b.chatModel == nil {
		if err := b.initChatModel(); err != nil {
			return "", err
		}
	}

	// Extract system prompt and history from messages
	// Python: message format: [{"role": "system", "content": ...}, {"role": "user", "content": ...}]
	system := ""
	history := make([]map[string]interface{}, 0)
	for _, msg := range messages {
		if role, ok := msg["role"].(string); ok && role == "system" {
			if content, ok := msg["content"].(string); ok {
				system = content
			}
		} else {
			history = append(history, msg)
		}
	}

	// Call the chat model (Python: self.mdl.async_chat)
	answer, tokens, err := b.chatModel.Chat(ctx, system, history, options)
	if err != nil {
		return "", err
	}

	// Update token usage
	if tokens > 0 {
		IncreaseUsage(b.TenantID, b.LLMType, tokens, b.LLMID)
	}

	return answer, nil
}

// ChatStream sends a streaming chat request to the LLM
// Python: LLMBundle.chat_streamly -> async_chat_streamly in llm_service.py
func (b *LLMBundle) ChatStream(ctx context.Context, messages []map[string]interface{}, options map[string]interface{}) (<-chan string, error) {
	if b.LLMType != LLMTypeChat {
		return nil, fmt.Errorf("LLMBundle is not configured for chat")
	}

	// Initialize chat model if needed
	if b.chatModel == nil {
		if err := b.initChatModel(); err != nil {
			return nil, err
		}
	}

	// Extract system prompt and history
	system := ""
	history := make([]map[string]interface{}, 0)
	for _, msg := range messages {
		if role, ok := msg["role"].(string); ok && role == "system" {
			if content, ok := msg["content"].(string); ok {
				system = content
			}
		} else {
			history = append(history, msg)
		}
	}

	// Call the chat model stream (Python: self.mdl.async_chat_streamly)
	streamCh, err := b.chatModel.ChatStreamly(ctx, system, history, options)
	if err != nil {
		return nil, err
	}

	// Convert StreamChunk channel to string channel
	resultCh := make(chan string, 100)
	go func() {
		defer close(resultCh)
		totalTokens := 0
		for chunk := range streamCh {
			if chunk.IsFinal {
				totalTokens = chunk.TokenCount
				break
			}
			if chunk.Content != "" {
				resultCh <- chunk.Content
			}
		}
		// Update token usage
		if totalTokens > 0 {
			IncreaseUsage(b.TenantID, b.LLMType, totalTokens, b.LLMID)
		}
	}()

	return resultCh, nil
}

// ChatStreamWithTools sends a streaming chat request with tool calling support
// Python: LLMBundle.chat_streamly with tools in llm_service.py
func (b *LLMBundle) ChatStreamWithTools(ctx context.Context, messages []map[string]interface{}, tools []map[string]interface{}, options map[string]interface{}) (<-chan string, error) {
	if b.LLMType != LLMTypeChat {
		return nil, fmt.Errorf("LLMBundle is not configured for chat")
	}

	// Initialize chat model if needed
	if b.chatModel == nil {
		if err := b.initChatModel(); err != nil {
			return nil, err
		}
	}

	// Extract system prompt and history
	system := ""
	history := make([]map[string]interface{}, 0)
	for _, msg := range messages {
		if role, ok := msg["role"].(string); ok && role == "system" {
			if content, ok := msg["content"].(string); ok {
				system = content
			}
		} else {
			history = append(history, msg)
		}
	}

	// Merge tools into options if provided
	if options == nil {
		options = make(map[string]interface{})
	}
	if len(tools) > 0 {
		options["tools"] = tools
	}

	// Call the chat model stream with tools (Python: self.mdl.async_chat_streamly with tools)
	streamCh, err := b.chatModel.ChatStreamlyWithTools(ctx, system, history, options)
	if err != nil {
		return nil, err
	}

	// Convert StreamChunk channel to string channel
	resultCh := make(chan string, 100)
	go func() {
		defer close(resultCh)
		//totalTokens := 0
		for chunk := range streamCh {
			if chunk.IsFinal {
				//totalTokens = chunk.TokenCount
				break
			}
			if chunk.Content != "" {
				resultCh <- chunk.Content
			}
			// Note: Tool calls are returned in chunk.Content as JSON when using tool calling
		}
		// Update token usage
		/*if totalTokens > 0 {
			IncreaseUsage(b.TenantID, b.LLMType, totalTokens, b.LLMID)
		}*/
	}()

	return resultCh, nil
}

// ChatWithTools sends a chat request with tool calling support (non-streaming)
// Python: LLMBundle.chat with tools
func (b *LLMBundle) ChatWithTools(ctx context.Context, messages []map[string]interface{}, tools []map[string]interface{}, options map[string]interface{}) (string, error) {
	if b.LLMType != LLMTypeChat {
		return "", fmt.Errorf("LLMBundle is not configured for chat")
	}

	// Initialize chat model if needed
	if b.chatModel == nil {
		if err := b.initChatModel(); err != nil {
			return "", err
		}
	}

	// Extract system prompt and history
	system := ""
	history := make([]map[string]interface{}, 0)
	for _, msg := range messages {
		if role, ok := msg["role"].(string); ok && role == "system" {
			if content, ok := msg["content"].(string); ok {
				system = content
			}
		} else {
			history = append(history, msg)
		}
	}

	// Merge tools into options if provided
	if options == nil {
		options = make(map[string]interface{})
	}
	if len(tools) > 0 {
		options["tools"] = tools
	}

	// Call the chat model with tools
	answer, tokens, err := b.chatModel.ChatWithTools(ctx, system, history, options)
	if err != nil {
		return "", err
	}

	// Update token usage
	if tokens > 0 {
		IncreaseUsage(b.TenantID, b.LLMType, tokens, b.LLMID)
	}

	return answer, nil
}

// initChatModel initializes the chat model instance
// Python: TenantLLMService.model_instance for CHAT type
func (b *LLMBundle) initChatModel() error {
	if b.APIKey == "" {
		return fmt.Errorf("API key not configured for LLM %s", b.LLMID)
	}

	b.chatModel = llm.CreateChatModel(b.LLMFactory, b.APIKey, b.LLMID, b.APIBase)
	log.Printf("Initialized chat model: factory=%s, model=%s", b.LLMFactory, b.LLMID)
	return nil
}

// BindTools binds tool definitions and session to the chat model
// Python: chat_mdl.bind_tools(mcp_sessions, self.tool_meta)
func (b *LLMBundle) BindTools(session llm.ToolCallSession, tools []map[string]interface{}) error {
	if b.LLMType != LLMTypeChat {
		return fmt.Errorf("LLMBundle is not configured for chat")
	}

	// Initialize chat model if needed
	if b.chatModel == nil {
		if err := b.initChatModel(); err != nil {
			return err
		}
	}

	b.chatModel.BindTools(session, tools)
	return nil
}

// Embed generates embeddings for text
// Python: LLMBundle.encode in llm_service.py
func (b *LLMBundle) Embed(ctx context.Context, texts []string) ([][]float64, error) {
	if b.LLMType != LLMTypeEmbedding {
		return nil, fmt.Errorf("LLMBundle is not configured for embedding")
	}

	if len(texts) == 0 {
		return [][]float64{}, nil
	}

	// Ensure embedding model is initialized
	if b.embeddingModel == nil {
		if err := b.initEmbeddingModel(); err != nil {
			return nil, fmt.Errorf("failed to init embedding model: %v", err)
		}
	}

	// Python: Truncate texts that exceed max_length
	safeTexts := make([]string, len(texts))
	for i, text := range texts {
		tokenSize := llm.NumTokensFromString(text)
		if tokenSize > b.MaxLength {
			// Truncate to 95% of max length
			targetLen := int(float64(b.MaxLength) * 0.95)
			safeTexts[i] = llm.Truncate(text, targetLen)
		} else {
			safeTexts[i] = text
		}
	}

	// Call actual embedding model
	embeddings32, usedTokens, err := b.embeddingModel.Encode(safeTexts)
	if err != nil {
		return nil, fmt.Errorf("embedding encode error: %v", err)
	}

	// Convert float32 to float64
	embeddings := make([][]float64, len(embeddings32))
	for i, emb := range embeddings32 {
		embeddings[i] = make([]float64, len(emb))
		for j, v := range emb {
			embeddings[i][j] = float64(v)
		}
	}

	// Python: TenantLLMService.increase_usage
	/*if usedTokens > 0 {
		if !IncreaseUsage(b.TenantID, b.LLMType, usedTokens, b.LLMID) {
			log.Printf("LLMBundle.Embed can't update token usage for %s/EMBEDDING used_tokens: %d", b.TenantID, usedTokens)
		}
	}*/

	log.Printf("LLMBundle.Embed completed: %d texts, %d tokens", len(texts), usedTokens)
	return embeddings, nil
}

// initEmbeddingModel initializes the embedding model instance
// Python: TenantLLMService.model_instance for embedding type
func (b *LLMBundle) initEmbeddingModel() error {
	if b.LLMFactory == "" {
		return fmt.Errorf("LLM factory not configured for tenant %s", b.TenantID)
	}

	model, err := llm.CreateEmbeddingModel(b.LLMFactory, b.APIKey, b.LLMID, b.APIBase)
	if err != nil {
		return fmt.Errorf("failed to create embedding model %s/%s: %v", b.LLMFactory, b.LLMID, err)
	}

	b.embeddingModel = model
	log.Printf("Initialized embedding model: factory=%s, model=%s", b.LLMFactory, b.LLMID)
	return nil
}

// IncreaseUsage updates token usage for the tenant
// Python: TenantLLMService.increase_usage
func IncreaseUsage(tenantID, llmType string, usedTokens int, llmName string) bool {
	// Update token usage in database
	result := db.GetDB().DB().Model(&db.TenantLLM{}).
		Where("tenant_id = ? AND llm_name = ?", tenantID, llmName).
		UpdateColumn("used_tokens", db.GetDB().DB().Raw("used_tokens + ?", usedTokens))

	if result.Error != nil {
		log.Printf("Failed to update token usage: %v", result.Error)
		return false
	}
	return true
}

// Rerank reranks documents based on query
func (b *LLMBundle) Rerank(ctx context.Context, query string, documents []string) ([]float64, error) {
	if b.LLMType != LLMTypeRerank {
		return nil, fmt.Errorf("LLMBundle is not configured for rerank")
	}

	// TODO: Implement actual rerank call
	log.Printf("LLMBundle.Rerank called with query and %d documents", len(documents))
	scores := make([]float64, len(documents))
	for i := range documents {
		scores[i] = 1.0 - float64(i)*0.1 // Placeholder scores
	}
	return scores, nil
}

// TenantLLMService provides methods for tenant LLM operations
type TenantLLMService struct{}

// NewTenantLLMService creates a new TenantLLMService
func NewTenantLLMService() *TenantLLMService {
	return &TenantLLMService{}
}

// SplitModelNameAndFactory splits "model_name@factory" into (model_name, factory)
// Returns (model_name, "") if no @ separator found
func SplitModelNameAndFactory(modelName string) (string, string) {
	idx := strings.LastIndex(modelName, "@")
	if idx < 0 {
		return modelName, ""
	}
	return modelName[:idx], modelName[idx+1:]
}

// GetByID retrieves a tenant LLM by ID (format: "llm_name@llm_factory" or just "llm_name")
func (s *TenantLLMService) GetByID(id string) (*db.TenantLLM, error) {
	var llm db.TenantLLM
	llmName, llmFactory := SplitModelNameAndFactory(id)

	query := db.GetDB().DB().Where("llm_name = ?", llmName)
	if llmFactory != "" {
		query = query.Where("llm_factory = ?", llmFactory)
	}
	result := query.First(&llm)
	if result.Error != nil {
		return nil, result.Error
	}
	return &llm, nil
}

// LLMIDToLLMType determines the LLM type from the LLM ID
// llmID format: "model_name@factory" or just "model_name"
func (s *TenantLLMService) LLMIDToLLMType(llmID string) string {
	// Split model name and factory
	llmName, llmFactory := SplitModelNameAndFactory(llmID)

	// Try to get from database
	var llm db.TenantLLM
	query := db.GetDB().DB().Where("llm_name = ?", llmName)
	if llmFactory != "" {
		query = query.Where("llm_factory = ?", llmFactory)
	}
	result := query.First(&llm)
	if result.Error == nil {
		return llm.ModelType
	}

	// Default to chat
	return LLMTypeChat
}

// DefaultTenantLLMService is the global instance
var DefaultTenantLLMService = NewTenantLLMService()

// LLMIDToLLMType is a convenience function
func LLMIDToLLMType(llmID string) string {
	return DefaultTenantLLMService.LLMIDToLLMType(llmID)
}
