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

package tools

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"ragflow/common"
	"regexp"
	"strings"
	"time"
)

// ToolParameter defines a parameter for a tool
type ToolParameter struct {
	Type               string   `json:"type"`
	Description        string   `json:"description"`
	DisplayDescription string   `json:"displayDescription,omitempty"`
	Enum               []string `json:"enum,omitempty"`
	Required           bool     `json:"required"`
	Default            string   `json:"default,omitempty"`
}

// ToolMeta defines the metadata for a tool
type ToolMeta struct {
	Name               string                   `json:"name"`
	DisplayName        string                   `json:"displayName,omitempty"`
	Description        string                   `json:"description"`
	DisplayDescription string                   `json:"displayDescription,omitempty"`
	Parameters         map[string]ToolParameter `json:"parameters"`
}

// ToolCanvasInterface defines the interface for Canvas that tools interact with
type ToolCanvasInterface interface {
	GetTenantID() string
	GetTaskID() string
	GetVariableValue(exp string) interface{}
	GetValueWithVariable(value string) interface{}
	SetVariableValue(exp string, value interface{})
	GetComponentName(cpnID string) string
	AddReference(chunks []interface{}, docInfos []interface{})
	GetReference() map[string]interface{}
	IsCanceled() bool
}

// ToolParamBase is the base struct for tool parameters
type ToolParamBase struct {
	Meta         ToolMeta               `json:"-"`
	FunctionName string                 `json:"function_name"`
	Description  string                 `json:"description"`
	Inputs       map[string]interface{} `json:"inputs"`
	Outputs      map[string]interface{} `json:"outputs"`
	DebugInputs  map[string]interface{} `json:"debug_inputs,omitempty"`
}

// NewToolParamBase creates a new ToolParamBase
func NewToolParamBase() *ToolParamBase {
	return &ToolParamBase{
		Inputs:  make(map[string]interface{}),
		Outputs: make(map[string]interface{}),
	}
}

// InitInputs initializes inputs from meta parameters
func (p *ToolParamBase) InitInputs() {
	if p.Inputs == nil {
		p.Inputs = make(map[string]interface{})
	}
	for k, param := range p.Meta.Parameters {
		p.Inputs[k] = map[string]interface{}{
			"type":        param.Type,
			"description": param.Description,
			"required":    param.Required,
			"default":     param.Default,
		}
	}
}

// Update updates the parameters from a map
func (p *ToolParamBase) Update(params map[string]interface{}) {
	for k, v := range params {
		p.Inputs[k] = v
	}
}

// Check validates the parameters
func (p *ToolParamBase) Check() error {
	return nil
}

// GetMeta returns the tool metadata in OpenAI function calling format
func (p *ToolParamBase) GetMeta() map[string]interface{} {
	params := make(map[string]interface{})
	required := []string{}

	for k, param := range p.Meta.Parameters {
		paramDef := map[string]interface{}{
			"type":        param.Type,
			"description": param.Description,
		}
		if len(param.Enum) > 0 {
			paramDef["enum"] = param.Enum
		}
		params[k] = paramDef
		if param.Required {
			required = append(required, k)
		}
	}

	desc := p.Meta.Description
	if p.Description != "" {
		desc = p.Description
	}

	funcName := p.Meta.Name
	if p.FunctionName != "" {
		funcName = p.FunctionName
	}

	return map[string]interface{}{
		"type": "function",
		"function": map[string]interface{}{
			"name":        funcName,
			"description": desc,
			"parameters": map[string]interface{}{
				"type":       "object",
				"properties": params,
				"required":   required,
			},
		},
	}
}

// SetOutput sets an output value
func (p *ToolParamBase) SetOutput(key string, value interface{}) {
	if p.Outputs == nil {
		p.Outputs = make(map[string]interface{})
	}
	p.Outputs[key] = map[string]interface{}{"value": value}
}

// Output gets an output value
func (p *ToolParamBase) Output(key string) interface{} {
	if p.Outputs == nil {
		return nil
	}
	if out, ok := p.Outputs[key].(map[string]interface{}); ok {
		return out["value"]
	}
	return p.Outputs[key]
}

// CheckDecimalFloat validates a decimal float value
func (p *ToolParamBase) CheckDecimalFloat(val float64, name string) error {
	if val < 0 || val > 1 {
		return fmt.Errorf("%s should be between 0 and 1", name)
	}
	return nil
}

// CheckPositiveNumber validates a positive number
func (p *ToolParamBase) CheckPositiveNumber(val int, name string) error {
	if val <= 0 {
		return fmt.Errorf("%s should be a positive number", name)
	}
	return nil
}

// ToolBase is the base struct for tools
type ToolBase struct {
	Canvas ToolCanvasInterface
	ID     string
	Param  *ToolParamBase
}

// NewToolBase creates a new ToolBase
func NewToolBase(canvas ToolCanvasInterface, id string, param *ToolParamBase) *ToolBase {
	if err := param.Check(); err != nil {
		common.Warnf("param check failed: %v", err)
	}
	return &ToolBase{
		Canvas: canvas,
		ID:     id,
		Param:  param,
	}
}

// GetMeta returns the tool metadata
func (t *ToolBase) GetMeta() map[string]interface{} {
	return t.Param.GetMeta()
}

// SetOutput sets an output value
func (t *ToolBase) SetOutput(key string, value interface{}) {
	t.Param.SetOutput(key, value)
}

// Output gets an output value
func (t *ToolBase) Output(key string) interface{} {
	return t.Param.Output(key)
}

// CheckIfCanceled checks if the operation has been canceled
func (t *ToolBase) CheckIfCanceled(msg string) bool {
	if t.Canvas != nil && t.Canvas.IsCanceled() {
		common.Debugf("Tool canceled: %s", msg)
		return true
	}
	return false
}

// Invoke executes the tool
func (t *ToolBase) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if t.CheckIfCanceled("Tool processing") {
		return t.OutputAll(), nil
	}

	t.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	// Override this in subclasses
	err := t.doInvoke(ctx, kwargs)

	createdTime, _ := t.Output("_created_time").(float64)
	elapsedTime := float64(time.Now().UnixNano())/1e9 - createdTime
	t.SetOutput("_elapsed_time", elapsedTime)

	t.Param.DebugInputs = nil

	return t.OutputAll(), err
}

// doInvoke is the actual invocation logic (override in subclasses)
func (t *ToolBase) doInvoke(ctx context.Context, kwargs map[string]interface{}) error {
	return nil
}

// OutputAll returns all outputs
func (t *ToolBase) OutputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range t.Param.Outputs {
		if output, ok := v.(map[string]interface{}); ok {
			if val, exists := output["value"]; exists {
				result[k] = val
			}
		} else {
			result[k] = v
		}
	}
	return result
}

// GetInput returns the input parameters
func (t *ToolBase) GetInput() map[string]interface{} {
	return t.Param.Inputs
}

// Thoughts returns the current thinking status
func (t *ToolBase) Thoughts() string {
	return t.Canvas.GetComponentName(t.ID) + " is running..."
}

// StringFormat formats content with key-value replacements
func (t *ToolBase) StringFormat(content string, kv map[string]string) string {
	result := content
	for k, v := range kv {
		pattern := regexp.MustCompile(`\{` + regexp.QuoteMeta(k) + `\}`)
		result = pattern.ReplaceAllString(result, v)
	}
	return result
}

// RetrieveChunks processes results into chunks format
func (t *ToolBase) RetrieveChunks(
	results []interface{},
	getTitle func(interface{}) string,
	getURL func(interface{}) string,
	getContent func(interface{}) string,
	getScore func(interface{}) float64,
) {
	chunks := []interface{}{}
	aggs := []interface{}{}

	for _, r := range results {
		content := getContent(r)
		if content == "" {
			continue
		}

		// Remove base64 images
		re := regexp.MustCompile(`!?\[[a-z]+\]\(data:image/png;base64,[ 0-9A-Za-z/_=+-]+\)`)
		content = re.ReplaceAllString(content, "")

		// Truncate long content
		if len(content) > 10000 {
			content = content[:10000]
		}
		if content == "" {
			continue
		}

		id := HashStrToInt(content)
		title := getTitle(r)
		url := getURL(r)
		score := 1.0
		if getScore != nil {
			score = getScore(r)
		}

		chunks = append(chunks, map[string]interface{}{
			"chunk_id":   id,
			"content":    content,
			"doc_id":     id,
			"docnm_kwd":  title,
			"similarity": score,
			"url":        url,
		})

		aggs = append(aggs, map[string]interface{}{
			"doc_name": title,
			"doc_id":   id,
			"count":    1,
			"url":      url,
		})
	}

	t.Canvas.AddReference(chunks, aggs)

	// Format content using kb_prompt
	formattedContent := FormatKBPrompt(map[string]interface{}{
		"chunks":   chunks,
		"doc_aggs": aggs,
	}, 200000, true)

	t.SetOutput("formalized_content", formattedContent)
}

// HashStrToInt creates an integer hash from a string
func HashStrToInt(s string) string {
	h := md5.Sum([]byte(s))
	return fmt.Sprintf("%x", h[:8])
}

// FormatKBPrompt formats knowledge base content as prompt
// Python: kb_prompt() in rag/prompts/generator.py
func FormatKBPrompt(kbInfo map[string]interface{}, maxLen int, hashID bool) string {
	chunks, ok := kbInfo["chunks"].([]interface{})
	if !ok {
		common.Debugf("[FormatKBPrompt] chunks not []interface{}, type=%T", kbInfo["chunks"])
		return ""
	}

	common.Debugf("[FormatKBPrompt] Processing %d chunks", len(chunks))

	var knowledges []string
	usedTokens := 0
	contextJson := []map[string]interface{}{}
	for i, chunk := range chunks {
		chunkMap, ok := chunk.(map[string]interface{})
		if !ok {
			common.Debugf("[FormatKBPrompt] chunk[%d] not map, type=%T", i, chunk)
			continue
		}

		// Python: get_value(ck, "content", "content_with_weight")
		content := getValueStr(chunkMap, "content", "content_with_weight")
		if content == "" {
			common.Debugf("[FormatKBPrompt] chunk[%d] has no content", i)
			continue
		}

		// Simple token count (words * 1.3)
		tokens := len(content) / 4
		usedTokens += tokens
		if float64(usedTokens) > float64(maxLen)*0.97 {
			common.Debugf("[FormatKBPrompt] Token limit reached at chunk %d", i)
			break
		}

		// Python format:
		// ID: {id}
		// ├── Title: {title}
		// └── Content:
		// {content}
		var cnt string
		if hashID {
			// Python: hash_str2int(get_value(ck, "id", "chunk_id"), 500)
			id := getValueStr(chunkMap, "id", "chunk_id")
			cnt = fmt.Sprintf("\nID: %d", hashStrToInt(id, 500))
		} else {
			cnt = fmt.Sprintf("\nID: %d", i)
		}
		contextJsonItem := map[string]interface{}{}
		// Title
		title := getValueStr(chunkMap, "docnm_kwd", "document_name")
		if title != "" {
			cnt += "\n├── Title: " + title
			contextJsonItem["FileName"] = title
		}

		// URL
		if url, ok := chunkMap["url"].(string); ok && url != "" {
			cnt += "\n├── URL: " + url
			contextJsonItem["Url"] = url
		}
		//Image_id
		if imageID, ok := chunkMap["image_id"].(string); ok && imageID != "" {
			cnt += "\n├── ImageId: " + imageID
			contextJsonItem["ImageId"] = imageID
		}
		if imageID, ok := chunkMap["img_id"].(string); ok && imageID != "" {
			cnt += "\n├── ImageId: " + imageID
			contextJsonItem["ImageId"] = imageID
		}
		contextJsonItem["Content"] = content
		// Content
		cnt += "\n└── Content:\n" + content
		contextJson = append(contextJson, contextJsonItem)
		ctj, _ := json.Marshal(contextJsonItem)
		cnt = string(ctj)
		knowledges = append(knowledges, cnt)
	}

	common.Debugf("[FormatKBPrompt] Returning %d formatted chunks", len(knowledges))
	return strings.Join(knowledges, "\n")
}

// getValueStr gets a string value from map, trying multiple keys
func getValueStr(m map[string]interface{}, keys ...string) string {
	for _, key := range keys {
		if v, ok := m[key]; ok {
			switch val := v.(type) {
			case string:
				return val
			default:
				if val != nil {
					return fmt.Sprintf("%v", val)
				}
			}
		}
	}
	return ""
}

// hashStrToInt converts string to int hash (Python: hash_str2int)
func hashStrToInt(s string, mod int) int {
	if s == "" {
		return 0
	}
	h := 0
	for _, c := range s {
		h = (h*31 + int(c)) % mod
	}
	if h < 0 {
		h = -h
	}
	return h
}

// ToolInterface defines the interface for tools
type ToolInterface interface {
	Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error)
	GetMeta() map[string]interface{}
	Thoughts() string
}

// LLMToolPluginCallSession manages tool call sessions
type LLMToolPluginCallSession struct {
	ToolsMap map[string]ToolInterface
	Callback func(name string, args map[string]interface{}, response interface{}, elapsedTime float64)
}

// NewLLMToolPluginCallSession creates a new session
func NewLLMToolPluginCallSession(toolsMap map[string]ToolInterface, callback func(string, map[string]interface{}, interface{}, float64)) *LLMToolPluginCallSession {
	return &LLMToolPluginCallSession{
		ToolsMap: toolsMap,
		Callback: callback,
	}
}

// ToolCall invokes a tool by name
func (s *LLMToolPluginCallSession) ToolCall(ctx context.Context, name string, arguments map[string]interface{}) (interface{}, error) {
	tool, ok := s.ToolsMap[name]
	if !ok {
		return nil, fmt.Errorf("tool %s does not exist", name)
	}

	startTime := time.Now()
	resp, err := tool.Invoke(ctx, arguments)
	elapsedTime := time.Since(startTime).Seconds()

	if s.Callback != nil {
		s.Callback(name, arguments, resp, elapsedTime)
	}

	return resp, err
}

// GetToolObj returns a tool by name
func (s *LLMToolPluginCallSession) GetToolObj(name string) ToolInterface {
	return s.ToolsMap[name]
}

// VariableRefPattern is the pattern for variable references
var VariableRefPattern = regexp.MustCompile(`\{([^}]+)\}`)

// GetInputElementsFromText extracts variable references from text
func GetInputElementsFromText(text string) map[string]map[string]interface{} {
	result := make(map[string]map[string]interface{})
	matches := VariableRefPattern.FindAllStringSubmatch(text, -1)
	for _, match := range matches {
		if len(match) > 1 {
			result[match[1]] = map[string]interface{}{
				"name":  match[1],
				"value": nil,
			}
		}
	}
	return result
}
