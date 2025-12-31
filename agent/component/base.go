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
	"errors"
	"fmt"
	"ragflow/common"
	"reflect"
	"regexp"
	"strings"
	"time"
)

// Component constants (duplicated from agent package to avoid import cycle)
const (
	ParamMaxDepth      = 5
	VariableRefPattern = `\{* *\{([a-zA-Z:0-9]+@[A-Za-z0-9_.]+|sys\.[A-Za-z0-9_.]+|env\.[A-Za-z0-9_.]+)\} *\}*`
)

// StreamFunc is a function type for lazy/streaming output values.
// Python uses partial(self._stream, ...) to defer execution.
// In Go, components can set output as StreamFunc for lazy evaluation.
// When GetVariableValue returns a StreamFunc, the caller can execute it to get the actual value.
type StreamFunc func() <-chan string

// StreamFuncSync is a synchronous version that returns all content at once
// Useful when streaming is not needed but lazy evaluation is desired
type StreamFuncSync func() string

// CanvasInterface defines the interface for Canvas that components interact with
type CanvasInterface interface {
	GetComponent(cpnID string) interface{}         // Returns *RuntimeComponent (uses interface{} to avoid import cycle)
	GetComponentInstance(cpnID string) interface{} // Returns ComponentInterface
	GetComponentName(cpnID string) string
	GetComponentDownstream(cpnID string) []string // Returns downstream component IDs
	GetTenantID() string
	GetTaskID() string
	GetHistory(windowSize int) []map[string]interface{}
	GetValueWithVariable(value string) interface{}
	GetVariableValue(exp string) interface{}
	SetVariableValue(exp string, value interface{})
	GetReference() map[string]interface{}
	AddReference(chunks []interface{}, docInfos []interface{})
	IsCanceled() bool
	IsReff(exp string) bool
	GetSessionID() string
}

// RuntimeComponent represents a component at runtime
type RuntimeComponent struct {
	Def      *ComponentDef
	Instance ComponentInterface
}

// ComponentDef defines a component in DSL
type ComponentDef struct {
	Obj        *ComponentObj `json:"obj"`
	Downstream []string      `json:"downstream"`
	Upstream   []string      `json:"upstream"`
	ParentID   string        `json:"parent_id,omitempty"`
}

// ComponentObj contains component name and params
type ComponentObj struct {
	ComponentName string                 `json:"component_name"`
	Params        map[string]interface{} `json:"params"`
}

// ComponentInterface defines the interface all components must implement
type ComponentInterface interface {
	GetComponentName() string
	GetID() string
	GetParam(name string) interface{}
	GetInputForm() map[string]interface{}
	GetInputElements() map[string]interface{}
	GetInputElementsFromText(txt string) map[string]interface{}
	GetInput(key string) interface{}
	GetInputValue(key string) interface{}
	SetInputValue(key string, value interface{})
	GetInputValues() map[string]interface{}
	Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error)
	Output(key string) interface{}
	SetOutput(key string, value interface{})
	Error() string
	Reset(onlyOutput bool)
	ExceptionHandler() map[string]interface{}
	Thoughts() string
	CheckIfCanceled(message string) bool
	GetCanvas() CanvasInterface
	GetUpstream() []string
	GetDownstream() []string
	GetParent() ComponentInterface
}

// ComponentParamBase is the base struct for component parameters
type ComponentParamBase struct {
	MessageHistoryWindowSize int                    `json:"message_history_window_size"`
	Inputs                   map[string]interface{} `json:"inputs"`
	Outputs                  map[string]interface{} `json:"outputs"`
	Description              string                 `json:"description"`
	MaxRetries               int                    `json:"max_retries"`
	DelayAfterError          float64                `json:"delay_after_error"`
	ExceptionMethod          string                 `json:"exception_method"`
	ExceptionDefaultValue    string                 `json:"exception_default_value"`
	ExceptionGoto            []string               `json:"exception_goto"`
	DebugInputs              map[string]interface{} `json:"debug_inputs"`

	// Internal tracking
	feedDeprecatedParams map[string]bool
	userFeedParams       map[string]bool
	name                 string
}

// NewComponentParamBase creates a new ComponentParamBase with defaults
func NewComponentParamBase() *ComponentParamBase {
	return &ComponentParamBase{
		MessageHistoryWindowSize: 13,
		Inputs:                   make(map[string]interface{}),
		Outputs:                  make(map[string]interface{}),
		MaxRetries:               0,
		DelayAfterError:          2.0,
		DebugInputs:              make(map[string]interface{}),
		feedDeprecatedParams:     make(map[string]bool),
		userFeedParams:           make(map[string]bool),
	}
}

// SetName sets the parameter name
func (p *ComponentParamBase) SetName(name string) {
	p.name = name
}

// Check validates the parameters - base implementation does nothing
// Actual validation happens in tool-specific Check() methods
func (p *ComponentParamBase) Check() error {
	// Base implementation accepts all params
	// Specific component params should override if needed
	return nil
}

// Update updates the parameters from a config map
func (p *ComponentParamBase) Update(conf map[string]interface{}) error {
	// First, update the Inputs map with all config values
	if p.Inputs == nil {
		p.Inputs = make(map[string]interface{})
	}

	for k, v := range conf {
		p.Inputs[k] = v
	}

	// Then update struct fields via reflection
	return p.recursiveUpdate(conf, 0, "")
}

// GetInputs returns the Inputs map
func (p *ComponentParamBase) GetInputs() map[string]interface{} {
	return p.Inputs
}

func (p *ComponentParamBase) recursiveUpdate(config map[string]interface{}, depth int, prefix string) error {
	if depth > ParamMaxDepth {
		return errors.New("Param define nesting too deep, cannot parse it")
	}

	// Use reflection to update fields
	val := reflect.ValueOf(p).Elem()
	typ := val.Type()

	for configKey, configValue := range config {
		if strings.HasPrefix(configKey, "_") {
			continue
		}
		// Skip inputs/outputs - they are handled separately in Update()
		if configKey == "inputs" || configKey == "outputs" {
			continue
		}

		// Try to find the field
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			jsonTag := field.Tag.Get("json")
			if jsonTag == "" {
				jsonTag = strings.ToLower(field.Name)
			} else {
				jsonTag = strings.Split(jsonTag, ",")[0]
			}

			if jsonTag == configKey || strings.EqualFold(field.Name, configKey) {
				fieldVal := val.Field(i)
				if fieldVal.CanSet() {
					p.setFieldValue(fieldVal, configValue)
				}
				break
			}
		}
	}

	return nil
}

func (p *ComponentParamBase) setFieldValue(field reflect.Value, value interface{}) {
	if value == nil {
		return
	}

	switch field.Kind() {
	case reflect.String:
		if v, ok := value.(string); ok {
			field.SetString(v)
		}
	case reflect.Int, reflect.Int64:
		switch v := value.(type) {
		case float64:
			field.SetInt(int64(v))
		case int:
			field.SetInt(int64(v))
		case int64:
			field.SetInt(v)
		}
	case reflect.Float64:
		switch v := value.(type) {
		case float64:
			field.SetFloat(v)
		case int:
			field.SetFloat(float64(v))
		}
	case reflect.Bool:
		if v, ok := value.(bool); ok {
			field.SetBool(v)
		}
	case reflect.Slice:
		if v, ok := value.([]interface{}); ok {
			// Handle type conversion for typed slices
			elemType := field.Type().Elem()
			switch elemType.Kind() {
			case reflect.String:
				// Convert []interface{} to []string
				strSlice := make([]string, len(v))
				for i, item := range v {
					if s, ok := item.(string); ok {
						strSlice[i] = s
					}
				}
				field.Set(reflect.ValueOf(strSlice))
			case reflect.Int:
				// Convert []interface{} to []int
				intSlice := make([]int, len(v))
				for i, item := range v {
					if f, ok := item.(float64); ok {
						intSlice[i] = int(f)
					}
				}
				field.Set(reflect.ValueOf(intSlice))
			case reflect.Float64:
				// Convert []interface{} to []float64
				floatSlice := make([]float64, len(v))
				for i, item := range v {
					if f, ok := item.(float64); ok {
						floatSlice[i] = f
					}
				}
				field.Set(reflect.ValueOf(floatSlice))
			case reflect.Interface:
				// []interface{} can be assigned directly
				field.Set(reflect.ValueOf(v))
			default:
				// For other element types (like map[string]interface{}), try to convert each element
				newSlice := reflect.MakeSlice(field.Type(), len(v), len(v))
				for i, item := range v {
					elemVal := reflect.ValueOf(item)
					if elemVal.Type().AssignableTo(elemType) {
						newSlice.Index(i).Set(elemVal)
					} else if elemVal.Type().ConvertibleTo(elemType) {
						newSlice.Index(i).Set(elemVal.Convert(elemType))
					}
				}
				field.Set(newSlice)
			}
		} else {
			// Direct assignment if types match
			valueVal := reflect.ValueOf(value)
			if valueVal.Type().AssignableTo(field.Type()) {
				field.Set(valueVal)
			}
		}
	case reflect.Map:
		if v, ok := value.(map[string]interface{}); ok {
			field.Set(reflect.ValueOf(v))
		}
	}
}

// AsDict returns the parameters as a map
func (p *ComponentParamBase) AsDict() map[string]interface{} {
	data, _ := json.Marshal(p)
	var result map[string]interface{}
	json.Unmarshal(data, &result)
	return result
}

// String returns JSON representation
func (p *ComponentParamBase) String() string {
	data, _ := json.Marshal(p.AsDict())
	return string(data)
}

// Validation helpers
func (p *ComponentParamBase) CheckString(param interface{}, descr string) error {
	if _, ok := param.(string); !ok {
		return fmt.Errorf("%s %v not supported, should be string type", descr, param)
	}
	return nil
}

func (p *ComponentParamBase) CheckEmpty(param interface{}, descr string) error {
	if param == nil {
		return fmt.Errorf("%s does not support empty value", descr)
	}
	if s, ok := param.(string); ok && s == "" {
		return fmt.Errorf("%s does not support empty value", descr)
	}
	return nil
}

func (p *ComponentParamBase) CheckPositiveInteger(param interface{}, descr string) error {
	switch v := param.(type) {
	case int:
		if v <= 0 {
			return fmt.Errorf("%s %v not supported, should be positive integer", descr, param)
		}
	case int64:
		if v <= 0 {
			return fmt.Errorf("%s %v not supported, should be positive integer", descr, param)
		}
	case float64:
		if v <= 0 {
			return fmt.Errorf("%s %v not supported, should be positive integer", descr, param)
		}
	default:
		return fmt.Errorf("%s %v not supported, should be positive integer", descr, param)
	}
	return nil
}

func (p *ComponentParamBase) CheckNonnegativeNumber(param interface{}, descr string) error {
	switch v := param.(type) {
	case int:
		if v < 0 {
			return fmt.Errorf("%s %v not supported, should be non-negative", descr, param)
		}
	case int64:
		if v < 0 {
			return fmt.Errorf("%s %v not supported, should be non-negative", descr, param)
		}
	case float64:
		if v < 0 {
			return fmt.Errorf("%s %v not supported, should be non-negative", descr, param)
		}
	default:
		return fmt.Errorf("%s %v not supported, should be numeric", descr, param)
	}
	return nil
}

func (p *ComponentParamBase) CheckDecimalFloat(param interface{}, descr string) error {
	switch v := param.(type) {
	case float64:
		if v < 0 || v > 1 {
			return fmt.Errorf("%s %v not supported, should be in range [0, 1]", descr, param)
		}
	case int:
		if v < 0 || v > 1 {
			return fmt.Errorf("%s %v not supported, should be in range [0, 1]", descr, param)
		}
	default:
		return fmt.Errorf("%s %v not supported, should be float in [0, 1]", descr, param)
	}
	return nil
}

func (p *ComponentParamBase) CheckBoolean(param interface{}, descr string) error {
	if _, ok := param.(bool); !ok {
		return fmt.Errorf("%s %v not supported, should be bool type", descr, param)
	}
	return nil
}

func (p *ComponentParamBase) CheckValidValue(param interface{}, descr string, validValues []interface{}) error {
	for _, v := range validValues {
		if param == v {
			return nil
		}
		// String comparison
		if ps, ok := param.(string); ok {
			if vs, ok := v.(string); ok && strings.EqualFold(ps, vs) {
				return nil
			}
		}
	}
	return fmt.Errorf("%s %v is not supported, should be in %v", descr, param, validValues)
}

// ComponentBase is the base struct for all components
type ComponentBase struct {
	Canvas        CanvasInterface
	ID            string
	Param         *ComponentParamBase
	ComponentName string
	outputs       map[string]interface{}
}

// NewComponentBase creates a new ComponentBase
func NewComponentBase(canvas CanvasInterface, id string, param *ComponentParamBase, componentName string) *ComponentBase {
	if err := param.Check(); err != nil {
		common.Warnf("param check failed: %v", err)
	}
	return &ComponentBase{
		Canvas:        canvas,
		ID:            id,
		Param:         param,
		ComponentName: componentName,
		outputs:       make(map[string]interface{}),
	}
}

// GetComponentName returns the component name
func (c *ComponentBase) GetComponentName() string {
	return c.ComponentName
}

// GetID returns the component ID
func (c *ComponentBase) GetID() string {
	return c.ID
}

// GetCanvas returns the canvas
func (c *ComponentBase) GetCanvas() CanvasInterface {
	return c.Canvas
}

// GetParam gets a parameter value
// Python: return self._param.__dict__.get(k) or self._param.inputs.get(k, {}).get("value")
func (c *ComponentBase) GetParam(name string) interface{} {
	// First try to get from struct fields
	val := reflect.ValueOf(c.Param).Elem()
	field := val.FieldByName(name)
	if field.IsValid() && !field.IsZero() {
		return field.Interface()
	}

	// Fallback: get from inputs[name]["value"]
	if c.Param.Inputs != nil {
		if inp, ok := c.Param.Inputs[name].(map[string]interface{}); ok {
			return inp["value"]
		}
	}
	return nil
}

// GetInputForm returns the input form definition
func (c *ComponentBase) GetInputForm() map[string]interface{} {
	return c.Param.Inputs
}

// GetInputElements returns input elements
func (c *ComponentBase) GetInputElements() map[string]interface{} {
	return c.Param.Inputs
}

// GetInputElementsFromText extracts variable references from text
func (c *ComponentBase) GetInputElementsFromText(txt string) map[string]interface{} {
	result := make(map[string]interface{})
	re := regexp.MustCompile(VariableRefPattern)
	matches := re.FindAllStringSubmatch(txt, -1)

	for _, match := range matches {
		if len(match) > 1 {
			exp := match[1]
			var cpnID, varNm string
			if idx := strings.Index(exp, "@"); idx > 0 {
				cpnID = exp[:idx]
				varNm = exp[idx+1:]
			} else {
				varNm = exp
			}

			// Build name: (get_component_name(cpn_id) + "@" + var_nm) if cpn_id else exp
			var name string
			if cpnID != "" {
				name = c.Canvas.GetComponentName(cpnID) + "@" + varNm
			} else {
				name = exp
			}

			// Build _retrival: get_variable_value(f"{cpn_id}@_references") if cpn_id else None
			var retrival interface{}
			if cpnID != "" {
				retrival = c.Canvas.GetVariableValue(cpnID + "@_references")
			}

			result[exp] = map[string]interface{}{
				"name":      name,
				"value":     c.Canvas.GetVariableValue(exp),
				"_retrival": retrival,
				"_cpn_id":   cpnID,
			}
		}
	}
	return result
}

// GetInput gets input values
func (c *ComponentBase) GetInput(key string) interface{} {
	if key != "" {
		if inp, ok := c.Param.Inputs[key].(map[string]interface{}); ok {
			return inp["value"]
		}
		return nil
	}

	res := make(map[string]interface{})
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

// GetInputValue gets an input value
func (c *ComponentBase) GetInputValue(key string) interface{} {
	if inp, ok := c.Param.Inputs[key].(map[string]interface{}); ok {
		return inp["value"]
	}
	return nil
}

// SetInputValue sets an input value
func (c *ComponentBase) SetInputValue(key string, value interface{}) {
	if _, ok := c.Param.Inputs[key]; !ok {
		c.Param.Inputs[key] = make(map[string]interface{})
	}
	if inp, ok := c.Param.Inputs[key].(map[string]interface{}); ok {
		inp["value"] = value
	}
}

// GetInputValues returns all input values
func (c *ComponentBase) GetInputValues() map[string]interface{} {
	if len(c.Param.DebugInputs) > 0 {
		return c.Param.DebugInputs
	}
	result := make(map[string]interface{})
	for varName := range c.GetInputElements() {
		result[varName] = c.GetInputValue(varName)
	}
	return result
}

// Invoke executes the component - should be overridden
func (c *ComponentBase) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if err := c.invoke(ctx, kwargs); err != nil {
		if c.getExceptionDefaultValue() != "" {
			c.setExceptionDefaultValue()
		} else {
			c.SetOutput("_ERROR", err.Error())
		}
		common.Errorf("Component %s invoke error: %v", c.ComponentName, err)
	}

	c.Param.DebugInputs = make(map[string]interface{})
	createdTime := c.Output("_created_time").(float64)
	c.SetOutput("_elapsed_time", float64(time.Now().UnixNano())/1e9-createdTime)

	return c.outputAll(), nil
}

// invoke is the internal implementation - should be overridden by specific components
func (c *ComponentBase) invoke(ctx context.Context, kwargs map[string]interface{}) error {
	return errors.New("not implemented")
}

// Output returns an output value
func (c *ComponentBase) Output(key string) interface{} {
	if key == "" {
		return c.outputAll()
	}
	if out, ok := c.Param.Outputs[key].(map[string]interface{}); ok {
		return out["value"]
	}
	return nil
}

// GetOutput returns an output value (alias for Output to satisfy types.ComponentInterface)
func (c *ComponentBase) GetOutput(key string) interface{} {
	return c.Output(key)
}

func (c *ComponentBase) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}

// SetOutput sets an output value
func (c *ComponentBase) SetOutput(key string, value interface{}) {
	if _, ok := c.Param.Outputs[key]; !ok {
		c.Param.Outputs[key] = map[string]interface{}{
			"value": nil,
			"type":  fmt.Sprintf("%T", value),
		}
	}
	if out, ok := c.Param.Outputs[key].(map[string]interface{}); ok {
		out["value"] = value
	}
}

// Error returns any error
func (c *ComponentBase) Error() string {
	if out, ok := c.Param.Outputs["_ERROR"].(map[string]interface{}); ok {
		if err, ok := out["value"].(string); ok {
			return err
		}
	}
	return ""
}

// Reset resets the component
func (c *ComponentBase) Reset(onlyOutput bool) {
	for k := range c.Param.Outputs {
		if out, ok := c.Param.Outputs[k].(map[string]interface{}); ok {
			out["value"] = nil
		}
	}
	if onlyOutput {
		return
	}
	for k := range c.Param.Inputs {
		if inp, ok := c.Param.Inputs[k].(map[string]interface{}); ok {
			inp["value"] = nil
		}
	}
	c.Param.DebugInputs = make(map[string]interface{})
}

// ExceptionHandler returns exception handling configuration
func (c *ComponentBase) ExceptionHandler() map[string]interface{} {
	if c.Param.ExceptionMethod == "" {
		return nil
	}
	return map[string]interface{}{
		"goto":          c.Param.ExceptionGoto,
		"default_value": c.Param.ExceptionDefaultValue,
	}
}

func (c *ComponentBase) getExceptionDefaultValue() string {
	if c.Param.ExceptionMethod != "comment" {
		return ""
	}
	return c.Param.ExceptionDefaultValue
}

func (c *ComponentBase) setExceptionDefaultValue() {
	c.SetOutput("result", c.getExceptionDefaultValue())
}

// Thoughts returns the component's current thinking status
func (c *ComponentBase) Thoughts() string {
	return ""
}

// CheckIfCanceled checks if the task has been canceled
func (c *ComponentBase) CheckIfCanceled(message string) bool {
	if c.Canvas.IsCanceled() {
		taskID := c.Canvas.GetTaskID()
		logMessage := fmt.Sprintf("Task %s has been canceled", taskID)
		if message != "" {
			logMessage += " during " + message
		}
		common.Debugf("%s", logMessage)
		c.SetOutput("_ERROR", "Task has been canceled")
		return true
	}
	return false
}

// GetUpstream returns upstream component IDs
func (c *ComponentBase) GetUpstream() []string {
	cpnIface := c.Canvas.GetComponent(c.ID)
	if cpnIface != nil {
		if cpn, ok := cpnIface.(*RuntimeComponent); ok && cpn.Def != nil {
			return cpn.Def.Upstream
		}
	}
	return nil
}

// GetDownstream returns downstream component IDs
func (c *ComponentBase) GetDownstream() []string {
	return c.Canvas.GetComponentDownstream(c.ID)
}

// GetParent returns the parent component if any
func (c *ComponentBase) GetParent() ComponentInterface {
	cpnIface := c.Canvas.GetComponent(c.ID)
	if cpnIface != nil {
		if cpn, ok := cpnIface.(*RuntimeComponent); ok && cpn.Def != nil && cpn.Def.ParentID != "" {
			if parent := c.Canvas.GetComponentInstance(cpn.Def.ParentID); parent != nil {
				if p, ok := parent.(ComponentInterface); ok {
					return p
				}
			}
		}
	}
	return nil
}

// StringFormat formats content with key-value replacements
func StringFormat(content string, kv map[string]string) string {
	result := content
	for k, v := range kv {
		pattern := regexp.MustCompile(`\{` + regexp.QuoteMeta(k) + `\}`)
		result = pattern.ReplaceAllString(result, v)
	}
	return result
}

// String returns JSON representation of the component
func (c *ComponentBase) String() string {
	data := map[string]interface{}{
		"component_name": c.ComponentName,
		"params":         c.Param.AsDict(),
	}
	result, _ := json.Marshal(data)
	return string(result)
}
