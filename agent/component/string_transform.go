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
)

// StringTransformParam defines parameters for the StringTransform component
type StringTransformParam struct {
	*ComponentParamBase
	Method     string   `json:"method"`
	Script     string   `json:"script"`
	SplitRef   string   `json:"split_ref"`
	Delimiters []string `json:"delimiters"`
}

// NewStringTransformParam creates a new StringTransformParam
func NewStringTransformParam() *ComponentParamBase {
	base := NewComponentParamBase()
	base.Inputs["method"] = "split"
	base.Inputs["script"] = ""
	base.Inputs["split_ref"] = ""
	base.Inputs["delimiters"] = []interface{}{","}
	base.Outputs["result"] = map[string]interface{}{
		"value": "",
		"type":  "string",
	}
	return base
}

// Check validates the parameters
func (p *StringTransformParam) Check() error {
	validMethods := []string{"split", "merge"}
	isValid := false
	for _, m := range validMethods {
		if p.Method == m {
			isValid = true
			break
		}
	}
	if !isValid {
		return &ValidationError{Message: fmt.Sprintf("[StringTransform] unsupported method: %s", p.Method)}
	}
	if len(p.Delimiters) == 0 {
		return &ValidationError{Message: "[StringTransform] delimiters cannot be empty"}
	}
	return nil
}

// StringTransform implements the StringTransform component
type StringTransform struct {
	*ComponentBase
	param *StringTransformParam
}

// NewStringTransform creates a new StringTransform component
func NewStringTransform(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &StringTransformParam{
		ComponentParamBase: param,
		Method:             "split",
		Script:             "",
		SplitRef:           "",
		Delimiters:         []string{","},
	}

	// Load method from param
	if v, ok := param.Inputs["method"].(string); ok {
		extended.Method = v
	}

	// Load script
	if v, ok := param.Inputs["script"].(string); ok {
		extended.Script = v
	}

	// Load split_ref
	if v, ok := param.Inputs["split_ref"].(string); ok {
		extended.SplitRef = v
	}

	// Load delimiters
	if v, ok := param.Inputs["delimiters"].([]interface{}); ok {
		extended.Delimiters = []string{}
		for _, item := range v {
			if s, ok := item.(string); ok {
				extended.Delimiters = append(extended.Delimiters, s)
			}
		}
	} else if v, ok := param.Inputs["delimiters"].([]string); ok {
		extended.Delimiters = v
	}

	base := NewComponentBase(canvas, id, param, "StringTransform")
	return &StringTransform{
		ComponentBase: base,
		param:         extended,
	}
}

// GetInputForm returns the input form definition
func (c *StringTransform) GetInputForm() map[string]interface{} {
	if c.param.Method == "split" {
		return map[string]interface{}{
			"line": map[string]interface{}{
				"name": "String",
				"type": "line",
			},
		}
	}
	result := make(map[string]interface{})
	elements := c.GetInputElementsFromText(c.param.Script)
	for k, o := range elements {
		if oMap, ok := o.(map[string]interface{}); ok {
			result[k] = map[string]interface{}{
				"name": oMap["name"],
				"type": "line",
			}
		}
	}
	return result
}

// Invoke executes the StringTransform component
func (c *StringTransform) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("StringTransform processing") {
		return c.outputAll(), nil
	}

	if c.param.Method == "split" {
		line, _ := kwargs["line"].(string)
		c.split(line)
	} else {
		c.merge(kwargs)
	}

	return c.outputAll(), nil
}

// split splits a string by delimiters
func (c *StringTransform) split(line string) {
	if c.CheckIfCanceled("StringTransform split processing") {
		return
	}

	var varValue string
	if line == "" {
		// Get from variable reference
		v := c.Canvas.GetVariableValue(c.param.SplitRef)
		if v != nil {
			if s, ok := v.(string); ok {
				varValue = s
			}
		}
	} else {
		varValue = line
	}
	c.SetInputValue(c.param.SplitRef, varValue)

	// Build regex pattern for splitting
	escapedDelimiters := make([]string, len(c.param.Delimiters))
	for i, d := range c.param.Delimiters {
		escapedDelimiters[i] = regexp.QuoteMeta(d)
	}
	pattern := strings.Join(escapedDelimiters, "|")

	// Split and keep only non-delimiter parts (even indices)
	re := regexp.MustCompile("(" + pattern + ")")
	parts := re.Split(varValue, -1)

	// Convert to interface slice
	result := make([]interface{}, len(parts))
	for i, p := range parts {
		result[i] = p
	}

	c.SetOutput("result", result)
}

// merge merges variables into a script template
func (c *StringTransform) merge(kwargs map[string]interface{}) {
	if c.CheckIfCanceled("StringTransform merge processing") {
		return
	}

	script := c.param.Script
	delimiter := ","
	if len(c.param.Delimiters) > 0 {
		delimiter = c.param.Delimiters[0]
	}

	script, mergeKwargs := c.getKwargs(script, kwargs, delimiter)

	// Check if it's a Jinja2 template and process
	if c.isJinja2(script) {
		// Simple Jinja2-like variable replacement {{ var }}
		jinja2Pattern := regexp.MustCompile(`\{\{\s*(\w+)\s*\}\}`)
		script = jinja2Pattern.ReplaceAllStringFunc(script, func(match string) string {
			m := jinja2Pattern.FindStringSubmatch(match)
			if len(m) > 1 {
				varName := m[1]
				if val, ok := mergeKwargs[varName]; ok {
					return toString(val)
				}
			}
			return match
		})
	}

	// Replace {var} patterns
	for k, v := range mergeKwargs {
		if v == nil {
			v = ""
		}
		// Escape special regex characters in key
		escapedKey := regexp.QuoteMeta(k)
		re := regexp.MustCompile(escapedKey)
		script = re.ReplaceAllString(script, toString(v))
	}

	c.SetOutput("result", script)
}

// getKwargs extracts kwargs from script and converts values
func (c *StringTransform) getKwargs(script string, kwargs map[string]interface{}, delimiter string) (string, map[string]interface{}) {
	elements := c.GetInputElementsFromText(script)

	for k, elem := range elements {
		if _, exists := kwargs[k]; exists {
			continue
		}

		var val interface{}
		if elemMap, ok := elem.(map[string]interface{}); ok {
			val = elemMap["value"]
		}

		var ans string
		if val == nil {
			ans = ""
		} else if list, ok := val.([]interface{}); ok && delimiter != "" {
			parts := make([]string, len(list))
			for i, item := range list {
				parts[i] = toString(item)
			}
			ans = strings.Join(parts, delimiter)
		} else if s, ok := val.(string); ok {
			ans = s
		} else {
			// Try JSON encoding
			if jsonBytes, err := json.Marshal(val); err == nil {
				ans = string(jsonBytes)
			}
		}
		kwargs[k] = ans
		c.SetInputValue(k, ans)
	}

	// Normalize keys (replace @:. with _) and update script
	normalizedKwargs := make(map[string]interface{})
	for n, v := range kwargs {
		normalizedN := regexp.MustCompile(`[@:.]`).ReplaceAllString(n, "_")
		// Replace {n} with normalized version in script
		escapedN := regexp.QuoteMeta(n)
		script = regexp.MustCompile(`\{`+escapedN+`\}`).ReplaceAllString(script, normalizedN)
		normalizedKwargs[normalizedN] = v
	}

	return script, normalizedKwargs
}

// isJinja2 checks if content contains Jinja2 template syntax
func (c *StringTransform) isJinja2(content string) bool {
	patterns := []string{
		`\{%.*%\}`,
		`\{\{`,
		`\}\}`,
	}
	for _, p := range patterns {
		if matched, _ := regexp.MatchString(p, content); matched {
			return true
		}
	}
	return false
}

// Thoughts returns the component's thinking status
func (c *StringTransform) Thoughts() string {
	return fmt.Sprintf("It's %sing.", c.param.Method)
}

func (c *StringTransform) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}
