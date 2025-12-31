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
	"math/rand"
	"regexp"
	"strings"
	"time"
)

// MessageParam defines parameters for the Message component
type MessageParam struct {
	*ComponentParamBase
	Content      []string `json:"content"`
	Stream       bool     `json:"stream"`
	OutputFormat string   `json:"output_format"`
	AutoPlay     bool     `json:"auto_play"`
}

// NewMessageParam creates a new MessageParam
func NewMessageParam() *ComponentParamBase {
	base := NewComponentParamBase()
	base.Inputs["content"] = []interface{}{}
	base.Inputs["stream"] = true
	base.Inputs["output_format"] = ""
	base.Inputs["auto_play"] = false
	base.Outputs["content"] = map[string]interface{}{
		"type":  "str",
		"value": nil,
	}
	return base
}

// Check validates the parameters
func (p *MessageParam) Check() error {
	if err := p.ComponentParamBase.CheckEmpty(p.Content, "[Message] Content"); err != nil {
		return err
	}
	if err := p.ComponentParamBase.CheckBoolean(p.Stream, "[Message] stream"); err != nil {
		return err
	}
	return nil
}

// Message implements the Message component
type Message struct {
	*ComponentBase
	param *MessageParam
}

// NewMessage creates a new Message component
func NewMessage(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &MessageParam{
		ComponentParamBase: param,
		Content:            []string{},
		Stream:             true,
		OutputFormat:       "",
		AutoPlay:           false,
	}

	// Load extended fields from param
	if v, ok := param.Inputs["content"]; ok {
		if arr, ok := v.([]interface{}); ok {
			for _, item := range arr {
				if s, ok := item.(string); ok {
					extended.Content = append(extended.Content, s)
				}
			}
		}
	}
	if v, ok := param.Inputs["stream"]; ok {
		if b, ok := v.(bool); ok {
			extended.Stream = b
		}
	}
	if v, ok := param.Inputs["output_format"]; ok {
		if s, ok := v.(string); ok {
			extended.OutputFormat = s
		}
	}
	if v, ok := param.Inputs["auto_play"]; ok {
		if b, ok := v.(bool); ok {
			extended.AutoPlay = b
		}
	}

	base := NewComponentBase(canvas, id, param, "Message")
	return &Message{
		ComponentBase: base,
		param:         extended,
	}
}

// GetInputElements returns input elements from content text
// Python: def get_input_elements(self): return self.get_input_elements_from_text("".join(self._param.content))
func (c *Message) GetInputElements() map[string]interface{} {
	contentStr := strings.Join(c.param.Content, "")
	return c.GetInputElementsFromText(contentStr)
}

// GetInput gets input values - overrides ComponentBase to use Message's GetInputElements
// Python: def get_input(self, key=None)
func (c *Message) GetInput(key string) interface{} {
	if key != "" {
		if inp, ok := c.Param.Inputs[key].(map[string]interface{}); ok {
			return inp["value"]
		}
		return nil
	}

	res := make(map[string]interface{})
	// Use Message's GetInputElements (parsed from content text)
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

// isJinja2 checks if content contains Jinja2 template syntax
func (c *Message) isJinja2(content string) bool {
	patterns := []string{`\{%.*%\}`, `\{\{`, `\}\}`}
	for _, p := range patterns {
		if matched, _ := regexp.MatchString(p, content); matched {
			return true
		}
	}
	return false
}

// getKwargs gets kwargs from script
func (c *Message) getKwargs(script string, kwargs map[string]string, delimiter string) (string, map[string]string) {
	if kwargs == nil {
		kwargs = make(map[string]string)
	}

	for k, v := range c.GetInputElementsFromText(script) {
		if _, exists := kwargs[k]; exists {
			continue
		}

		var ans string
		if vm, ok := v.(map[string]interface{}); ok {
			val := vm["value"]
			switch vt := val.(type) {
			case string:
				ans = vt
			case []interface{}:
				if delimiter != "" {
					strs := make([]string, len(vt))
					for i, item := range vt {
						strs[i] = toString(item)
					}
					ans = strings.Join(strs, delimiter)
				} else {
					data, _ := json.Marshal(vt)
					ans = string(data)
				}
			default:
				if val != nil {
					data, _ := json.Marshal(val)
					ans = string(data)
				}
			}
		}
		kwargs[k] = ans
		c.SetInputValue(k, ans)
	}

	// Replace variable names with safe versions for template rendering
	result := script
	newKwargs := make(map[string]string)
	for n, v := range kwargs {
		newN := regexp.MustCompile(`[@:.]`).ReplaceAllString(n, "_")
		result = regexp.MustCompile(`\{`+regexp.QuoteMeta(n)+`\}`).ReplaceAllString(result, newN)
		newKwargs[newN] = v
	}
	return result, newKwargs
}

// Invoke executes the Message component
func (c *Message) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("Message processing") {
		return c.outputAll(), nil
	}

	if len(c.param.Content) == 0 {
		c.SetOutput("content", "")
		return c.outputAll(), nil
	}

	// Select random content
	randIdx := rand.Intn(len(c.param.Content))
	randCnt := c.param.Content[randIdx]

	// For streaming without Jinja2, set up streaming output like Python's partial(self._stream, rand_cnt)
	if c.param.Stream && !c.isJinja2(randCnt) {
		// Set output as StreamFunc (channel-based) for true streaming
		// Python: self.set_output("content", partial(self._stream, rand_cnt))
		streamFn := c.createStreamFuncAsync(randCnt)
		c.SetOutput("content", streamFn)
		return c.outputAll(), nil
	}

	// Process with Jinja2-like template
	processedScript, processedKwargs := c.getKwargs(randCnt, nil, "")

	// Simple template rendering (basic replacement)
	content := processedScript
	for k, v := range processedKwargs {
		content = strings.ReplaceAll(content, "{{"+k+"}}", v)
		content = strings.ReplaceAll(content, "{{ "+k+" }}", v)
	}

	if c.CheckIfCanceled("Message processing") {
		return c.outputAll(), nil
	}

	c.SetOutput("content", content)
	return c.outputAll(), nil
}

// createStreamFunc creates a StreamFuncSync that processes content with variable resolution
// This mirrors Python's partial(self._stream, rand_cnt) but synchronous
func (c *Message) createStreamFunc(randCnt string) StreamFuncSync {
	return func() string {
		return c.streamContentSync(randCnt)
	}
}

// createStreamFuncAsync creates a StreamFunc (channel-based) for true streaming
// Python: async def _stream(self, rand_cnt:str): with yield
func (c *Message) createStreamFuncAsync(randCnt string) StreamFunc {
	return func() <-chan string {
		ch := make(chan string, 100)
		go c.streamContentAsync(randCnt, ch)
		return ch
	}
}

// streamContentAsync streams content chunks through channel like Python's _stream
// Python: async def _stream(self, rand_cnt) with yield statements
func (c *Message) streamContentAsync(randCnt string, ch chan<- string) {
	defer close(ch)

	re := regexp.MustCompile(VariableRefPattern)
	var allContent strings.Builder
	lastEnd := 0
	cache := make(map[string]string)

	matches := re.FindAllStringSubmatchIndex(randCnt, -1)

	for _, match := range matches {
		if c.CheckIfCanceled("Message streaming") {
			return
		}

		// Yield content before the match (Python: yield rand_cnt[s: r.start()])
		beforeMatch := randCnt[lastEnd:match[0]]
		if beforeMatch != "" {
			allContent.WriteString(beforeMatch)
			ch <- beforeMatch
		}
		lastEnd = match[1]

		// Get the expression (group 1)
		exp := randCnt[match[2]:match[3]]

		// Check cache first (Python: if exp in cache: yield cache[exp])
		if cached, ok := cache[exp]; ok {
			allContent.WriteString(cached)
			ch <- cached
			continue
		}

		// Get variable value (Python: v = self._canvas.get_variable_value(exp))
		v := c.Canvas.GetVariableValue(exp)
		if v == nil {
			v = ""
		}

		// Handle StreamFunc - yield each chunk as it comes (Python: for t in iter_obj: yield t)
		if streamFn, ok := v.(StreamFunc); ok {
			var cnt strings.Builder
			for chunk := range streamFn() {
				if c.CheckIfCanceled("Message streaming") {
					return
				}
				allContent.WriteString(chunk)
				cnt.WriteString(chunk)
				ch <- chunk // Yield each chunk immediately!
			}
			c.SetInputValue(exp, cnt.String())
			cache[exp] = cnt.String()
			continue
		}

		// Handle StreamFuncSync
		if streamFn, ok := v.(StreamFuncSync); ok {
			result := streamFn()
			allContent.WriteString(result)
			ch <- result
			c.SetInputValue(exp, result)
			cache[exp] = result
			continue
		}

		// Handle regular string or convert to string
		var result string
		if s, ok := v.(string); ok {
			result = s
		} else {
			data, err := json.Marshal(v)
			if err != nil {
				result = fmt.Sprintf("%v", v)
			} else {
				result = string(data)
			}
		}

		allContent.WriteString(result)
		ch <- result // Python: yield v
		c.SetInputValue(exp, result)
		cache[exp] = result
	}

	// Yield remaining content after last match (Python: yield rand_cnt[s:])
	if lastEnd < len(randCnt) {
		if c.CheckIfCanceled("Message streaming") {
			return
		}
		remaining := randCnt[lastEnd:]
		allContent.WriteString(remaining)
		ch <- remaining
	}

	// Set final output (Python: self.set_output("content", all_content))
	finalContent := allContent.String()
	c.SetOutput("content", finalContent)
	c.convertContent(finalContent)
}

// streamContentSync processes content synchronously (collects all at once)
// Used for non-streaming or fallback scenarios
func (c *Message) streamContentSync(randCnt string) string {
	re := regexp.MustCompile(VariableRefPattern)
	var allContent strings.Builder
	lastEnd := 0
	cache := make(map[string]string)

	for _, match := range re.FindAllStringSubmatchIndex(randCnt, -1) {
		if c.CheckIfCanceled("Message streaming") {
			return allContent.String()
		}

		// Add content before the match
		allContent.WriteString(randCnt[lastEnd:match[0]])
		lastEnd = match[1]

		// Get the expression (group 1)
		exp := randCnt[match[2]:match[3]]

		// Check cache first
		if cached, ok := cache[exp]; ok {
			allContent.WriteString(cached)
			continue
		}

		// Get variable value
		v := c.Canvas.GetVariableValue(exp)
		if v == nil {
			v = ""
		}

		var result string

		// Handle StreamFuncSync (like Python's partial)
		if streamFn, ok := v.(StreamFuncSync); ok {
			// Execute the stream function to get content
			result = streamFn()
			c.SetInputValue(exp, result)
		} else if streamFn, ok := v.(StreamFunc); ok {
			// Handle async StreamFunc - collect all from channel
			var sb strings.Builder
			for chunk := range streamFn() {
				if c.CheckIfCanceled("Message streaming") {
					break
				}
				sb.WriteString(chunk)
			}
			result = sb.String()
			c.SetInputValue(exp, result)
		} else if s, ok := v.(string); ok {
			result = s
			c.SetInputValue(exp, result)
		} else {
			// Convert to JSON string
			data, err := json.Marshal(v)
			if err != nil {
				result = fmt.Sprintf("%v", v)
			} else {
				result = string(data)
			}
			c.SetInputValue(exp, result)
		}

		allContent.WriteString(result)
		cache[exp] = result
	}

	// Add remaining content after last match
	if lastEnd < len(randCnt) {
		if c.CheckIfCanceled("Message streaming") {
			return allContent.String()
		}
		allContent.WriteString(randCnt[lastEnd:])
	}

	finalContent := allContent.String()
	c.SetOutput("content", finalContent)
	c.convertContent(finalContent)
	return finalContent
}

// convertContent converts content based on output format (like Python's _convert_content)
func (c *Message) convertContent(content string) {
	// TODO: Implement audio conversion if needed
	// Python: if self._param.output_format == 'audio': ...
}

// Thoughts returns the component's thinking status
func (c *Message) Thoughts() string {
	return ""
}

// GetAutoPlay returns the auto_play setting
func (c *Message) GetAutoPlay() bool {
	return c.param.AutoPlay
}

func (c *Message) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}
