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
	"strconv"
	"strings"
	"time"
)

// SwitchCondition represents a condition in the switch
type SwitchCondition struct {
	LogicalOperator string                   `json:"logical_operator"`
	Items           []map[string]interface{} `json:"items"`
	To              []string                 `json:"to"`
}

// SwitchParam defines parameters for the Switch component
type SwitchParam struct {
	*ComponentParamBase
	Conditions []SwitchCondition `json:"conditions"`
	EndCpnIDs  []string          `json:"end_cpn_ids"`
	Operators  []string          `json:"operators"`
}

// NewSwitchParam creates a new SwitchParam
func NewSwitchParam() *ComponentParamBase {
	base := NewComponentParamBase()
	base.Inputs["conditions"] = []interface{}{}
	base.Inputs["end_cpn_ids"] = []interface{}{}
	return base
}

// Check validates the parameters
func (p *SwitchParam) Check() error {
	if err := p.ComponentParamBase.CheckEmpty(p.Conditions, "[Switch] conditions"); err != nil {
		return err
	}
	for _, cond := range p.Conditions {
		if len(cond.To) == 0 {
			return &ValidationError{Message: "[Switch] 'To' can not be empty!"}
		}
	}
	if err := p.ComponentParamBase.CheckEmpty(p.EndCpnIDs, "[Switch] the ELSE/Other destination can not be empty."); err != nil {
		return err
	}
	return nil
}

// ValidationError represents a validation error
type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

// Switch implements the Switch component
type Switch struct {
	*ComponentBase
	param *SwitchParam
}

// NewSwitch creates a new Switch component
func NewSwitch(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &SwitchParam{
		ComponentParamBase: param,
		Conditions:         []SwitchCondition{},
		EndCpnIDs:          []string{},
		Operators: []string{
			"contains", "not contains", "start with", "end with",
			"empty", "not empty", "=", "≠", ">", "<", "≥", "≤",
		},
	}

	// Load conditions from param
	if v, ok := param.Inputs["conditions"]; ok {
		if arr, ok := v.([]interface{}); ok {
			for _, item := range arr {
				if m, ok := item.(map[string]interface{}); ok {
					cond := SwitchCondition{}
					if lo, ok := m["logical_operator"].(string); ok {
						cond.LogicalOperator = lo
					}
					if items, ok := m["items"].([]interface{}); ok {
						for _, itm := range items {
							if im, ok := itm.(map[string]interface{}); ok {
								cond.Items = append(cond.Items, im)
							}
						}
					}
					if to, ok := m["to"].([]interface{}); ok {
						for _, t := range to {
							if ts, ok := t.(string); ok {
								cond.To = append(cond.To, ts)
							}
						}
					}
					extended.Conditions = append(extended.Conditions, cond)
				}
			}
		}
	}
	if v, ok := param.Inputs["end_cpn_ids"]; ok {
		if arr, ok := v.([]interface{}); ok {
			for _, item := range arr {
				if s, ok := item.(string); ok {
					extended.EndCpnIDs = append(extended.EndCpnIDs, s)
				}
			}
		}
	}

	base := NewComponentBase(canvas, id, param, "Switch")
	return &Switch{
		ComponentBase: base,
		param:         extended,
	}
}

// GetInputForm returns the input form definition
func (c *Switch) GetInputForm() map[string]interface{} {
	return map[string]interface{}{
		"urls": map[string]interface{}{
			"name": "URLs",
			"type": "line",
		},
	}
}

// Invoke executes the Switch component
func (c *Switch) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("Switch processing") {
		return c.outputAll(), nil
	}

	for _, cond := range c.param.Conditions {
		if c.CheckIfCanceled("Switch processing") {
			return c.outputAll(), nil
		}

		results := []bool{}
		for _, item := range cond.Items {
			if c.CheckIfCanceled("Switch processing") {
				return c.outputAll(), nil
			}

			cpnID, _ := item["cpn_id"].(string)
			if cpnID == "" {
				continue
			}

			cpnV := c.Canvas.GetVariableValue(cpnID)
			c.SetInputValue(cpnID, cpnV)

			operator, _ := item["operator"].(string)
			operatee := item["value"]

			// Convert operatee to float if cpnV is numeric
			if isNumeric(cpnV) {
				if opStr, ok := operatee.(string); ok {
					if f, err := strconv.ParseFloat(opStr, 64); err == nil {
						operatee = f
					}
				}
			}

			result := c.processOperator(cpnV, operator, operatee)
			results = append(results, result)

			// Short circuit for OR
			if cond.LogicalOperator != "and" && containsTrue(results) {
				c.setNextOutput(cond.To)
				return c.outputAll(), nil
			}
		}

		// Check AND condition
		if allTrue(results) {
			c.setNextOutput(cond.To)
			return c.outputAll(), nil
		}
	}

	// No condition matched, use default
	c.setNextOutput(c.param.EndCpnIDs)
	return c.outputAll(), nil
}

func (c *Switch) setNextOutput(cpnIDs []string) {
	names := make([]string, len(cpnIDs))
	for i, id := range cpnIDs {
		names[i] = c.Canvas.GetComponentName(id)
	}
	c.SetOutput("next", names)
	c.SetOutput("_next", cpnIDs)
}

// processOperator evaluates an operator condition
func (c *Switch) processOperator(input interface{}, operator string, value interface{}) bool {
	inputStr := toString(input)
	valueStr := toString(value)
	inputLower := strings.ToLower(inputStr)
	valueLower := strings.ToLower(valueStr)

	switch operator {
	case "contains":
		return strings.Contains(inputLower, valueLower)
	case "not contains":
		return !strings.Contains(inputLower, valueLower)
	case "start with":
		return strings.HasPrefix(inputLower, valueLower)
	case "end with":
		return strings.HasSuffix(inputLower, valueLower)
	case "empty":
		return inputStr == ""
	case "not empty":
		return inputStr != ""
	case "=":
		return input == value
	case "≠":
		return input != value
	case ">":
		return compareValues(input, value) > 0
	case "<":
		return compareValues(input, value) < 0
	case "≥":
		return compareValues(input, value) >= 0
	case "≤":
		return compareValues(input, value) <= 0
	default:
		return false
	}
}

func compareValues(a, b interface{}) int {
	aFloat, aOk := toFloat(a)
	bFloat, bOk := toFloat(b)
	if aOk && bOk {
		if aFloat < bFloat {
			return -1
		}
		if aFloat > bFloat {
			return 1
		}
		return 0
	}
	// String comparison
	aStr := toString(a)
	bStr := toString(b)
	return strings.Compare(aStr, bStr)
}

func toFloat(v interface{}) (float64, bool) {
	switch val := v.(type) {
	case float64:
		return val, true
	case float32:
		return float64(val), true
	case int:
		return float64(val), true
	case int64:
		return float64(val), true
	case string:
		if f, err := strconv.ParseFloat(val, 64); err == nil {
			return f, true
		}
	}
	return 0, false
}

func isNumeric(v interface{}) bool {
	_, ok := toFloat(v)
	return ok
}

func containsTrue(results []bool) bool {
	for _, r := range results {
		if r {
			return true
		}
	}
	return false
}

func allTrue(results []bool) bool {
	if len(results) == 0 {
		return false
	}
	for _, r := range results {
		if !r {
			return false
		}
	}
	return true
}

// Thoughts returns the component's thinking status
func (c *Switch) Thoughts() string {
	return "I'm weighing a few options and will pick the next step shortly."
}

func (c *Switch) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}
