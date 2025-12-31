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
	"sort"
	"strconv"
	"strings"
	"time"
)

// ListFilter represents a filter configuration
type ListFilter struct {
	Operator string `json:"operator"`
	Value    string `json:"value"`
}

// ListOperationsParam defines parameters for the ListOperations component
type ListOperationsParam struct {
	*ComponentParamBase
	Query      string     `json:"query"`
	Operations string     `json:"operations"`
	N          int        `json:"n"`
	SortMethod string     `json:"sort_method"`
	Filter     ListFilter `json:"filter"`
}

// NewListOperationsParam creates a new ListOperationsParam
func NewListOperationsParam() *ComponentParamBase {
	base := NewComponentParamBase()
	base.Inputs["query"] = ""
	base.Inputs["operations"] = "topN"
	base.Inputs["n"] = 0
	base.Inputs["sort_method"] = "asc"
	base.Inputs["filter"] = map[string]interface{}{
		"operator": "=",
		"value":    "",
	}
	base.Outputs["result"] = map[string]interface{}{
		"value": []interface{}{},
		"type":  "Array of ?",
	}
	base.Outputs["first"] = map[string]interface{}{
		"value": "",
		"type":  "?",
	}
	base.Outputs["last"] = map[string]interface{}{
		"value": "",
		"type":  "?",
	}
	return base
}

// Check validates the parameters
func (p *ListOperationsParam) Check() error {
	if p.Query == "" {
		return &ValidationError{Message: "[ListOperations] query cannot be empty"}
	}
	validOps := []string{"topN", "head", "tail", "filter", "sort", "drop_duplicates"}
	isValid := false
	for _, op := range validOps {
		if p.Operations == op {
			isValid = true
			break
		}
	}
	if !isValid {
		return &ValidationError{Message: fmt.Sprintf("[ListOperations] unsupported operation: %s", p.Operations)}
	}
	return nil
}

// ListOperations implements the ListOperations component
type ListOperations struct {
	*ComponentBase
	param  *ListOperationsParam
	inputs []interface{}
}

// NewListOperations creates a new ListOperations component
func NewListOperations(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &ListOperationsParam{
		ComponentParamBase: param,
		Query:              "",
		Operations:         "topN",
		N:                  0,
		SortMethod:         "asc",
		Filter: ListFilter{
			Operator: "=",
			Value:    "",
		},
	}

	// Load query from param
	if v, ok := param.Inputs["query"].(string); ok {
		extended.Query = v
	}

	// Load operations
	if v, ok := param.Inputs["operations"].(string); ok {
		extended.Operations = v
	}

	// Load n
	if v, ok := param.Inputs["n"]; ok {
		extended.N = toInt(v)
	}

	// Load sort_method
	if v, ok := param.Inputs["sort_method"].(string); ok {
		extended.SortMethod = v
	}

	// Load filter
	if v, ok := param.Inputs["filter"].(map[string]interface{}); ok {
		if op, ok := v["operator"].(string); ok {
			extended.Filter.Operator = op
		}
		if val, ok := v["value"].(string); ok {
			extended.Filter.Value = val
		}
	}

	base := NewComponentBase(canvas, id, param, "ListOperations")
	return &ListOperations{
		ComponentBase: base,
		param:         extended,
		inputs:        []interface{}{},
	}
}

// GetInputForm returns the input form definition
func (c *ListOperations) GetInputForm() map[string]interface{} {
	return map[string]interface{}{}
}

// Invoke executes the ListOperations component
func (c *ListOperations) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("ListOperations processing") {
		return c.outputAll(), nil
	}

	// Get input from query
	query := c.param.Query
	inputValue := c.Canvas.GetVariableValue(query)
	c.SetInputValue(query, inputValue)

	// Convert to slice
	var ok bool
	c.inputs, ok = toSlice(inputValue)
	if !ok {
		return nil, fmt.Errorf("the input of List Operations should be an array")
	}

	// Execute the selected operation
	switch c.param.Operations {
	case "topN":
		c.topN()
	case "head":
		c.head()
	case "tail":
		c.tail()
	case "filter":
		c.filter()
	case "sort":
		c.sortItems()
	case "drop_duplicates":
		c.dropDuplicates()
	}

	return c.outputAll(), nil
}

// coerceN gets the N value as int
func (c *ListOperations) coerceN() int {
	return c.param.N
}

// setOutputs sets the result, first and last outputs
func (c *ListOperations) setOutputs(outputs []interface{}) {
	c.SetOutput("result", outputs)
	if len(outputs) > 0 {
		c.SetOutput("first", outputs[0])
		c.SetOutput("last", outputs[len(outputs)-1])
	} else {
		c.SetOutput("first", nil)
		c.SetOutput("last", nil)
	}
}

// topN returns the first N elements
func (c *ListOperations) topN() {
	n := c.coerceN()
	if n < 1 {
		c.setOutputs([]interface{}{})
		return
	}
	if n > len(c.inputs) {
		n = len(c.inputs)
	}
	c.setOutputs(c.inputs[:n])
}

// head returns the Nth element (1-based)
func (c *ListOperations) head() {
	n := c.coerceN()
	if n >= 1 && n <= len(c.inputs) {
		c.setOutputs([]interface{}{c.inputs[n-1]})
	} else {
		c.setOutputs([]interface{}{})
	}
}

// tail returns the Nth element from the end (1-based)
func (c *ListOperations) tail() {
	n := c.coerceN()
	if n >= 1 && n <= len(c.inputs) {
		c.setOutputs([]interface{}{c.inputs[len(c.inputs)-n]})
	} else {
		c.setOutputs([]interface{}{})
	}
}

// norm normalizes a value to string
func (c *ListOperations) norm(v interface{}) string {
	if v == nil {
		return ""
	}
	return toString(v)
}

// evalFilter evaluates a filter condition
func (c *ListOperations) evalFilter(v string, operator string, value string) bool {
	switch operator {
	case "=":
		return v == value
	case "≠":
		return v != value
	case "contains":
		return strings.Contains(v, value)
	case "start with":
		return strings.HasPrefix(v, value)
	case "end with":
		return strings.HasSuffix(v, value)
	default:
		return false
	}
}

// filter filters elements based on the filter configuration
func (c *ListOperations) filter() {
	result := []interface{}{}
	for _, item := range c.inputs {
		if c.evalFilter(c.norm(item), c.param.Filter.Operator, c.param.Filter.Value) {
			result = append(result, item)
		}
	}
	c.setOutputs(result)
}

// hashable converts a value to a comparable string for deduplication
func (c *ListOperations) hashable(x interface{}) string {
	switch v := x.(type) {
	case map[string]interface{}:
		// Sort keys for consistent hashing
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, fmt.Sprintf("%s:%s", k, c.hashable(v[k])))
		}
		return "{" + strings.Join(parts, ",") + "}"
	case []interface{}:
		parts := make([]string, len(v))
		for i, item := range v {
			parts[i] = c.hashable(item)
		}
		return "[" + strings.Join(parts, ",") + "]"
	default:
		return fmt.Sprintf("%v", x)
	}
}

// sortItems sorts the items
func (c *ListOperations) sortItems() {
	if len(c.inputs) == 0 {
		c.setOutputs([]interface{}{})
		return
	}

	method := c.param.SortMethod
	if method == "" {
		method = "asc"
	}
	reverse := method == "desc"

	// Create a copy to sort
	sorted := make([]interface{}, len(c.inputs))
	copy(sorted, c.inputs)

	// Sort using hashable as key
	sort.SliceStable(sorted, func(i, j int) bool {
		ki := c.hashable(sorted[i])
		kj := c.hashable(sorted[j])
		if reverse {
			return ki > kj
		}
		return ki < kj
	})

	c.setOutputs(sorted)
}

// dropDuplicates removes duplicate elements
func (c *ListOperations) dropDuplicates() {
	seen := make(map[string]bool)
	result := []interface{}{}
	for _, item := range c.inputs {
		k := c.hashable(item)
		if !seen[k] {
			seen[k] = true
			result = append(result, item)
		}
	}
	c.setOutputs(result)
}

// Thoughts returns the component's thinking status
func (c *ListOperations) Thoughts() string {
	return "ListOperation in progress"
}

func (c *ListOperations) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}

// Helper function to convert interface to int
func toInt(v interface{}) int {
	switch val := v.(type) {
	case int:
		return val
	case int64:
		return int(val)
	case float64:
		return int(val)
	case string:
		if i, err := strconv.Atoi(val); err == nil {
			return i
		}
	}
	return 0
}

// Helper function to convert interface to slice
func toSlice(v interface{}) ([]interface{}, bool) {
	switch val := v.(type) {
	case []interface{}:
		return val, true
	case []map[string]interface{}:
		result := make([]interface{}, len(val))
		for i, m := range val {
			result[i] = m
		}
		return result, true
	case []string:
		result := make([]interface{}, len(val))
		for i, s := range val {
			result[i] = s
		}
		return result, true
	}
	return nil, false
}
