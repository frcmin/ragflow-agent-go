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
	"ragflow/common"
	"ragflow/rag/utils"
	"strings"
	"time"
)

// BeginParam defines parameters for the Begin component
type BeginParam struct {
	*ComponentParamBase
	Mode     string `json:"mode"`
	Prologue string `json:"prologue"`
}

// NewBeginParam creates a new BeginParam
func NewBeginParam() *ComponentParamBase {
	base := NewComponentParamBase()
	// Set default values
	base.Inputs["mode"] = "conversational"
	base.Inputs["prologue"] = "Hi! I'm your smart assistant. What can I do for you?"
	return base
}

// Check validates the parameters
func (p *BeginParam) Check() error {
	validModes := []interface{}{"conversational", "task"}
	return p.ComponentParamBase.CheckValidValue(p.Mode, "The 'mode' should be either `conversational` or `task`", validModes)
}

// Begin implements the Begin component
type Begin struct {
	*ComponentBase
	param *BeginParam
}

// NewBegin creates a new Begin component
func NewBegin(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &BeginParam{
		ComponentParamBase: param,
		Mode:               "conversational",
		Prologue:           "Hi! I'm your smart assistant. What can I do for you?",
	}

	// Load extended fields from param
	if v, ok := param.Inputs["mode"]; ok {
		if s, ok := v.(string); ok {
			extended.Mode = s
		}
	}
	if v, ok := param.Inputs["prologue"]; ok {
		if s, ok := v.(string); ok {
			extended.Prologue = s
		}
	}

	base := NewComponentBase(canvas, id, param, "Begin")
	return &Begin{
		ComponentBase: base,
		param:         extended,
	}
}

// GetInputForm returns the input form definition
func (c *Begin) GetInputForm() map[string]interface{} {
	return c.Param.Inputs
}

// Invoke executes the Begin component
func (c *Begin) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("Begin processing") {
		return c.outputAll(), nil
	}

	inputs, _ := kwargs["inputs"].(map[string]interface{})
	for k, v := range inputs {
		if c.CheckIfCanceled("Begin processing") {
			return c.outputAll(), nil
		}

		var outputVal interface{}
		if vm, ok := v.(map[string]interface{}); ok {
			if typeStr, ok := vm["type"].(string); ok && strings.Contains(strings.ToLower(typeStr), "file") {
				if optional, ok := vm["optional"].(bool); ok && optional && vm["value"] == nil {
					outputVal = nil
				} else {
					// TODO: Handle file service - FileService.get_files
					outputVal = vm["value"]
				}
			} else {
				outputVal = vm["value"]
			}
		} else {
			outputVal = v
		}

		c.SetOutput(k, outputVal)
		c.SetInputValue(k, outputVal)
	}

	// Check for special inputs - getnowdate and sys_memory_space
	if inputsMap, ok := c.param.Inputs["inputs"].(map[string]interface{}); ok && inputsMap != nil {
		if _, hasGetnowdate := inputsMap["getnowdate"]; hasGetnowdate {
			c.SetOutput("getnowdate", time.Now().Format("2006-01-02 15:04:05"))
		}
		if _, hasSysMemory := inputsMap["sys_memory_space"]; hasSysMemory {
			if inputsFromKwargs, ok := kwargs["inputs"].(map[string]interface{}); ok && inputsFromKwargs != nil {
				if sessionID, ok := inputsFromKwargs["session_id"].(string); ok && sessionID != "" {
					redis_key := common.SYSMEMERYSPACE + sessionID
					common.Infof("sys_memory_space GET: redis_key=%s", redis_key)
					sysMemorySpace, err := utils.GetRedisDB().Get(redis_key)
					common.Infof("sys_memory_space GET result: key=%s, value_len=%d, err=%v", redis_key, len(sysMemorySpace), err)
					if err == nil && sysMemorySpace != "" {
						c.SetOutput("sys_memory_space", sysMemorySpace)
					}
				}
			}
		}
	}
	return c.outputAll(), nil
}

// Thoughts returns the component's thinking status
func (c *Begin) Thoughts() string {
	return ""
}

// GetPrologue returns the prologue message
func (c *Begin) GetPrologue() string {
	return c.param.Prologue
}

// GetMode returns the mode
func (c *Begin) GetMode() string {
	return c.param.Mode
}

func (c *Begin) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}
