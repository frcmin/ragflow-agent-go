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
	"regexp"
	"strings"
	"time"

	"ragflow/api/db/services"
)

// LLMParam defines parameters for the LLM component
type LLMParam struct {
	*ComponentParamBase
	LLMID            string                   `json:"llm_id"`
	SysPrompt        string                   `json:"sys_prompt"`
	Prompts          []map[string]interface{} `json:"prompts"`
	MaxTokens        int                      `json:"max_tokens"`
	Temperature      float64                  `json:"temperature"`
	TopP             float64                  `json:"top_p"`
	PresencePenalty  float64                  `json:"presence_penalty"`
	FrequencyPenalty float64                  `json:"frequency_penalty"`
	OutputStructure  interface{}              `json:"output_structure"`
	Cite             bool                     `json:"cite"`
	VisualFilesVar   string                   `json:"visual_files_var"`
}

// NewLLMParam creates a new LLMParam
func NewLLMParam() *ComponentParamBase {
	base := NewComponentParamBase()
	base.Inputs["llm_id"] = ""
	base.Inputs["sys_prompt"] = ""
	base.Inputs["prompts"] = []interface{}{
		map[string]interface{}{"role": "user", "content": "{sys.query}"},
	}
	base.Inputs["max_tokens"] = 0
	base.Inputs["temperature"] = 0.0
	base.Inputs["top_p"] = 0.0
	base.Inputs["presence_penalty"] = 0.0
	base.Inputs["frequency_penalty"] = 0.0
	base.Inputs["cite"] = true
	return base
}

// Check validates the parameters
func (p *LLMParam) Check() error {
	if err := p.ComponentParamBase.CheckDecimalFloat(p.Temperature, "[Agent] Temperature"); err != nil {
		return err
	}
	if err := p.ComponentParamBase.CheckDecimalFloat(p.PresencePenalty, "[Agent] Presence penalty"); err != nil {
		return err
	}
	if err := p.ComponentParamBase.CheckDecimalFloat(p.FrequencyPenalty, "[Agent] Frequency penalty"); err != nil {
		return err
	}
	if err := p.ComponentParamBase.CheckNonnegativeNumber(p.MaxTokens, "[Agent] Max tokens"); err != nil {
		return err
	}
	if err := p.ComponentParamBase.CheckDecimalFloat(p.TopP, "[Agent] Top P"); err != nil {
		return err
	}
	if err := p.ComponentParamBase.CheckEmpty(p.LLMID, "[Agent] LLM"); err != nil {
		return err
	}
	if err := p.ComponentParamBase.CheckEmpty(p.SysPrompt, "[Agent] System prompt"); err != nil {
		return err
	}
	if err := p.ComponentParamBase.CheckEmpty(p.Prompts, "[Agent] User prompt"); err != nil {
		return err
	}
	return nil
}

// GenConf generates LLM configuration
func (p *LLMParam) GenConf() map[string]interface{} {
	conf := make(map[string]interface{})
	if p.MaxTokens > 0 {
		conf["max_tokens"] = p.MaxTokens
	}
	if p.Temperature > 0 {
		conf["temperature"] = p.Temperature
	}
	if p.TopP > 0 {
		conf["top_p"] = p.TopP
	}
	if p.PresencePenalty > 0 {
		conf["presence_penalty"] = p.PresencePenalty
	}
	if p.FrequencyPenalty > 0 {
		conf["frequency_penalty"] = p.FrequencyPenalty
	}
	return conf
}

// LLM implements the LLM component
type LLM struct {
	*ComponentBase
	param   *LLMParam
	imgs    []string
	chatMdl *services.LLMBundle // Python: self.chat_mdl = LLMBundle(...)
}

// NewLLM creates a new LLM component
func NewLLM(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &LLMParam{
		ComponentParamBase: param,
		Prompts:            []map[string]interface{}{{"role": "user", "content": "{sys.query}"}},
		Cite:               true,
	}

	// Load extended fields from param
	if v, ok := param.Inputs["llm_id"]; ok {
		if s, ok := v.(string); ok {
			extended.LLMID = s
		}
	}
	if v, ok := param.Inputs["sys_prompt"]; ok {
		if s, ok := v.(string); ok {
			extended.SysPrompt = s
		}
	}
	if v, ok := param.Inputs["prompts"]; ok {
		if arr, ok := v.([]interface{}); ok {
			extended.Prompts = []map[string]interface{}{}
			for _, item := range arr {
				if m, ok := item.(map[string]interface{}); ok {
					extended.Prompts = append(extended.Prompts, m)
				}
			}
		}
	}
	if v, ok := param.Inputs["max_tokens"]; ok {
		if i, ok := v.(float64); ok {
			extended.MaxTokens = int(i)
		}
	}
	if v, ok := param.Inputs["temperature"]; ok {
		if f, ok := v.(float64); ok {
			extended.Temperature = f
		}
	}
	if v, ok := param.Inputs["top_p"]; ok {
		if f, ok := v.(float64); ok {
			extended.TopP = f
		}
	}
	if v, ok := param.Inputs["cite"]; ok {
		if b, ok := v.(bool); ok {
			extended.Cite = b
		}
	}

	base := NewComponentBase(canvas, id, param, "LLM")

	// Python: self.chat_mdl = LLMBundle(self._canvas.get_tenant_id(), TenantLLMService.llm_id2llm_type(self._param.llm_id), self._param.llm_id, ...)
	llmType := services.LLMIDToLLMType(extended.LLMID)
	chatMdl := services.NewLLMBundle(canvas.GetTenantID(), llmType, extended.LLMID)

	return &LLM{
		ComponentBase: base,
		param:         extended,
		imgs:          []string{},
		chatMdl:       chatMdl,
	}
}

// GetInputForm returns the input form definition
func (c *LLM) GetInputForm() map[string]interface{} {
	res := make(map[string]interface{})
	for k, v := range c.GetInputElements() {
		if vm, ok := v.(map[string]interface{}); ok {
			res[k] = map[string]interface{}{
				"type": "line",
				"name": vm["name"],
			}
		}
	}
	return res
}

// GetInputElements returns input elements from prompts
// Python: def get_input_elements(self): parses sys_prompt and all prompts content
func (c *LLM) GetInputElements() map[string]interface{} {
	res := c.GetInputElementsFromText(c.param.SysPrompt)
	for _, prompt := range c.param.Prompts {
		if content, ok := prompt["content"].(string); ok {
			for k, v := range c.GetInputElementsFromText(content) {
				res[k] = v
			}
		}
	}
	return res
}

// GetInput gets input values - overrides ComponentBase to use LLM's GetInputElements
// Python: def get_input(self, key=None)
func (c *LLM) GetInput(key string) interface{} {
	if key != "" {
		if inp, ok := c.Param.Inputs[key].(map[string]interface{}); ok {
			return inp["value"]
		}
		return nil
	}

	res := make(map[string]interface{})
	// Use LLM's GetInputElements (parsed from sys_prompt and prompts)
	for varName := range c.GetInputElements() {
		v := c.GetParam(varName)
		if v == nil {
			continue
		}
		if s, ok := v.(string); ok && c.Canvas.IsReff(s) {
			c.SetInputValue(varName, c.Canvas.GetVariableValue(s))
		} else {
			c.SetInputValue(varName, v)
		}
		res[varName] = c.GetInputValue(varName)
	}
	return res
}

// preparePromptVariables prepares variables for prompt
// Python: _prepare_prompt_variables
func (c *LLM) preparePromptVariables() (string, []map[string]interface{}, map[string]interface{}) {
	// Python: First handle visual_files_var
	c.prepareVisualFiles()

	args := make(map[string]string)
	vars := c.GetInputElements()
	if len(c.Param.DebugInputs) > 0 {
		vars = c.Param.DebugInputs
	}

	for k, o := range vars {
		if om, ok := o.(map[string]interface{}); ok {
			val := om["value"]
			var strVal string
			if s, ok := val.(string); ok {
				strVal = s
			} else if val != nil {
				data, _ := json.Marshal(val)
				strVal = string(data)
			}
			args[k] = strVal
			c.SetInputValue(k, strVal)
		}
	}

	// Get history messages (without last one)
	history := c.Canvas.GetHistory(c.Param.MessageHistoryWindowSize)
	var msg []map[string]interface{}
	if len(history) > 1 {
		msg = history[:len(history)-1]
	}

	// Build messages from prompts
	msg, sysPrompt := c.sysPromptAndMsg(msg, args)

	return sysPrompt, msg, nil
}

func (c *LLM) sysPromptAndMsg(msg []map[string]interface{}, args map[string]string) ([]map[string]interface{}, string) {
	for _, p := range c.param.Prompts {
		// Skip if last message has same role
		if len(msg) > 0 {
			if lastRole, ok := msg[len(msg)-1]["role"].(string); ok {
				if pRole, ok := p["role"].(string); ok && lastRole == pRole {
					continue
				}
			}
		}

		newP := make(map[string]interface{})
		for k, v := range p {
			newP[k] = v
		}

		if content, ok := newP["content"].(string); ok {
			newP["content"] = StringFormat(content, args)
		}
		msg = append(msg, newP)
	}

	return msg, StringFormat(c.param.SysPrompt, args)
}

// Invoke executes the LLM component
// Python: def _invoke_async(self, **kwargs)
func (c *LLM) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("LLM processing") {
		return c.outputAll(), nil
	}

	// Python: prompt, msg, _ = self._prepare_prompt_variables()
	sysPrompt, msg, _ := c.preparePromptVariables()

	// Python: Check if downstream has Message component
	// downstreams = self._canvas.get_component(self._id)["downstream"]
	// if any([self._canvas.get_component_obj(cid).component_name.lower() == "message" for cid in downstreams]):
	//     self.set_output("content", partial(self._stream_output_async, prompt, deepcopy(msg)))
	downstreams := c.GetDownstream()
	hasMessageDownstream := false
	for _, cid := range downstreams {
		if cpnName := c.Canvas.GetComponentName(cid); cpnName != "" {
			if strings.ToLower(cpnName) == "message" {
				hasMessageDownstream = true
				break
			}
		}
	}

	ex := c.ExceptionHandler()
	hasGoto := ex != nil && ex["goto"] != nil && ex["goto"] != ""

	if hasMessageDownstream && !hasGoto {
		// Set output as StreamFunc (lazy/streaming) - Python: partial(self._stream_output_async, prompt, deepcopy(msg))
		promptCopy := sysPrompt
		msgCopy := make([]map[string]interface{}, len(msg))
		for i, m := range msg {
			msgCopy[i] = make(map[string]interface{})
			for k, v := range m {
				msgCopy[i][k] = v
			}
		}

		// Create StreamFunc that will be executed by Message component
		// Python: self.set_output("content", partial(self._stream_output_async, prompt, deepcopy(msg)))
		streamFunc := StreamFunc(func() <-chan string {
			return c.streamOutputAsync(promptCopy, msgCopy)
		})
		c.SetOutput("content", streamFunc)
		return c.outputAll(), nil
	}

	// Non-streaming path: direct LLM call with retries
	// Python: for _ in range(self._param.max_retries + 1): ans = await self._generate_async(msg_fit)
	maxRetries := c.Param.MaxRetries
	if maxRetries < 0 {
		maxRetries = 0
	}

	var ans string
	var lastErr error

	for attempt := 0; attempt <= maxRetries; attempt++ {
		if c.CheckIfCanceled("LLM processing") {
			return c.outputAll(), nil
		}

		// Build messages with prompt
		msgFit := make([]map[string]interface{}, 0, len(msg)+1)
		if sysPrompt != "" {
			msgFit = append(msgFit, map[string]interface{}{
				"role":    "system",
				"content": sysPrompt,
			})
		}
		msgFit = append(msgFit, msg...)

		// Python: ans = await self._generate_async(msg_fit)
		ans, lastErr = c.generateAsync(ctx, msgFit, nil)
		if lastErr != nil {
			continue
		}

		// Python: if ans.find("**ERROR**") >= 0
		if strings.Contains(ans, "**ERROR**") {
			lastErr = nil // not an error object, but error in response
			continue
		}

		c.SetOutput("content", ans)
		return c.outputAll(), nil
	}

	// All retries failed
	if lastErr != nil || strings.Contains(ans, "**ERROR**") {
		if c.getExceptionDefaultValue() != "" {
			c.SetOutput("content", c.getExceptionDefaultValue())
		} else {
			errorMsg := ans
			if lastErr != nil {
				errorMsg = lastErr.Error()
			}
			c.SetOutput("_ERROR", errorMsg)
		}
	}

	return c.outputAll(), nil
}

// prepareVisualFiles prepares visual files variable if configured
// Python: _prepare_prompt_variables -> visual_files_var handling
func (c *LLM) prepareVisualFiles() {
	if c.param.VisualFilesVar == "" {
		return
	}

	// Python: self.imgs = self._canvas.get_variable_value(self._param.visual_files_var)
	imgsVal := c.Canvas.GetVariableValue(c.param.VisualFilesVar)
	if imgsVal == nil {
		c.imgs = []string{}
		return
	}

	// Filter to only data:image/ prefixed strings
	if imgSlice, ok := imgsVal.([]interface{}); ok {
		c.imgs = []string{}
		for _, img := range imgSlice {
			if s, ok := img.(string); ok {
				if len(s) >= 11 && s[:11] == "data:image/" {
					c.imgs = append(c.imgs, s)
				}
			}
		}
	}

	// Python: if self.imgs and llm_type == CHAT, switch to IMAGE2TEXT
	if len(c.imgs) > 0 && services.LLMIDToLLMType(c.param.LLMID) == services.LLMTypeChat {
		c.chatMdl = services.NewLLMBundle(c.Canvas.GetTenantID(), services.LLMTypeImage2Text, c.param.LLMID)
	}
}

// generate generates LLM response (sync version)
// Python: def _generate(self, msg: list[dict], **kwargs) -> str
func (c *LLM) generate(msg []map[string]interface{}, kwargs map[string]interface{}) (string, error) {
	if len(msg) == 0 {
		return "", nil
	}

	// Python: msg[0]["content"] is system, msg[1:] is history
	system := ""
	if content, ok := msg[0]["content"].(string); ok {
		system = content
	}
	history := msg[1:]
	genConf := c.param.GenConf()

	// Merge kwargs into genConf
	for k, v := range kwargs {
		genConf[k] = v
	}

	ctx := context.Background()

	// Python: if not self.imgs: return self.chat_mdl.chat(...)
	// else: return self.chat_mdl.chat(..., images=self.imgs)
	if len(c.imgs) > 0 {
		genConf["images"] = c.imgs
	}

	// Build messages in format expected by LLMBundle.Chat
	messages := make([]map[string]interface{}, 0, len(history)+1)
	if system != "" {
		messages = append(messages, map[string]interface{}{
			"role":    "system",
			"content": system,
		})
	}
	messages = append(messages, history...)

	return c.chatMdl.Chat(ctx, messages, genConf)
}

// generateAsync generates LLM response asynchronously
// Python: async def _generate_async(self, msg: list[dict], **kwargs) -> str
func (c *LLM) generateAsync(ctx context.Context, msg []map[string]interface{}, kwargs map[string]interface{}) (string, error) {
	// In Go, we just call the sync version since we don't have true async
	// Python: if not self.imgs and hasattr(self.chat_mdl, "async_chat"):
	//     return await self.chat_mdl.async_chat(msg[0]["content"], msg[1:], self._param.gen_conf(), **kwargs)
	return c.generate(msg, kwargs)
}

// generateStreamly generates LLM response with streaming
// Python: def _generate_streamly(self, msg: list[dict], **kwargs) -> Generator[str, None, None]
func (c *LLM) generateStreamly(msg []map[string]interface{}, kwargs map[string]interface{}) <-chan string {
	ch := make(chan string, 100)

	go func() {
		defer close(ch)

		if len(msg) == 0 {
			return
		}

		system := ""
		if content, ok := msg[0]["content"].(string); ok {
			system = content
		}
		history := msg[1:]
		genConf := c.param.GenConf()

		for k, v := range kwargs {
			genConf[k] = v
		}

		if len(c.imgs) > 0 {
			genConf["images"] = c.imgs
		}

		messages := make([]map[string]interface{}, 0, len(history)+1)
		if system != "" {
			messages = append(messages, map[string]interface{}{
				"role":    "system",
				"content": system,
			})
		}
		messages = append(messages, history...)

		ctx := context.Background()
		streamCh, err := c.chatMdl.ChatStream(ctx, messages, genConf)
		if err != nil {
			ch <- "**ERROR**: " + err.Error()
			return
		}

		// Python: delta logic for <think> tags handling
		ans := ""
		lastIdx := 0
		endswithThink := false

		for txt := range streamCh {
			ans += txt
			deltaAns := ans[lastIdx:]

			// Handle <think> tags like Python
			if strings.HasPrefix(deltaAns, "<think>") {
				lastIdx += len("<think>")
				ch <- "<think>"
			} else if idx := strings.Index(deltaAns, "<think>"); idx > 0 {
				ch <- deltaAns[:idx]
				lastIdx += idx
			} else if strings.HasSuffix(deltaAns, "</think>") {
				endswithThink = true
				lastIdx = len(ans)
			} else if endswithThink {
				endswithThink = false
				ch <- "</think>"
				lastIdx = len(ans)
			} else {
				lastIdx = len(ans)
				if strings.HasSuffix(ans, "</think>") {
					lastIdx -= len("</think>")
				}
				// Remove think tags from delta
				clean := regexp.MustCompile(`(<think>|</think>)`).ReplaceAllString(deltaAns, "")
				if clean != "" {
					ch <- clean
				}
			}
		}
	}()

	return ch
}

// streamOutputAsync streams output for Message component downstream
// Python: async def _stream_output_async(self, prompt, msg)
func (c *LLM) streamOutputAsync(prompt string, msg []map[string]interface{}) <-chan string {
	ch := make(chan string, 100)

	go func() {
		defer close(ch)

		// Build messages with prompt as first message
		messages := make([]map[string]interface{}, 0, len(msg)+1)
		if prompt != "" {
			messages = append(messages, map[string]interface{}{
				"role":    "system",
				"content": prompt,
			})
		}
		messages = append(messages, msg...)

		// Python: for ans in self.chat_mdl.async_chat_streamly(...):
		genConf := c.param.GenConf()
		if len(c.imgs) > 0 {
			genConf["images"] = c.imgs
		}

		ctx := context.Background()
		streamCh, err := c.chatMdl.ChatStream(ctx, messages, genConf)
		if err != nil {
			if c.getExceptionDefaultValue() != "" {
				c.SetOutput("content", c.getExceptionDefaultValue())
				ch <- c.getExceptionDefaultValue()
			} else {
				c.SetOutput("_ERROR", err.Error())
			}
			return
		}

		answer := ""
		lastIdx := 0
		endswithThink := false

		for ans := range streamCh {
			if c.CheckIfCanceled("LLM streaming") {
				return
			}

			// Python: if ans.find("**ERROR**") >= 0
			if strings.Contains(ans, "**ERROR**") {
				if c.getExceptionDefaultValue() != "" {
					c.SetOutput("content", c.getExceptionDefaultValue())
					ch <- c.getExceptionDefaultValue()
				} else {
					c.SetOutput("_ERROR", ans)
				}
				return
			}

			answer += ans
			deltaAns := answer[lastIdx:]

			// Handle <think> tags
			var toSend string
			if strings.HasPrefix(deltaAns, "<think>") {
				lastIdx += len("<think>")
				toSend = "<think>"
			} else if idx := strings.Index(deltaAns, "<think>"); idx > 0 {
				toSend = deltaAns[:idx]
				lastIdx += idx
			} else if strings.HasSuffix(deltaAns, "</think>") {
				endswithThink = true
				lastIdx = len(answer)
			} else if endswithThink {
				endswithThink = false
				toSend = "</think>"
				lastIdx = len(answer)
			} else {
				lastIdx = len(answer)
				if strings.HasSuffix(answer, "</think>") {
					lastIdx -= len("</think>")
				}
				toSend = regexp.MustCompile(`(<think>|</think>)`).ReplaceAllString(deltaAns, "")
			}

			if toSend != "" {
				ch <- toSend
			}
		}

		// Python: self.set_output("content", answer)
		c.SetOutput("content", answer)
	}()

	return ch
}

// generateSync generates LLM response synchronously (wrapper for backward compat)
// Python: self._generate_async or chat_mdl.chat
func (c *LLM) generateSync(prompt string, msg []map[string]interface{}) string {
	// Build messages with system prompt as first message
	messages := make([]map[string]interface{}, 0, len(msg)+1)
	if prompt != "" {
		messages = append(messages, map[string]interface{}{
			"role":    "system",
			"content": prompt,
		})
	}
	messages = append(messages, msg...)

	ans, err := c.generate(messages, nil)
	if err != nil {
		c.SetOutput("_ERROR", err.Error())
		return ""
	}

	return ans
}

// Thoughts returns the component's thinking status
func (c *LLM) Thoughts() string {
	_, msg, _ := c.preparePromptVariables()
	if len(msg) == 0 {
		return ""
	}
	lastMsg := msg[len(msg)-1]
	content, _ := lastMsg["content"].(string)
	content = regexp.MustCompile(`(User's query:|[\\]+)`).ReplaceAllString(content, "")
	return "⌛Give me a moment—starting from: \n\n" + content + "\n\nI'll figure out our best next move."
}

func (c *LLM) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}

// StringFormat helper is defined in base.go but we need it here too
func stringFormat(content string, kv map[string]string) string {
	result := content
	for k, v := range kv {
		pattern := regexp.MustCompile(`\{` + regexp.QuoteMeta(k) + `\}`)
		result = pattern.ReplaceAllString(result, v)
	}
	return result
}
