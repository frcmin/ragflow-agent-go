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
	"time"
)

// WebhookParam defines parameters for the Webhook component
type WebhookParam struct {
	*ComponentParamBase
}

// NewWebhookParam creates a new WebhookParam
func NewWebhookParam() *ComponentParamBase {
	return NewComponentParamBase()
}

// Webhook implements the Webhook component
type Webhook struct {
	*ComponentBase
	param *WebhookParam
}

// NewWebhook creates a new Webhook component
func NewWebhook(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &WebhookParam{
		ComponentParamBase: param,
	}

	base := NewComponentBase(canvas, id, param, "Webhook")
	return &Webhook{
		ComponentBase: base,
		param:         extended,
	}
}

// Invoke executes the Webhook component
func (c *Webhook) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)
	// Webhook outputs are set externally by canvas when webhook payload is received
	return c.outputAll(), nil
}

// Thoughts returns the component's thinking status
func (c *Webhook) Thoughts() string {
	return "Waiting for webhook..."
}

func (c *Webhook) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}

// VariableAggregatorParam defines parameters for the VariableAggregator component
type VariableAggregatorParam struct {
	*ComponentParamBase
	Variables []string `json:"variables"`
}

// NewVariableAggregatorParam creates a new VariableAggregatorParam
func NewVariableAggregatorParam() *ComponentParamBase {
	base := NewComponentParamBase()
	base.Inputs["variables"] = []interface{}{}
	return base
}

// VariableAggregator implements the VariableAggregator component
type VariableAggregator struct {
	*ComponentBase
	param *VariableAggregatorParam
}

// NewVariableAggregator creates a new VariableAggregator component
func NewVariableAggregator(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &VariableAggregatorParam{
		ComponentParamBase: param,
	}

	if v, ok := param.Inputs["variables"]; ok {
		if arr, ok := v.([]interface{}); ok {
			for _, item := range arr {
				if s, ok := item.(string); ok {
					extended.Variables = append(extended.Variables, s)
				}
			}
		}
	}

	base := NewComponentBase(canvas, id, param, "VariableAggregator")
	return &VariableAggregator{
		ComponentBase: base,
		param:         extended,
	}
}

// Invoke executes the VariableAggregator component
func (c *VariableAggregator) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("VariableAggregator processing") {
		return c.outputAll(), nil
	}

	// Collect all variable values
	var result []interface{}
	for _, varRef := range c.param.Variables {
		val := c.Canvas.GetVariableValue(varRef)
		result = append(result, val)
	}

	c.SetOutput("result", result)

	return c.outputAll(), nil
}

// Thoughts returns the component's thinking status
func (c *VariableAggregator) Thoughts() string {
	return "Aggregating variables..."
}

func (c *VariableAggregator) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}

// VariableAssignerParam defines parameters for the VariableAssigner component
type VariableAssignerParam struct {
	*ComponentParamBase
	Assignments []map[string]interface{} `json:"assignments"`
}

// NewVariableAssignerParam creates a new VariableAssignerParam
func NewVariableAssignerParam() *ComponentParamBase {
	base := NewComponentParamBase()
	base.Inputs["assignments"] = []interface{}{}
	return base
}

// VariableAssigner implements the VariableAssigner component
type VariableAssigner struct {
	*ComponentBase
	param *VariableAssignerParam
}

// NewVariableAssigner creates a new VariableAssigner component
func NewVariableAssigner(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &VariableAssignerParam{
		ComponentParamBase: param,
	}

	if v, ok := param.Inputs["assignments"]; ok {
		if arr, ok := v.([]interface{}); ok {
			for _, item := range arr {
				if m, ok := item.(map[string]interface{}); ok {
					extended.Assignments = append(extended.Assignments, m)
				}
			}
		}
	}

	base := NewComponentBase(canvas, id, param, "VariableAssigner")
	return &VariableAssigner{
		ComponentBase: base,
		param:         extended,
	}
}

// Invoke executes the VariableAssigner component
func (c *VariableAssigner) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("VariableAssigner processing") {
		return c.outputAll(), nil
	}

	// Process assignments
	for _, assignment := range c.param.Assignments {
		target, _ := assignment["target"].(string)
		source, _ := assignment["source"].(string)

		if target != "" && source != "" {
			val := c.Canvas.GetVariableValue(source)
			c.Canvas.SetVariableValue(target, val)
		} else if target != "" {
			// Direct value assignment
			if value, ok := assignment["value"]; ok {
				c.Canvas.SetVariableValue(target, value)
			}
		}
	}

	return c.outputAll(), nil
}

// Thoughts returns the component's thinking status
func (c *VariableAssigner) Thoughts() string {
	return "Assigning variables..."
}

func (c *VariableAssigner) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}
