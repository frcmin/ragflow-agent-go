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
	"strconv"
	"strings"
	"time"
)

// FilterRule represents a filter rule for filtering values
type FilterRule struct {
	Key      string `json:"key"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
}

// UpdateItem represents an update item for append_or_update operation
type UpdateItem struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// RenameKeyPair represents a rename key pair
type RenameKeyPair struct {
	OldKey string `json:"old_key"`
	NewKey string `json:"new_key"`
}

// DataOperationsParam defines parameters for the DataOperations component
type DataOperationsParam struct {
	*ComponentParamBase
	Query        []string        `json:"query"`
	Operations   string          `json:"operations"`
	SelectKeys   []string        `json:"select_keys"`
	FilterValues []FilterRule    `json:"filter_values"`
	Updates      []UpdateItem    `json:"updates"`
	RemoveKeys   []string        `json:"remove_keys"`
	RenameKeys   []RenameKeyPair `json:"rename_keys"`
}

// NewDataOperationsParam creates a new DataOperationsParam
func NewDataOperationsParam() *ComponentParamBase {
	base := NewComponentParamBase()
	base.Inputs["query"] = []interface{}{}
	base.Inputs["operations"] = "literal_eval"
	base.Inputs["select_keys"] = []interface{}{}
	base.Inputs["filter_values"] = []interface{}{}
	base.Inputs["updates"] = []interface{}{}
	base.Inputs["remove_keys"] = []interface{}{}
	base.Inputs["rename_keys"] = []interface{}{}
	base.Outputs["result"] = map[string]interface{}{
		"value": []interface{}{},
		"type":  "Array of Object",
	}
	return base
}

// Check validates the parameters
func (p *DataOperationsParam) Check() error {
	validOps := []string{"select_keys", "literal_eval", "combine", "filter_values", "append_or_update", "remove_keys", "rename_keys"}
	isValid := false
	for _, op := range validOps {
		if p.Operations == op {
			isValid = true
			break
		}
	}
	if !isValid {
		return &ValidationError{Message: fmt.Sprintf("[DataOperations] unsupported operation: %s", p.Operations)}
	}
	return nil
}

// DataOperations implements the DataOperations component
type DataOperations struct {
	*ComponentBase
	param        *DataOperationsParam
	inputObjects []map[string]interface{}
}

// NewDataOperations creates a new DataOperations component
func NewDataOperations(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &DataOperationsParam{
		ComponentParamBase: param,
		Query:              []string{},
		Operations:         "literal_eval",
		SelectKeys:         []string{},
		FilterValues:       []FilterRule{},
		Updates:            []UpdateItem{},
		RemoveKeys:         []string{},
		RenameKeys:         []RenameKeyPair{},
	}

	// Load query from param
	if v, ok := param.Inputs["query"]; ok {
		extended.Query = toStringSlice(v)
	}

	// Load operations
	if v, ok := param.Inputs["operations"].(string); ok {
		extended.Operations = v
	}

	// Load select_keys
	if v, ok := param.Inputs["select_keys"]; ok {
		extended.SelectKeys = toStringSlice(v)
	}

	// Load filter_values
	if v, ok := param.Inputs["filter_values"].([]interface{}); ok {
		for _, item := range v {
			if m, ok := item.(map[string]interface{}); ok {
				rule := FilterRule{
					Key:      toString(m["key"]),
					Operator: toString(m["operator"]),
					Value:    toString(m["value"]),
				}
				extended.FilterValues = append(extended.FilterValues, rule)
			}
		}
	}

	// Load updates
	if v, ok := param.Inputs["updates"].([]interface{}); ok {
		for _, item := range v {
			if m, ok := item.(map[string]interface{}); ok {
				upd := UpdateItem{
					Key:   toString(m["key"]),
					Value: toString(m["value"]),
				}
				extended.Updates = append(extended.Updates, upd)
			}
		}
	}

	// Load remove_keys
	if v, ok := param.Inputs["remove_keys"]; ok {
		extended.RemoveKeys = toStringSlice(v)
	}

	// Load rename_keys
	if v, ok := param.Inputs["rename_keys"].([]interface{}); ok {
		for _, item := range v {
			if m, ok := item.(map[string]interface{}); ok {
				pair := RenameKeyPair{
					OldKey: toString(m["old_key"]),
					NewKey: toString(m["new_key"]),
				}
				extended.RenameKeys = append(extended.RenameKeys, pair)
			}
		}
	}

	base := NewComponentBase(canvas, id, param, "DataOperations")
	return &DataOperations{
		ComponentBase: base,
		param:         extended,
		inputObjects:  []map[string]interface{}{},
	}
}

// GetInputForm returns the input form definition
func (c *DataOperations) GetInputForm() map[string]interface{} {
	result := make(map[string]interface{})
	for _, inputItem := range c.param.Query {
		elements := c.GetInputElementsFromText(inputItem)
		for k, o := range elements {
			if oMap, ok := o.(map[string]interface{}); ok {
				result[k] = map[string]interface{}{
					"name": oMap["name"],
					"type": "line",
				}
			}
		}
	}
	return result
}

// Invoke executes the DataOperations component
func (c *DataOperations) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("DataOperations processing") {
		return c.outputAll(), nil
	}

	// Collect input objects
	c.inputObjects = []map[string]interface{}{}
	inputs := c.param.Query

	for _, inputRef := range inputs {
		inputObject := c.Canvas.GetVariableValue(inputRef)
		c.SetInputValue(inputRef, inputObject)

		if inputObject == nil {
			continue
		}

		switch v := inputObject.(type) {
		case map[string]interface{}:
			c.inputObjects = append(c.inputObjects, v)
		case []interface{}:
			for _, item := range v {
				if m, ok := item.(map[string]interface{}); ok {
					c.inputObjects = append(c.inputObjects, m)
				}
			}
		case []map[string]interface{}:
			c.inputObjects = append(c.inputObjects, v...)
		}
	}

	// Execute the selected operation
	switch c.param.Operations {
	case "select_keys":
		c.selectKeys()
	case "literal_eval", "recursive_eval":
		c.literalEval()
	case "combine":
		c.combine()
	case "filter_values":
		c.filterValues()
	case "append_or_update":
		c.appendOrUpdate()
	case "remove_keys":
		c.removeKeys()
	case "rename_keys":
		c.renameKeys()
	default:
		c.renameKeys()
	}

	return c.outputAll(), nil
}

// selectKeys filters objects to only include specified keys
func (c *DataOperations) selectKeys() {
	filterCriteria := c.param.SelectKeys
	results := make([]map[string]interface{}, 0, len(c.inputObjects))

	for _, dataDict := range c.inputObjects {
		filtered := make(map[string]interface{})
		for _, key := range filterCriteria {
			if value, exists := dataDict[key]; exists {
				filtered[key] = value
			}
		}
		results = append(results, filtered)
	}

	c.SetOutput("result", results)
}

// recursiveEval recursively evaluates string literals in data
func (c *DataOperations) recursiveEval(data interface{}) interface{} {
	switch v := data.(type) {
	case map[string]interface{}:
		result := make(map[string]interface{})
		for k, val := range v {
			result[k] = c.recursiveEval(val)
		}
		return result
	case []interface{}:
		result := make([]interface{}, len(v))
		for i, item := range v {
			result[i] = c.recursiveEval(item)
		}
		return result
	case string:
		trimmed := strings.TrimSpace(v)
		// Try to parse as JSON
		if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
			var parsed interface{}
			if err := json.Unmarshal([]byte(trimmed), &parsed); err == nil {
				return c.recursiveEval(parsed)
			}
		}
		// Try to parse as number
		if f, err := strconv.ParseFloat(trimmed, 64); err == nil {
			return f
		}
		// Try to parse as boolean
		if strings.ToLower(trimmed) == "true" {
			return true
		}
		if strings.ToLower(trimmed) == "false" {
			return false
		}
		if strings.ToLower(trimmed) == "none" || strings.ToLower(trimmed) == "null" {
			return nil
		}
		return v
	default:
		return data
	}
}

// literalEval evaluates string literals in input objects
func (c *DataOperations) literalEval() {
	c.SetOutput("result", c.recursiveEval(c.inputObjects))
}

// combine merges all input objects into a single object
func (c *DataOperations) combine() {
	result := make(map[string]interface{})

	for _, obj := range c.inputObjects {
		for key, value := range obj {
			if existing, exists := result[key]; !exists {
				result[key] = value
			} else if existingList, ok := existing.([]interface{}); ok {
				if valueList, ok := value.([]interface{}); ok {
					result[key] = append(existingList, valueList...)
				} else {
					result[key] = append(existingList, value)
				}
			} else {
				if valueList, ok := value.([]interface{}); ok {
					newList := []interface{}{existing}
					result[key] = append(newList, valueList...)
				} else {
					result[key] = []interface{}{existing, value}
				}
			}
		}
	}

	c.SetOutput("result", result)
}

// norm normalizes a value to string
func (c *DataOperations) norm(v interface{}) string {
	if v == nil {
		return ""
	}
	return toString(v)
}

// matchRule checks if an object matches a filter rule
func (c *DataOperations) matchRule(obj map[string]interface{}, rule FilterRule) bool {
	key := rule.Key
	op := strings.ToLower(rule.Operator)
	if op == "" {
		op = "equals"
	}

	target := c.norm(rule.Value)
	// Try to get variable value
	if varValue := c.Canvas.GetValueWithVariable(target); varValue != nil {
		if strVal, ok := varValue.(string); ok {
			target = strVal
		} else {
			target = toString(varValue)
		}
	}

	if _, exists := obj[key]; !exists {
		return false
	}

	val := c.norm(obj[key])

	switch op {
	case "=", "equals":
		return val == target
	case "≠", "not equals":
		return val != target
	case "contains":
		return strings.Contains(val, target)
	case "start with":
		return strings.HasPrefix(val, target)
	case "end with":
		return strings.HasSuffix(val, target)
	default:
		return false
	}
}

// filterValues filters objects based on rules
func (c *DataOperations) filterValues() {
	results := make([]map[string]interface{}, 0)
	rules := c.param.FilterValues

	for _, obj := range c.inputObjects {
		if len(rules) == 0 {
			results = append(results, obj)
			continue
		}

		// Check if all rules match
		allMatch := true
		for _, rule := range rules {
			if !c.matchRule(obj, rule) {
				allMatch = false
				break
			}
		}
		if allMatch {
			results = append(results, obj)
		}
	}

	c.SetOutput("result", results)
}

// appendOrUpdate adds or updates keys in objects
func (c *DataOperations) appendOrUpdate() {
	results := make([]map[string]interface{}, 0, len(c.inputObjects))
	updates := c.param.Updates

	for _, obj := range c.inputObjects {
		newObj := make(map[string]interface{})
		for k, v := range obj {
			newObj[k] = v
		}

		for _, item := range updates {
			key := strings.TrimSpace(item.Key)
			if key == "" {
				continue
			}
			value := item.Value
			if varValue := c.Canvas.GetValueWithVariable(value); varValue != nil {
				newObj[key] = varValue
			} else {
				newObj[key] = value
			}
		}
		results = append(results, newObj)
	}

	c.SetOutput("result", results)
}

// removeKeys removes specified keys from objects
func (c *DataOperations) removeKeys() {
	results := make([]map[string]interface{}, 0, len(c.inputObjects))
	removeKeys := c.param.RemoveKeys

	for _, obj := range c.inputObjects {
		newObj := make(map[string]interface{})
		for k, v := range obj {
			newObj[k] = v
		}

		for _, key := range removeKeys {
			delete(newObj, key)
		}
		results = append(results, newObj)
	}

	c.SetOutput("result", results)
}

// renameKeys renames specified keys in objects
func (c *DataOperations) renameKeys() {
	results := make([]map[string]interface{}, 0, len(c.inputObjects))
	renamePairs := c.param.RenameKeys

	for _, obj := range c.inputObjects {
		newObj := make(map[string]interface{})
		for k, v := range obj {
			newObj[k] = v
		}

		for _, pair := range renamePairs {
			oldKey := strings.TrimSpace(pair.OldKey)
			newKey := strings.TrimSpace(pair.NewKey)
			if oldKey == "" || newKey == "" || oldKey == newKey {
				continue
			}
			if value, exists := newObj[oldKey]; exists {
				newObj[newKey] = value
				delete(newObj, oldKey)
			}
		}
		results = append(results, newObj)
	}

	c.SetOutput("result", results)
}

// Thoughts returns the component's thinking status
func (c *DataOperations) Thoughts() string {
	return "DataOperation in progress"
}

func (c *DataOperations) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}

// Helper function to convert interface to string slice
func toStringSlice(v interface{}) []string {
	var result []string
	switch val := v.(type) {
	case []interface{}:
		for _, item := range val {
			if s, ok := item.(string); ok {
				result = append(result, s)
			}
		}
	case []string:
		result = val
	case string:
		result = []string{val}
	}
	return result
}
