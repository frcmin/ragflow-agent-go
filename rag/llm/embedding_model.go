// Copyright 2024 The InfiniFlow Authors. All Rights Reserved.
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

package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"ragflow/common"
	"strings"
	"sync"
	"time"

	"github.com/sashabaranov/go-openai"
)

// EmbeddingResult represents the result of an embedding operation
type EmbeddingResult struct {
	Embeddings [][]float32
	TokenCount int
}

// EmbeddingModel defines the interface for embedding models
type EmbeddingModel interface {
	Encode(texts []string) ([][]float32, int, error)
	EncodeQueries(text string) ([]float32, int, error)
}

// BaseEmbedding is the base struct for all embedding models
type BaseEmbedding struct {
	Key       string
	ModelName string
	BaseURL   string
}

// TotalTokenCount extracts token count from response
func (b *BaseEmbedding) TotalTokenCount(resp interface{}) int {
	switch r := resp.(type) {
	case openai.EmbeddingResponse:
		return r.Usage.TotalTokens
	case map[string]interface{}:
		if usage, ok := r["usage"].(map[string]interface{}); ok {
			if total, ok := usage["total_tokens"].(float64); ok {
				return int(total)
			}
		}
	}
	return 0
}

// Truncate truncates text to max tokens (simplified version)
func Truncate(text string, maxTokens int) string {
	// Simplified: approximate 4 chars per token
	maxChars := maxTokens * 4
	if len(text) > maxChars {
		return text[:maxChars]
	}
	return text
}

// NumTokensFromString estimates token count from string
func NumTokensFromString(text string) int {
	// Simplified: approximate 4 chars per token
	return len(text) / 4
}

// ========== OpenAI Embedding ==========

// OpenAIEmbed implements OpenAI embedding
type OpenAIEmbed struct {
	BaseEmbedding
	client *openai.Client
}

// NewOpenAIEmbed creates a new OpenAI embedding client
func NewOpenAIEmbed(key, modelName, baseURL string) *OpenAIEmbed {
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	if modelName == "" {
		modelName = "text-embedding-ada-002"
	}

	config := openai.DefaultConfig(key)
	config.BaseURL = baseURL

	return &OpenAIEmbed{
		BaseEmbedding: BaseEmbedding{
			Key:       key,
			ModelName: modelName,
			BaseURL:   baseURL,
		},
		client: openai.NewClientWithConfig(config),
	}
}

// Encode encodes a list of texts
func (o *OpenAIEmbed) Encode(texts []string) ([][]float32, int, error) {
	batchSize := 16
	var result [][]float32
	totalTokens := 0

	// Truncate texts
	truncatedTexts := make([]string, len(texts))
	for i, t := range texts {
		truncatedTexts[i] = Truncate(t, 8191)
	}

	for i := 0; i < len(truncatedTexts); i += batchSize {
		end := i + batchSize
		if end > len(truncatedTexts) {
			end = len(truncatedTexts)
		}
		batch := truncatedTexts[i:end]

		resp, err := o.client.CreateEmbeddings(context.Background(), openai.EmbeddingRequest{
			Input: batch,
			Model: openai.EmbeddingModel(o.ModelName),
		})
		if err != nil {
			common.Errorf("OpenAIEmbed.Encode error: %v", err)
			return nil, 0, err
		}

		for _, d := range resp.Data {
			result = append(result, d.Embedding)
		}
		totalTokens += resp.Usage.TotalTokens
	}

	return result, totalTokens, nil
}

// EncodeQueries encodes a single query
func (o *OpenAIEmbed) EncodeQueries(text string) ([]float32, int, error) {
	resp, err := o.client.CreateEmbeddings(context.Background(), openai.EmbeddingRequest{
		Input: []string{Truncate(text, 8191)},
		Model: openai.EmbeddingModel(o.ModelName),
	})
	if err != nil {
		return nil, 0, err
	}

	if len(resp.Data) == 0 {
		return nil, 0, fmt.Errorf("no embedding data returned")
	}

	return resp.Data[0].Embedding, resp.Usage.TotalTokens, nil
}

// ========== Azure OpenAI Embedding ==========

// AzureEmbed implements Azure OpenAI embedding
type AzureEmbed struct {
	*OpenAIEmbed
}

// NewAzureEmbed creates a new Azure OpenAI embedding client
func NewAzureEmbed(key, modelName, baseURL string) (*AzureEmbed, error) {
	var keyData map[string]string
	if err := json.Unmarshal([]byte(key), &keyData); err != nil {
		return nil, err
	}

	apiKey := keyData["api_key"]
	apiVersion := keyData["api_version"]
	if apiVersion == "" {
		apiVersion = "2024-02-01"
	}

	config := openai.DefaultAzureConfig(apiKey, baseURL)
	config.APIVersion = apiVersion

	return &AzureEmbed{
		OpenAIEmbed: &OpenAIEmbed{
			BaseEmbedding: BaseEmbedding{
				Key:       apiKey,
				ModelName: modelName,
				BaseURL:   baseURL,
			},
			client: openai.NewClientWithConfig(config),
		},
	}, nil
}

// ========== Local AI Embedding ==========

// LocalAIEmbed implements local AI embedding
type LocalAIEmbed struct {
	*OpenAIEmbed
}

// NewLocalAIEmbed creates a new LocalAI embedding client
func NewLocalAIEmbed(key, modelName, baseURL string) (*LocalAIEmbed, error) {
	if baseURL == "" {
		return nil, fmt.Errorf("local embedding model url cannot be empty")
	}

	parsedURL, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}
	parsedURL.Path = "/v1"
	fullURL := parsedURL.String()

	// Extract model name before ___
	if idx := strings.Index(modelName, "___"); idx > 0 {
		modelName = modelName[:idx]
	}

	config := openai.DefaultConfig("empty")
	config.BaseURL = fullURL

	return &LocalAIEmbed{
		OpenAIEmbed: &OpenAIEmbed{
			BaseEmbedding: BaseEmbedding{
				Key:       key,
				ModelName: modelName,
				BaseURL:   fullURL,
			},
			client: openai.NewClientWithConfig(config),
		},
	}, nil
}

// Encode encodes texts (local embedding doesn't count tokens properly)
func (l *LocalAIEmbed) Encode(texts []string) ([][]float32, int, error) {
	embeddings, _, err := l.OpenAIEmbed.Encode(texts)
	return embeddings, 1024, err
}

// ========== Ollama Embedding ==========

// OllamaEmbed implements Ollama embedding
type OllamaEmbed struct {
	BaseEmbedding
	client    *http.Client
	keepAlive int
}

var ollamaSpecialTokens = []string{"<|endoftext|>"}

// NewOllamaEmbed creates a new Ollama embedding client
func NewOllamaEmbed(key, modelName, baseURL string, keepAlive int) *OllamaEmbed {
	if keepAlive == 0 {
		keepAlive = -1
	}
	return &OllamaEmbed{
		BaseEmbedding: BaseEmbedding{
			Key:       key,
			ModelName: modelName,
			BaseURL:   baseURL,
		},
		client:    &http.Client{Timeout: 300 * time.Second},
		keepAlive: keepAlive,
	}
}

// Encode encodes texts using Ollama
func (o *OllamaEmbed) Encode(texts []string) ([][]float32, int, error) {
	var result [][]float32
	tokenCount := 0

	for _, txt := range texts {
		// Remove special tokens
		for _, token := range ollamaSpecialTokens {
			txt = strings.ReplaceAll(txt, token, "")
		}

		embedding, err := o.embedSingle(txt)
		if err != nil {
			common.Errorf("OllamaEmbed.Encode error: %v", err)
			continue
		}
		result = append(result, embedding)
		tokenCount += 128
	}

	return result, tokenCount, nil
}

// EncodeQueries encodes a single query
func (o *OllamaEmbed) EncodeQueries(text string) ([]float32, int, error) {
	for _, token := range ollamaSpecialTokens {
		text = strings.ReplaceAll(text, token, "")
	}
	embedding, err := o.embedSingle(text)
	return embedding, 128, err
}

func (o *OllamaEmbed) embedSingle(text string) ([]float32, error) {
	reqBody := map[string]interface{}{
		"model":   o.ModelName,
		"prompt":  text,
		"options": map[string]interface{}{"use_mmap": true},
	}
	if o.keepAlive != 0 {
		reqBody["keep_alive"] = o.keepAlive
	}

	bodyJSON, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("POST", o.BaseURL+"/api/embeddings", bytes.NewReader(bodyJSON))
	req.Header.Set("Content-Type", "application/json")
	if o.Key != "" && o.Key != "x" {
		req.Header.Set("Authorization", "Bearer "+o.Key)
	}

	resp, err := o.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	if embedding, ok := result["embedding"].([]interface{}); ok {
		floats := make([]float32, len(embedding))
		for i, v := range embedding {
			if f, ok := v.(float64); ok {
				floats[i] = float32(f)
			}
		}
		return floats, nil
	}

	return nil, fmt.Errorf("no embedding in response")
}

// ========== Zhipu AI Embedding ==========

// ZhipuEmbed implements Zhipu AI embedding
type ZhipuEmbed struct {
	BaseEmbedding
	client *http.Client
}

// NewZhipuEmbed creates a new Zhipu embedding client
func NewZhipuEmbed(key, modelName string) *ZhipuEmbed {
	if modelName == "" {
		modelName = "embedding-2"
	}
	return &ZhipuEmbed{
		BaseEmbedding: BaseEmbedding{
			Key:       key,
			ModelName: modelName,
			BaseURL:   "https://open.bigmodel.cn/api/paas/v4/embeddings",
		},
		client: &http.Client{Timeout: 60 * time.Second},
	}
}

// Encode encodes texts using Zhipu
func (z *ZhipuEmbed) Encode(texts []string) ([][]float32, int, error) {
	var result [][]float32
	tokenCount := 0

	maxLen := -1
	if strings.ToLower(z.ModelName) == "embedding-2" {
		maxLen = 512
	} else if strings.ToLower(z.ModelName) == "embedding-3" {
		maxLen = 3072
	}

	for _, txt := range texts {
		if maxLen > 0 {
			txt = Truncate(txt, maxLen)
		}

		embedding, tokens, err := z.embedSingle(txt)
		if err != nil {
			common.Errorf("ZhipuEmbed.Encode error: %v", err)
			continue
		}
		result = append(result, embedding)
		tokenCount += tokens
	}

	return result, tokenCount, nil
}

// EncodeQueries encodes a single query
func (z *ZhipuEmbed) EncodeQueries(text string) ([]float32, int, error) {
	return z.embedSingle(text)
}

func (z *ZhipuEmbed) embedSingle(text string) ([]float32, int, error) {
	reqBody := map[string]interface{}{
		"model": z.ModelName,
		"input": text,
	}

	bodyJSON, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("POST", z.BaseURL, bytes.NewReader(bodyJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+z.Key)

	resp, err := z.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	var result map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, 0, err
	}

	tokenCount := 0
	if usage, ok := result["usage"].(map[string]interface{}); ok {
		if total, ok := usage["total_tokens"].(float64); ok {
			tokenCount = int(total)
		}
	}

	if data, ok := result["data"].([]interface{}); ok && len(data) > 0 {
		if first, ok := data[0].(map[string]interface{}); ok {
			if embedding, ok := first["embedding"].([]interface{}); ok {
				floats := make([]float32, len(embedding))
				for i, v := range embedding {
					if f, ok := v.(float64); ok {
						floats[i] = float32(f)
					}
				}
				return floats, tokenCount, nil
			}
		}
	}

	return nil, 0, fmt.Errorf("no embedding in response")
}

// ========== Jina Embedding ==========

// JinaEmbed implements Jina embedding
type JinaEmbed struct {
	BaseEmbedding
	client *http.Client
}

// NewJinaEmbed creates a new Jina embedding client
func NewJinaEmbed(key, modelName string) *JinaEmbed {
	if modelName == "" {
		modelName = "jina-embeddings-v4"
	}
	return &JinaEmbed{
		BaseEmbedding: BaseEmbedding{
			Key:       key,
			ModelName: modelName,
			BaseURL:   "https://api.jina.ai/v1/embeddings",
		},
		client: &http.Client{Timeout: 120 * time.Second},
	}
}

// Encode encodes texts or images
func (j *JinaEmbed) Encode(texts []string) ([][]float32, int, error) {
	return j.EncodeWithTask(texts, "retrieval.passage")
}

// EncodeWithTask encodes with specific task
func (j *JinaEmbed) EncodeWithTask(texts []string, task string) ([][]float32, int, error) {
	batchSize := 16
	var result [][]float32
	tokenCount := 0

	// Build input
	var input []map[string]interface{}
	for _, text := range texts {
		// Check if it's base64 encoded image
		if _, err := base64.StdEncoding.DecodeString(text); err == nil && len(text) > 100 {
			input = append(input, map[string]interface{}{"image": text})
		} else {
			input = append(input, map[string]interface{}{"text": text})
		}
	}

	for i := 0; i < len(input); i += batchSize {
		end := i + batchSize
		if end > len(input) {
			end = len(input)
		}
		batch := input[i:end]

		data := map[string]interface{}{
			"model": j.ModelName,
			"input": batch,
		}

		if strings.Contains(j.ModelName, "v4") {
			data["return_multivector"] = true
		}
		if strings.Contains(j.ModelName, "v3") || strings.Contains(j.ModelName, "v4") {
			data["task"] = task
			data["truncate"] = true
		}

		bodyJSON, _ := json.Marshal(data)
		req, _ := http.NewRequest("POST", j.BaseURL, bytes.NewReader(bodyJSON))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+j.Key)

		resp, err := j.client.Do(req)
		if err != nil {
			common.Errorf("JinaEmbed.Encode error: %v", err)
			continue
		}

		var respData map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&respData)
		resp.Body.Close()

		if dataArr, ok := respData["data"].([]interface{}); ok {
			for _, d := range dataArr {
				dm := d.(map[string]interface{})
				var embedding []float32

				if data["return_multivector"] == true {
					// v4: average multi-vector
					if embeddings, ok := dm["embeddings"].([]interface{}); ok {
						var sum []float64
						for _, e := range embeddings {
							if eArr, ok := e.([]interface{}); ok {
								if sum == nil {
									sum = make([]float64, len(eArr))
								}
								for i, v := range eArr {
									if f, ok := v.(float64); ok {
										sum[i] += f
									}
								}
							}
						}
						embedding = make([]float32, len(sum))
						for i, v := range sum {
							embedding[i] = float32(v / float64(len(embeddings)))
						}
					}
				} else {
					// v2/v3
					if emb, ok := dm["embedding"].([]interface{}); ok {
						embedding = make([]float32, len(emb))
						for i, v := range emb {
							if f, ok := v.(float64); ok {
								embedding[i] = float32(f)
							}
						}
					}
				}

				if embedding != nil {
					result = append(result, embedding)
				}
			}
		}

		if usage, ok := respData["usage"].(map[string]interface{}); ok {
			if total, ok := usage["total_tokens"].(float64); ok {
				tokenCount += int(total)
			}
		}
	}

	return result, tokenCount, nil
}

// EncodeQueries encodes a single query
func (j *JinaEmbed) EncodeQueries(text string) ([]float32, int, error) {
	embeddings, count, err := j.EncodeWithTask([]string{text}, "retrieval.query")
	if err != nil || len(embeddings) == 0 {
		return nil, 0, err
	}
	return embeddings[0], count, nil
}

// ========== NVIDIA Embedding ==========

// NvidiaEmbed implements NVIDIA embedding
type NvidiaEmbed struct {
	BaseEmbedding
	client *http.Client
}

// NewNvidiaEmbed creates a new NVIDIA embedding client
func NewNvidiaEmbed(key, modelName, baseURL string) *NvidiaEmbed {
	if baseURL == "" {
		baseURL = "https://integrate.api.nvidia.com/v1/embeddings"
	}

	// Special model handling
	if modelName == "nvidia/embed-qa-4" {
		baseURL = "https://ai.api.nvidia.com/v1/retrieval/nvidia/embeddings"
		modelName = "NV-Embed-QA"
	} else if modelName == "snowflake/arctic-embed-l" {
		baseURL = "https://ai.api.nvidia.com/v1/retrieval/snowflake/arctic-embed-l/embeddings"
	}

	return &NvidiaEmbed{
		BaseEmbedding: BaseEmbedding{
			Key:       key,
			ModelName: modelName,
			BaseURL:   baseURL,
		},
		client: &http.Client{Timeout: 120 * time.Second},
	}
}

// Encode encodes texts
func (n *NvidiaEmbed) Encode(texts []string) ([][]float32, int, error) {
	batchSize := 16
	var result [][]float32
	tokenCount := 0

	for i := 0; i < len(texts); i += batchSize {
		end := i + batchSize
		if end > len(texts) {
			end = len(texts)
		}
		batch := texts[i:end]

		payload := map[string]interface{}{
			"input":           batch,
			"input_type":      "query",
			"model":           n.ModelName,
			"encoding_format": "float",
			"truncate":        "END",
		}

		bodyJSON, _ := json.Marshal(payload)
		req, _ := http.NewRequest("POST", n.BaseURL, bytes.NewReader(bodyJSON))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+n.Key)

		resp, err := n.client.Do(req)
		if err != nil {
			common.Errorf("NvidiaEmbed.Encode error: %v", err)
			continue
		}

		var respData map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&respData)
		resp.Body.Close()

		if dataArr, ok := respData["data"].([]interface{}); ok {
			for _, d := range dataArr {
				if dm, ok := d.(map[string]interface{}); ok {
					if emb, ok := dm["embedding"].([]interface{}); ok {
						embedding := make([]float32, len(emb))
						for i, v := range emb {
							if f, ok := v.(float64); ok {
								embedding[i] = float32(f)
							}
						}
						result = append(result, embedding)
					}
				}
			}
		}

		if usage, ok := respData["usage"].(map[string]interface{}); ok {
			if total, ok := usage["total_tokens"].(float64); ok {
				tokenCount += int(total)
			}
		}
	}

	return result, tokenCount, nil
}

// EncodeQueries encodes a single query
func (n *NvidiaEmbed) EncodeQueries(text string) ([]float32, int, error) {
	embeddings, count, err := n.Encode([]string{text})
	if err != nil || len(embeddings) == 0 {
		return nil, 0, err
	}
	return embeddings[0], count, nil
}

// ========== SiliconFlow Embedding ==========

// SiliconFlowEmbed implements SiliconFlow embedding
type SiliconFlowEmbed struct {
	BaseEmbedding
	client *http.Client
}

// NewSiliconFlowEmbed creates a new SiliconFlow embedding client
func NewSiliconFlowEmbed(key, modelName, baseURL string) *SiliconFlowEmbed {
	if baseURL == "" {
		baseURL = "https://api.siliconflow.cn/v1/embeddings"
	}
	return &SiliconFlowEmbed{
		BaseEmbedding: BaseEmbedding{
			Key:       key,
			ModelName: modelName,
			BaseURL:   baseURL,
		},
		client: &http.Client{Timeout: 120 * time.Second},
	}
}

// Encode encodes texts
func (s *SiliconFlowEmbed) Encode(texts []string) ([][]float32, int, error) {
	batchSize := 16
	var result [][]float32
	tokenCount := 0

	for i := 0; i < len(texts); i += batchSize {
		end := i + batchSize
		if end > len(texts) {
			end = len(texts)
		}
		batch := texts[i:end]

		// Handle special models with token limits
		processedBatch := make([]string, len(batch))
		for j, text := range batch {
			if strings.TrimSpace(text) == "" {
				processedBatch[j] = " "
			} else if s.ModelName == "BAAI/bge-large-zh-v1.5" || s.ModelName == "BAAI/bge-large-en-v1.5" {
				processedBatch[j] = Truncate(text, 256)
			} else {
				processedBatch[j] = text
			}
		}

		payload := map[string]interface{}{
			"model":           s.ModelName,
			"input":           processedBatch,
			"encoding_format": "float",
		}

		bodyJSON, _ := json.Marshal(payload)
		req, _ := http.NewRequest("POST", s.BaseURL, bytes.NewReader(bodyJSON))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+s.Key)

		resp, err := s.client.Do(req)
		if err != nil {
			common.Errorf("SiliconFlowEmbed.Encode error: %v", err)
			continue
		}

		var respData map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&respData)
		resp.Body.Close()

		if dataArr, ok := respData["data"].([]interface{}); ok {
			for _, d := range dataArr {
				if dm, ok := d.(map[string]interface{}); ok {
					if emb, ok := dm["embedding"].([]interface{}); ok {
						embedding := make([]float32, len(emb))
						for i, v := range emb {
							if f, ok := v.(float64); ok {
								embedding[i] = float32(f)
							}
						}
						result = append(result, embedding)
					}
				}
			}
		}

		if usage, ok := respData["usage"].(map[string]interface{}); ok {
			if total, ok := usage["total_tokens"].(float64); ok {
				tokenCount += int(total)
			}
		}
	}

	return result, tokenCount, nil
}

// EncodeQueries encodes a single query
func (s *SiliconFlowEmbed) EncodeQueries(text string) ([]float32, int, error) {
	payload := map[string]interface{}{
		"model":           s.ModelName,
		"input":           text,
		"encoding_format": "float",
	}

	bodyJSON, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", s.BaseURL, bytes.NewReader(bodyJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.Key)

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	var respData map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&respData); err != nil {
		return nil, 0, err
	}

	tokenCount := 0
	if usage, ok := respData["usage"].(map[string]interface{}); ok {
		if total, ok := usage["total_tokens"].(float64); ok {
			tokenCount = int(total)
		}
	}

	if dataArr, ok := respData["data"].([]interface{}); ok && len(dataArr) > 0 {
		if dm, ok := dataArr[0].(map[string]interface{}); ok {
			if emb, ok := dm["embedding"].([]interface{}); ok {
				embedding := make([]float32, len(emb))
				for i, v := range emb {
					if f, ok := v.(float64); ok {
						embedding[i] = float32(f)
					}
				}
				return embedding, tokenCount, nil
			}
		}
	}

	return nil, 0, fmt.Errorf("no embedding in response")
}

// ========== HuggingFace Embedding ==========

// HuggingFaceEmbed implements HuggingFace TEI embedding
type HuggingFaceEmbed struct {
	BaseEmbedding
	client *http.Client
}

// NewHuggingFaceEmbed creates a new HuggingFace embedding client
func NewHuggingFaceEmbed(key, modelName, baseURL string) (*HuggingFaceEmbed, error) {
	if modelName == "" {
		return nil, fmt.Errorf("model name cannot be empty")
	}
	if baseURL == "" {
		baseURL = "http://127.0.0.1:8080"
	}

	// Extract model name before ___
	if idx := strings.Index(modelName, "___"); idx > 0 {
		modelName = modelName[:idx]
	}

	return &HuggingFaceEmbed{
		BaseEmbedding: BaseEmbedding{
			Key:       key,
			ModelName: modelName,
			BaseURL:   baseURL,
		},
		client: &http.Client{Timeout: 120 * time.Second},
	}, nil
}

// Encode encodes texts
func (h *HuggingFaceEmbed) Encode(texts []string) ([][]float32, int, error) {
	reqBody := map[string]interface{}{
		"inputs": texts,
	}

	bodyJSON, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("POST", h.BaseURL+"/embed", bytes.NewReader(bodyJSON))
	req.Header.Set("Content-Type", "application/json")

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return nil, 0, fmt.Errorf("error: %d - %s", resp.StatusCode, string(body))
	}

	var embeddings [][]float32
	if err := json.NewDecoder(resp.Body).Decode(&embeddings); err != nil {
		return nil, 0, err
	}

	tokenCount := 0
	for _, text := range texts {
		tokenCount += NumTokensFromString(text)
	}

	return embeddings, tokenCount, nil
}

// EncodeQueries encodes a single query
func (h *HuggingFaceEmbed) EncodeQueries(text string) ([]float32, int, error) {
	reqBody := map[string]interface{}{
		"inputs": text,
	}

	bodyJSON, _ := json.Marshal(reqBody)
	req, _ := http.NewRequest("POST", h.BaseURL+"/embed", bytes.NewReader(bodyJSON))
	req.Header.Set("Content-Type", "application/json")

	resp, err := h.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != 200 {
		body, _ := io.ReadAll(resp.Body)
		return nil, 0, fmt.Errorf("error: %d - %s", resp.StatusCode, string(body))
	}

	var embeddings [][]float32
	if err := json.NewDecoder(resp.Body).Decode(&embeddings); err != nil {
		return nil, 0, err
	}

	if len(embeddings) == 0 {
		return nil, 0, fmt.Errorf("no embedding returned")
	}

	return embeddings[0], NumTokensFromString(text), nil
}

// ========== Cohere Embedding ==========

// CohereEmbed implements Cohere embedding
type CohereEmbed struct {
	BaseEmbedding
	client *http.Client
}

// NewCohereEmbed creates a new Cohere embedding client
func NewCohereEmbed(key, modelName string) *CohereEmbed {
	return &CohereEmbed{
		BaseEmbedding: BaseEmbedding{
			Key:       key,
			ModelName: modelName,
			BaseURL:   "https://api.cohere.ai/v1/embed",
		},
		client: &http.Client{Timeout: 120 * time.Second},
	}
}

// Encode encodes texts
func (c *CohereEmbed) Encode(texts []string) ([][]float32, int, error) {
	batchSize := 16
	var result [][]float32
	tokenCount := 0

	for i := 0; i < len(texts); i += batchSize {
		end := i + batchSize
		if end > len(texts) {
			end = len(texts)
		}
		batch := texts[i:end]

		payload := map[string]interface{}{
			"texts":           batch,
			"model":           c.ModelName,
			"input_type":      "search_document",
			"embedding_types": []string{"float"},
		}

		bodyJSON, _ := json.Marshal(payload)
		req, _ := http.NewRequest("POST", c.BaseURL, bytes.NewReader(bodyJSON))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+c.Key)

		resp, err := c.client.Do(req)
		if err != nil {
			common.Errorf("CohereEmbed.Encode error: %v", err)
			continue
		}

		var respData map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&respData)
		resp.Body.Close()

		if embeddings, ok := respData["embeddings"].(map[string]interface{}); ok {
			if floatEmbeds, ok := embeddings["float"].([]interface{}); ok {
				for _, e := range floatEmbeds {
					if eArr, ok := e.([]interface{}); ok {
						embedding := make([]float32, len(eArr))
						for i, v := range eArr {
							if f, ok := v.(float64); ok {
								embedding[i] = float32(f)
							}
						}
						result = append(result, embedding)
					}
				}
			}
		}

		if meta, ok := respData["meta"].(map[string]interface{}); ok {
			if billedUnits, ok := meta["billed_units"].(map[string]interface{}); ok {
				if inputTokens, ok := billedUnits["input_tokens"].(float64); ok {
					tokenCount += int(inputTokens)
				}
			}
		}
	}

	return result, tokenCount, nil
}

// EncodeQueries encodes a single query
func (c *CohereEmbed) EncodeQueries(text string) ([]float32, int, error) {
	payload := map[string]interface{}{
		"texts":           []string{text},
		"model":           c.ModelName,
		"input_type":      "search_query",
		"embedding_types": []string{"float"},
	}

	bodyJSON, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", c.BaseURL, bytes.NewReader(bodyJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.Key)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	var respData map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&respData); err != nil {
		return nil, 0, err
	}

	tokenCount := 0
	if meta, ok := respData["meta"].(map[string]interface{}); ok {
		if billedUnits, ok := meta["billed_units"].(map[string]interface{}); ok {
			if inputTokens, ok := billedUnits["input_tokens"].(float64); ok {
				tokenCount = int(inputTokens)
			}
		}
	}

	if embeddings, ok := respData["embeddings"].(map[string]interface{}); ok {
		if floatEmbeds, ok := embeddings["float"].([]interface{}); ok && len(floatEmbeds) > 0 {
			if eArr, ok := floatEmbeds[0].([]interface{}); ok {
				embedding := make([]float32, len(eArr))
				for i, v := range eArr {
					if f, ok := v.(float64); ok {
						embedding[i] = float32(f)
					}
				}
				return embedding, tokenCount, nil
			}
		}
	}

	return nil, 0, fmt.Errorf("no embedding in response")
}

// ========== Mistral Embedding ==========

// MistralEmbed implements Mistral embedding
type MistralEmbed struct {
	BaseEmbedding
	client *http.Client
}

// NewMistralEmbed creates a new Mistral embedding client
func NewMistralEmbed(key, modelName string) *MistralEmbed {
	if modelName == "" {
		modelName = "mistral-embed"
	}
	return &MistralEmbed{
		BaseEmbedding: BaseEmbedding{
			Key:       key,
			ModelName: modelName,
			BaseURL:   "https://api.mistral.ai/v1/embeddings",
		},
		client: &http.Client{Timeout: 120 * time.Second},
	}
}

// Encode encodes texts with retry
func (m *MistralEmbed) Encode(texts []string) ([][]float32, int, error) {
	batchSize := 16
	var result [][]float32
	tokenCount := 0

	// Truncate texts
	truncatedTexts := make([]string, len(texts))
	for i, t := range texts {
		truncatedTexts[i] = Truncate(t, 8196)
	}

	for i := 0; i < len(truncatedTexts); i += batchSize {
		end := i + batchSize
		if end > len(truncatedTexts) {
			end = len(truncatedTexts)
		}
		batch := truncatedTexts[i:end]

		var embeddings [][]float32
		var tokens int
		var err error

		for retry := 0; retry < 5; retry++ {
			embeddings, tokens, err = m.embedBatch(batch)
			if err == nil {
				break
			}
			delay := time.Duration(20+rand.Intn(40)) * time.Second
			time.Sleep(delay)
		}

		if err != nil {
			common.Errorf("MistralEmbed.Encode error after retries: %v", err)
			continue
		}

		result = append(result, embeddings...)
		tokenCount += tokens
	}

	return result, tokenCount, nil
}

func (m *MistralEmbed) embedBatch(texts []string) ([][]float32, int, error) {
	payload := map[string]interface{}{
		"model": m.ModelName,
		"input": texts,
	}

	bodyJSON, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", m.BaseURL, bytes.NewReader(bodyJSON))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+m.Key)

	resp, err := m.client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	var respData map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&respData); err != nil {
		return nil, 0, err
	}

	var embeddings [][]float32
	tokenCount := 0

	if usage, ok := respData["usage"].(map[string]interface{}); ok {
		if total, ok := usage["total_tokens"].(float64); ok {
			tokenCount = int(total)
		}
	}

	if dataArr, ok := respData["data"].([]interface{}); ok {
		for _, d := range dataArr {
			if dm, ok := d.(map[string]interface{}); ok {
				if emb, ok := dm["embedding"].([]interface{}); ok {
					embedding := make([]float32, len(emb))
					for i, v := range emb {
						if f, ok := v.(float64); ok {
							embedding[i] = float32(f)
						}
					}
					embeddings = append(embeddings, embedding)
				}
			}
		}
	}

	return embeddings, tokenCount, nil
}

// EncodeQueries encodes a single query with retry
func (m *MistralEmbed) EncodeQueries(text string) ([]float32, int, error) {
	for retry := 0; retry < 5; retry++ {
		embeddings, tokens, err := m.embedBatch([]string{Truncate(text, 8196)})
		if err == nil && len(embeddings) > 0 {
			return embeddings[0], tokens, nil
		}
		delay := time.Duration(20+rand.Intn(40)) * time.Second
		time.Sleep(delay)
	}
	return nil, 0, fmt.Errorf("failed after retries")
}

// ========== Gemini Embedding ==========

// GeminiEmbed implements Google Gemini embedding
type GeminiEmbed struct {
	BaseEmbedding
	client *http.Client
}

// NewGeminiEmbed creates a new Gemini embedding client
func NewGeminiEmbed(key, modelName string) *GeminiEmbed {
	if modelName == "" {
		modelName = "text-embedding-004"
	}
	if !strings.HasPrefix(modelName, "models/") {
		modelName = "models/" + modelName
	}
	return &GeminiEmbed{
		BaseEmbedding: BaseEmbedding{
			Key:       key,
			ModelName: modelName,
			BaseURL:   "https://generativelanguage.googleapis.com/v1beta",
		},
		client: &http.Client{Timeout: 120 * time.Second},
	}
}

// Encode encodes texts
func (g *GeminiEmbed) Encode(texts []string) ([][]float32, int, error) {
	batchSize := 16
	var result [][]float32
	tokenCount := 0

	// Truncate and count tokens
	truncatedTexts := make([]string, len(texts))
	for i, t := range texts {
		truncatedTexts[i] = Truncate(t, 2048)
		tokenCount += NumTokensFromString(t)
	}

	for i := 0; i < len(truncatedTexts); i += batchSize {
		end := i + batchSize
		if end > len(truncatedTexts) {
			end = len(truncatedTexts)
		}
		batch := truncatedTexts[i:end]

		url := fmt.Sprintf("%s/%s:batchEmbedContents?key=%s", g.BaseURL, g.ModelName, g.Key)

		requests := make([]map[string]interface{}, len(batch))
		for j, text := range batch {
			requests[j] = map[string]interface{}{
				"model":    g.ModelName,
				"content":  map[string]interface{}{"parts": []map[string]string{{"text": text}}},
				"taskType": "RETRIEVAL_DOCUMENT",
			}
		}

		payload := map[string]interface{}{
			"requests": requests,
		}

		bodyJSON, _ := json.Marshal(payload)
		req, _ := http.NewRequest("POST", url, bytes.NewReader(bodyJSON))
		req.Header.Set("Content-Type", "application/json")

		resp, err := g.client.Do(req)
		if err != nil {
			common.Errorf("GeminiEmbed.Encode error: %v", err)
			continue
		}

		var respData map[string]interface{}
		json.NewDecoder(resp.Body).Decode(&respData)
		resp.Body.Close()

		if embeddings, ok := respData["embeddings"].([]interface{}); ok {
			for _, e := range embeddings {
				if em, ok := e.(map[string]interface{}); ok {
					if values, ok := em["values"].([]interface{}); ok {
						embedding := make([]float32, len(values))
						for i, v := range values {
							if f, ok := v.(float64); ok {
								embedding[i] = float32(f)
							}
						}
						result = append(result, embedding)
					}
				}
			}
		}
	}

	return result, tokenCount, nil
}

// EncodeQueries encodes a single query
func (g *GeminiEmbed) EncodeQueries(text string) ([]float32, int, error) {
	embeddings, count, err := g.Encode([]string{text})
	if err != nil || len(embeddings) == 0 {
		return nil, 0, err
	}
	return embeddings[0], count, nil
}

// ========== Tongyi-Qianwen (Dashscope) Embedding ==========

// QWenEmbed implements Tongyi-Qianwen (Alibaba Dashscope) embedding
// Python: QWenEmbed in embedding_model.py
type QWenEmbed struct {
	BaseEmbedding
}

// NewQWenEmbed creates a new QWen embedding client
func NewQWenEmbed(key, modelName, baseURL string) *QWenEmbed {
	if modelName == "" {
		modelName = "text-embedding-v2"
	}
	if baseURL == "" {
		baseURL = "https://dashscope.aliyuncs.com/api/v1/services/embeddings/text-embedding/text-embedding"
	}

	return &QWenEmbed{
		BaseEmbedding: BaseEmbedding{
			Key:       key,
			ModelName: modelName,
			BaseURL:   baseURL,
		},
	}
}

// Encode encodes a list of texts using Dashscope API
func (q *QWenEmbed) Encode(texts []string) ([][]float32, int, error) {
	batchSize := 4
	var result [][]float32
	totalTokens := 0

	// Truncate texts to 2048 tokens
	truncatedTexts := make([]string, len(texts))
	for i, t := range texts {
		truncatedTexts[i] = Truncate(t, 2048)
	}

	for i := 0; i < len(truncatedTexts); i += batchSize {
		end := i + batchSize
		if end > len(truncatedTexts) {
			end = len(truncatedTexts)
		}
		batch := truncatedTexts[i:end]

		embeddings, tokens, err := q.callDashscope(batch, "document")
		if err != nil {
			return nil, 0, err
		}

		result = append(result, embeddings...)
		totalTokens += tokens
	}

	return result, totalTokens, nil
}

// callDashscope calls Dashscope embedding API
func (q *QWenEmbed) callDashscope(texts []string, textType string) ([][]float32, int, error) {
	// Build request
	reqBody := map[string]interface{}{
		"model": q.ModelName,
		"input": map[string]interface{}{
			"texts": texts,
		},
		"parameters": map[string]interface{}{
			"text_type": textType,
		},
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return nil, 0, err
	}

	// Create request
	req, err := http.NewRequest("POST", q.BaseURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return nil, 0, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+q.Key)

	// Execute with retry
	var respBody map[string]interface{}
	for retry := 0; retry < 5; retry++ {
		client := &http.Client{Timeout: 60 * time.Second}
		resp, err := client.Do(req)
		if err != nil {
			common.Errorf("QWenEmbed API error (retry %d): %v", retry, err)
			time.Sleep(10 * time.Second)
			continue
		}
		defer resp.Body.Close()

		body, _ := io.ReadAll(resp.Body)
		if err := json.Unmarshal(body, &respBody); err != nil {
			common.Errorf("QWenEmbed unmarshal error: %v", err)
			time.Sleep(10 * time.Second)
			continue
		}

		// Check if output exists
		if output, ok := respBody["output"].(map[string]interface{}); ok {
			if embeddings, ok := output["embeddings"].([]interface{}); ok {
				result := make([][]float32, len(texts))
				for _, emb := range embeddings {
					if embMap, ok := emb.(map[string]interface{}); ok {
						idx := int(embMap["text_index"].(float64))
						if embData, ok := embMap["embedding"].([]interface{}); ok {
							vec := make([]float32, len(embData))
							for j, v := range embData {
								vec[j] = float32(v.(float64))
							}
							result[idx] = vec
						}
					}
				}

				// Get token count
				tokens := 0
				if usage, ok := respBody["usage"].(map[string]interface{}); ok {
					if total, ok := usage["total_tokens"].(float64); ok {
						tokens = int(total)
					}
				}

				return result, tokens, nil
			}
		}

		// Check for error message
		if msg, ok := respBody["message"].(string); ok {
			common.Errorf("QWenEmbed API error: %s", msg)
		}
		time.Sleep(10 * time.Second)
	}

	return nil, 0, fmt.Errorf("QWenEmbed: max retries reached")
}

// EncodeQueries encodes a single query
func (q *QWenEmbed) EncodeQueries(text string) ([]float32, int, error) {
	truncated := Truncate(text, 2048)
	embeddings, tokens, err := q.callDashscope([]string{truncated}, "query")
	if err != nil || len(embeddings) == 0 {
		return nil, 0, err
	}
	return embeddings[0], tokens, nil
}

// ========== Embedding Factory ==========

// EmbeddingFactory holds all registered embedding model factories
type EmbeddingFactory struct {
	mu       sync.RWMutex
	creators map[string]func(key, modelName, baseURL string) (EmbeddingModel, error)
}

var defaultEmbeddingFactory = &EmbeddingFactory{
	creators: make(map[string]func(key, modelName, baseURL string) (EmbeddingModel, error)),
}

func init() {
	// Register default embedding models
	RegisterEmbeddingModel("OpenAI", func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewOpenAIEmbed(key, modelName, baseURL), nil
	})
	RegisterEmbeddingModel("Azure-OpenAI", func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewAzureEmbed(key, modelName, baseURL)
	})
	RegisterEmbeddingModel("LocalAI", func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewLocalAIEmbed(key, modelName, baseURL)
	})
	RegisterEmbeddingModel("Ollama", func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewOllamaEmbed(key, modelName, baseURL, -1), nil
	})
	RegisterEmbeddingModel("ZHIPU-AI", func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewZhipuEmbed(key, modelName), nil
	})
	RegisterEmbeddingModel("Jina", func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewJinaEmbed(key, modelName), nil
	})
	RegisterEmbeddingModel("NVIDIA", func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewNvidiaEmbed(key, modelName, baseURL), nil
	})
	RegisterEmbeddingModel("SILICONFLOW", func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewSiliconFlowEmbed(key, modelName, baseURL), nil
	})
	RegisterEmbeddingModel("HuggingFace", func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewHuggingFaceEmbed(key, modelName, baseURL)
	})
	RegisterEmbeddingModel("Cohere", func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewCohereEmbed(key, modelName), nil
	})
	RegisterEmbeddingModel("Mistral", func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewMistralEmbed(key, modelName), nil
	})
	RegisterEmbeddingModel("Gemini", func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewGeminiEmbed(key, modelName), nil
	})

	// Tongyi-Qianwen (Dashscope)
	RegisterEmbeddingModel("Tongyi-Qianwen", func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewQWenEmbed(key, modelName, baseURL), nil
	})
	RegisterEmbeddingModel("Dashscope", func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewQWenEmbed(key, modelName, baseURL), nil
	})

	// OpenAI-compatible models
	for _, name := range []string{"VLLM", "OpenAI-API-Compatible", "BaiChuan", "TogetherAI", "PerfXCloud",
		"Upstage", "VolcEngine", "GPUStack", "DeepInfra", "CometAPI", "DeerAPI", "Jiekou.AI", "LM-Studio"} {
		registerOpenAICompatible(name)
	}

	// SiliconFlow-compatible models
	for _, name := range []string{"NovitaAI", "GiteeAI"} {
		registerSiliconFlowCompatible(name)
	}
}

func registerOpenAICompatible(name string) {
	RegisterEmbeddingModel(name, func(key, modelName, baseURL string) (EmbeddingModel, error) {
		if baseURL == "" {
			return nil, fmt.Errorf("base URL is required for %s", name)
		}
		return NewOpenAIEmbed(key, modelName, baseURL), nil
	})
}

func registerSiliconFlowCompatible(name string) {
	RegisterEmbeddingModel(name, func(key, modelName, baseURL string) (EmbeddingModel, error) {
		return NewSiliconFlowEmbed(key, modelName, baseURL), nil
	})
}

// RegisterEmbeddingModel registers an embedding model factory
func RegisterEmbeddingModel(name string, creator func(key, modelName, baseURL string) (EmbeddingModel, error)) {
	defaultEmbeddingFactory.mu.Lock()
	defer defaultEmbeddingFactory.mu.Unlock()
	defaultEmbeddingFactory.creators[name] = creator
}

// CreateEmbeddingModel creates an embedding model by factory name
func CreateEmbeddingModel(factoryName, key, modelName, baseURL string) (EmbeddingModel, error) {
	defaultEmbeddingFactory.mu.RLock()
	creator, ok := defaultEmbeddingFactory.creators[factoryName]
	defaultEmbeddingFactory.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("unknown embedding model factory: %s", factoryName)
	}

	return creator(key, modelName, baseURL)
}
