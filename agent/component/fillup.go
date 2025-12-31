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
)

// UserFillUpParam defines parameters for the UserFillUp component
type UserFillUpParam struct {
	*ComponentParamBase
	EnableTips bool   `json:"enable_tips"`
	Tips       string `json:"tips"`
}

// NewUserFillUpParam creates a new UserFillUpParam
func NewUserFillUpParam() *ComponentParamBase {
	base := NewComponentParamBase()
	_ = &UserFillUpParam{
		ComponentParamBase: base,
		EnableTips:         true,
		Tips:               "Please fill up the form",
	}
	// Copy extended fields back to base for serialization
	base.Inputs = make(map[string]interface{})
	return base
}

// Check validates the parameters
func (p *UserFillUpParam) Check() error {
	return nil
}

// UserFillUp implements the UserFillUp component
type UserFillUp struct {
	*ComponentBase
	param *UserFillUpParam
}

// NewUserFillUp creates a new UserFillUp component
func NewUserFillUp(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &UserFillUpParam{
		ComponentParamBase: param,
		EnableTips:         true,
		Tips:               "Please fill up the form",
	}

	// Load extended fields from param
	if v, ok := param.Inputs["enable_tips"]; ok {
		if b, ok := v.(bool); ok {
			extended.EnableTips = b
		}
	}
	if v, ok := param.Inputs["tips"]; ok {
		if s, ok := v.(string); ok {
			extended.Tips = s
		}
	}

	base := NewComponentBase(canvas, id, param, "UserFillUp")
	return &UserFillUp{
		ComponentBase: base,
		param:         extended,
	}
}

// Invoke executes the UserFillUp component
func (c *UserFillUp) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("UserFillUp processing") {
		return c.outputAll(), nil
	}

	if c.param.EnableTips {
		content := c.param.Tips
		for k, v := range c.GetInputElementsFromText(c.param.Tips) {
			var ans string
			if vm, ok := v.(map[string]interface{}); ok {
				val := vm["value"]
				switch vt := val.(type) {
				case string:
					ans = vt
				case []interface{}:
					strs := make([]string, len(vt))
					for i, item := range vt {
						strs[i] = toString(item)
					}
					ans = strings.Join(strs, ",")
				default:
					if val != nil {
						data, _ := json.Marshal(val)
						ans = string(data)
					}
				}
			}
			if ans == "" {
				ans = ""
			}
			pattern := regexp.MustCompile(`\{` + regexp.QuoteMeta(k) + `\}`)
			content = pattern.ReplaceAllString(content, ans)
		}
		c.SetOutput("tips", content)
	}

	if inputs, ok := kwargs["inputs"].(map[string]interface{}); ok {
		for k, v := range inputs {
			if c.CheckIfCanceled("UserFillUp processing") {
				return c.outputAll(), nil
			}

			var outputVal interface{}
			if vm, ok := v.(map[string]interface{}); ok {
				if typeStr, ok := vm["type"].(string); ok && strings.Contains(strings.ToLower(typeStr), "file") {
					if optional, ok := vm["optional"].(bool); ok && optional && vm["value"] == nil {
						outputVal = nil
					} else {
						// TODO: Handle file service
						outputVal = vm["value"]
					}
				} else {
					outputVal = vm["value"]
				}
			} else {
				outputVal = v
			}
			c.SetOutput(k, outputVal)
		}
	}

	return c.outputAll(), nil
}

// Thoughts returns the component's thinking status
func (c *UserFillUp) Thoughts() string {
	return "Waiting for your input..."
}

func (c *UserFillUp) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}

func toString(v interface{}) string {
	if s, ok := v.(string); ok {
		return s
	}
	data, _ := json.Marshal(v)
	return string(data)
}
