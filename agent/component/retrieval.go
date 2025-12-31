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
	"ragflow/agent/tools"
	"ragflow/common"
)

// Retrieval wraps tools.Retrieval as a component
type Retrieval struct {
	*ComponentBase
	toolRetrieval *tools.Retrieval
	toolParam     *tools.RetrievalParam
}

// NewRetrieval creates a new Retrieval component
// Wraps tools.NewRetrieval with adapter pattern
func NewRetrieval(canvas CanvasInterface, id string, param *ComponentParamBase) *Retrieval {
	// Create tool param and update from component param
	toolParam := tools.NewRetrievalParam()
	if param != nil && param.Inputs != nil {
		//common.Debugf("[Retrieval] param.Inputs: %v", param.Inputs)
		if kbIDs, ok := param.Inputs["kb_ids"]; ok {
			common.Debugf("[Retrieval] kb_ids from Inputs: %v (type: %T)", kbIDs, kbIDs)
		} else {
			common.Debugf("[Retrieval] kb_ids NOT found in Inputs")
		}
		toolParam.Update(param.Inputs)
		//common.Debugf("[Retrieval] After Update, toolParam.KbIDs: %v", toolParam.KbIDs)
	} else {
		common.Debugf("[Retrieval] param is nil or param.Inputs is nil")
	}

	// Create canvas adapter to bridge CanvasInterface -> ToolCanvasInterface
	adapter := &toolCanvasAdapter{canvas: canvas}

	// Create the underlying tool
	toolRetrieval := tools.NewRetrieval(adapter, id, toolParam)

	return &Retrieval{
		ComponentBase: NewComponentBase(canvas, id, param, "Retrieval"),
		toolRetrieval: toolRetrieval,
		toolParam:     toolParam,
	}
}

// NewRetrievalParam creates a new RetrievalParam for component registry
func NewRetrievalParam() *ComponentParamBase {
	toolParam := tools.NewRetrievalParam()
	base := NewComponentParamBase()
	base.Inputs = toolParam.Inputs
	base.Outputs = toolParam.Outputs
	base.Description = toolParam.Description
	return base
}

// Invoke executes the retrieval component
func (r *Retrieval) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	// Delegate to the underlying tool
	result, err := r.toolRetrieval.Invoke(ctx, kwargs)

	// Copy outputs to component outputs
	for k, v := range result {
		r.SetOutput(k, v)
	}

	return result, err
}

// Thoughts returns the current thinking status
func (r *Retrieval) Thoughts() string {
	return r.toolRetrieval.Thoughts()
}

// GetComponentName returns the component name
func (r *Retrieval) GetComponentName() string {
	return "Retrieval"
}

// GetInput gets input values - retrieval uses toolParam inputs
// Python: def get_input(self, key=None)
func (r *Retrieval) GetInput(key string) interface{} {
	if key != "" {
		if r.toolParam.Inputs != nil {
			if inp, ok := r.toolParam.Inputs[key].(map[string]interface{}); ok {
				return inp["value"]
			}
			return r.toolParam.Inputs[key]
		}
		return nil
	}

	res := make(map[string]interface{})
	for varName, v := range r.toolParam.Inputs {
		if v == nil {
			continue
		}
		// Check if value is a reference
		if s, ok := v.(string); ok && r.Canvas.IsReff(s) {
			res[varName] = r.Canvas.GetVariableValue(s)
		} else if inp, ok := v.(map[string]interface{}); ok {
			// Handle {"value": ...} structure
			if val, exists := inp["value"]; exists {
				if s, ok := val.(string); ok && r.Canvas.IsReff(s) {
					res[varName] = r.Canvas.GetVariableValue(s)
				} else {
					res[varName] = val
				}
			}
		} else {
			res[varName] = v
		}
	}
	return res
}

// GetInputElements returns input elements
func (r *Retrieval) GetInputElements() map[string]interface{} {
	return r.toolParam.Inputs
}
