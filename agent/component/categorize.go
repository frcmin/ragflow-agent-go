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
	"fmt"
	"regexp"
	"strings"
	"time"
)

// CategoryDescription represents a category with its description and examples
type CategoryDescription struct {
	Description string   `json:"description"`
	Examples    []string `json:"examples"`
	To          []string `json:"to"`
}

// CategorizeParam defines parameters for the Categorize component
type CategorizeParam struct {
	*ComponentParamBase
	LLMID               string                         `json:"llm_id"`
	CategoryDescription map[string]CategoryDescription `json:"category_description"`
	Query               string                         `json:"query"`
	SysPrompt           string                         `json:"sys_prompt"`
}

// NewCategorizeParam creates a new CategorizeParam
func NewCategorizeParam() *ComponentParamBase {
	base := NewComponentParamBase()
	base.MessageHistoryWindowSize = 1
	base.Inputs["llm_id"] = ""
	base.Inputs["category_description"] = map[string]interface{}{}
	base.Inputs["query"] = "sys.query"
	return base
}

// Check validates the parameters
func (p *CategorizeParam) Check() error {
	if err := p.ComponentParamBase.CheckPositiveInteger(p.MessageHistoryWindowSize, "[Categorize] Message window size > 0"); err != nil {
		return err
	}
	if err := p.ComponentParamBase.CheckEmpty(p.CategoryDescription, "[Categorize] Category examples"); err != nil {
		return err
	}
	for k, v := range p.CategoryDescription {
		if k == "" {
			return &ValidationError{Message: "[Categorize] Category name can not be empty!"}
		}
		if len(v.To) == 0 {
			return &ValidationError{Message: fmt.Sprintf("[Categorize] 'To' of category %s can not be empty!", k)}
		}
	}
	return nil
}

// updatePrompt updates the system prompt based on categories
func (p *CategorizeParam) updatePrompt() {
	var cateLines []string
	for c, desc := range p.CategoryDescription {
		for _, line := range desc.Examples {
			if line == "" {
				continue
			}
			line = regexp.MustCompile(`\n`).ReplaceAllString(line, "    ")
			cateLines = append(cateLines, fmt.Sprintf("USER: \"%s\" → %s", line, c))
		}
	}

	var descriptions []string
	for c, desc := range p.CategoryDescription {
		if desc.Description != "" {
			descriptions = append(descriptions, fmt.Sprintf("\n------\nCategory: %s\nDescription: %s", c, desc.Description))
		}
	}

	categories := make([]string, 0, len(p.CategoryDescription))
	for c := range p.CategoryDescription {
		categories = append(categories, c)
	}

	p.SysPrompt = fmt.Sprintf(`
You are an advanced classification system that categorizes user questions into specific types. Analyze the input question and classify it into ONE of the following categories:
 - %s

Here's description of each category:
 - %s

---- Instructions ----
 - Consider both explicit mentions and implied context
 - Prioritize the most specific applicable category
 - Return only the category name without explanations
 - Use "Other" only when no other category fits
`, strings.Join(categories, "\n - "), strings.Join(descriptions, "\n"))

	if len(cateLines) > 0 {
		p.SysPrompt += fmt.Sprintf(`
---- Examples ----
%s
`, strings.Join(cateLines, "\n"))
	}
}

// Categorize implements the Categorize component
type Categorize struct {
	*ComponentBase
	param *CategorizeParam
}

// NewCategorize creates a new Categorize component
func NewCategorize(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &CategorizeParam{
		ComponentParamBase:  param,
		CategoryDescription: make(map[string]CategoryDescription),
		Query:               "sys.query",
	}

	// Load extended fields from param
	if v, ok := param.Inputs["llm_id"]; ok {
		if s, ok := v.(string); ok {
			extended.LLMID = s
		}
	}
	if v, ok := param.Inputs["query"]; ok {
		if s, ok := v.(string); ok {
			extended.Query = s
		}
	}
	if v, ok := param.Inputs["category_description"]; ok {
		if m, ok := v.(map[string]interface{}); ok {
			for k, val := range m {
				if vm, ok := val.(map[string]interface{}); ok {
					cd := CategoryDescription{}
					if desc, ok := vm["description"].(string); ok {
						cd.Description = desc
					}
					if examples, ok := vm["examples"].([]interface{}); ok {
						for _, ex := range examples {
							if exStr, ok := ex.(string); ok {
								cd.Examples = append(cd.Examples, exStr)
							}
						}
					}
					if to, ok := vm["to"].([]interface{}); ok {
						for _, t := range to {
							if tStr, ok := t.(string); ok {
								cd.To = append(cd.To, tStr)
							}
						}
					}
					extended.CategoryDescription[k] = cd
				}
			}
		}
	}

	extended.updatePrompt()

	base := NewComponentBase(canvas, id, param, "Categorize")
	return &Categorize{
		ComponentBase: base,
		param:         extended,
	}
}

// GetInputForm returns the input form definition
func (c *Categorize) GetInputForm() map[string]interface{} {
	return map[string]interface{}{
		"query": map[string]interface{}{
			"type": "line",
			"name": "Query",
		},
	}
}

// Invoke executes the Categorize component
func (c *Categorize) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("Categorize processing") {
		return c.outputAll(), nil
	}

	// Get message history
	msg := c.Canvas.GetHistory(c.Param.MessageHistoryWindowSize)
	if len(msg) == 0 {
		msg = []map[string]interface{}{{"role": "user", "content": ""}}
	}

	// Get query
	var query string
	if q, ok := kwargs["sys.query"]; ok {
		if s, ok := q.(string); ok {
			query = s
			c.SetInputValue("sys.query", query)
		}
	} else {
		queryVal := c.Canvas.GetVariableValue(c.param.Query)
		if s, ok := queryVal.(string); ok {
			query = s
		}
		c.SetInputValue(c.param.Query, query)
	}

	// Update last message content
	if len(msg) > 0 {
		msg[len(msg)-1]["content"] = query
	}

	c.param.updatePrompt()

	// Build user prompt
	var parts []string
	for _, m := range msg {
		role := strings.ToUpper(m["role"].(string))
		content := regexp.MustCompile(`\n`).ReplaceAllString(m["content"].(string), "")
		parts = append(parts, fmt.Sprintf("%s: \"%s\"", role, content))
	}

	userPrompt := fmt.Sprintf(`
---- Real Data ----
%s →
`, strings.Join(parts, " | "))

	if c.CheckIfCanceled("Categorize processing") {
		return c.outputAll(), nil
	}

	// TODO: Actual LLM call would go here
	// For now, use the first category as default
	var maxCategory string
	var cpnIDs []string
	for k, v := range c.param.CategoryDescription {
		maxCategory = k
		cpnIDs = v.To
		break
	}

	// Simulated classification based on query content matching
	categoryCounts := make(map[string]int)
	for k := range c.param.CategoryDescription {
		count := strings.Count(strings.ToLower(query+userPrompt), strings.ToLower(k))
		categoryCounts[k] = count
	}

	// Find category with highest count
	maxCount := 0
	for k, count := range categoryCounts {
		if count > maxCount {
			maxCount = count
			maxCategory = k
			cpnIDs = c.param.CategoryDescription[k].To
		}
	}

	c.SetOutput("category_name", maxCategory)
	c.SetOutput("_next", cpnIDs)

	return c.outputAll(), nil
}

// Thoughts returns the component's thinking status
func (c *Categorize) Thoughts() string {
	categories := make([]string, 0, len(c.param.CategoryDescription))
	for k := range c.param.CategoryDescription {
		categories = append(categories, fmt.Sprintf("`%s`", k))
	}
	return fmt.Sprintf("Which should it falls into %s? ...", strings.Join(categories, ","))
}

func (c *Categorize) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}
