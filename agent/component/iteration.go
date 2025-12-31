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

// IterationParam defines parameters for the Iteration component
type IterationParam struct {
	*ComponentParamBase
	StartCpnID string   `json:"start_cpn_id"`
	Items      []string `json:"items"`
}

// NewIterationParam creates a new IterationParam
func NewIterationParam() *ComponentParamBase {
	base := NewComponentParamBase()
	base.Inputs["start_cpn_id"] = ""
	base.Inputs["items"] = []interface{}{}
	return base
}

// Iteration implements the Iteration component
type Iteration struct {
	*ComponentBase
	param        *IterationParam
	currentIndex int
	items        []interface{}
}

// NewIteration creates a new Iteration component
func NewIteration(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &IterationParam{
		ComponentParamBase: param,
	}

	if v, ok := param.Inputs["start_cpn_id"]; ok {
		if s, ok := v.(string); ok {
			extended.StartCpnID = s
		}
	}
	if v, ok := param.Inputs["items"]; ok {
		if arr, ok := v.([]interface{}); ok {
			for _, item := range arr {
				if s, ok := item.(string); ok {
					extended.Items = append(extended.Items, s)
				}
			}
		}
	}

	base := NewComponentBase(canvas, id, param, "Iteration")
	return &Iteration{
		ComponentBase: base,
		param:         extended,
		currentIndex:  0,
		items:         []interface{}{},
	}
}

// GetStart returns the start component ID
func (c *Iteration) GetStart() string {
	return c.param.StartCpnID
}

// Invoke executes the Iteration component
func (c *Iteration) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("Iteration processing") {
		return c.outputAll(), nil
	}

	// Initialize items on first run
	if len(c.items) == 0 {
		// Get items from variable reference
		for _, itemRef := range c.param.Items {
			val := c.Canvas.GetVariableValue(itemRef)
			if arr, ok := val.([]interface{}); ok {
				c.items = append(c.items, arr...)
			} else if val != nil {
				c.items = append(c.items, val)
			}
		}
	}

	c.SetOutput("index", c.currentIndex)
	if c.currentIndex < len(c.items) {
		c.SetOutput("item", c.items[c.currentIndex])
	}

	return c.outputAll(), nil
}

// Next moves to the next item
func (c *Iteration) Next() bool {
	c.currentIndex++
	return c.currentIndex < len(c.items)
}

// Reset resets the iteration
func (c *Iteration) Reset(onlyOutput bool) {
	c.ComponentBase.Reset(onlyOutput)
	c.currentIndex = 0
	c.items = []interface{}{}
}

// Thoughts returns the component's thinking status
func (c *Iteration) Thoughts() string {
	return "Processing items..."
}

func (c *Iteration) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}

// IterationItemParam defines parameters for the IterationItem component
type IterationItemParam struct {
	*ComponentParamBase
}

// NewIterationItemParam creates a new IterationItemParam
func NewIterationItemParam() *ComponentParamBase {
	return NewComponentParamBase()
}

// IterationItem implements the IterationItem component
type IterationItem struct {
	*ComponentBase
	param *IterationItemParam
	ended bool
}

// NewIterationItem creates a new IterationItem component
func NewIterationItem(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &IterationItemParam{
		ComponentParamBase: param,
	}

	base := NewComponentBase(canvas, id, param, "IterationItem")
	return &IterationItem{
		ComponentBase: base,
		param:         extended,
		ended:         false,
	}
}

// End returns whether iteration has ended
func (c *IterationItem) End() bool {
	return c.ended
}

// Invoke executes the IterationItem component
func (c *IterationItem) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("IterationItem processing") {
		return c.outputAll(), nil
	}

	// Get parent iteration
	parent := c.GetParent()
	if iter, ok := parent.(*Iteration); ok {
		c.ended = !iter.Next()
	}

	return c.outputAll(), nil
}

// Thoughts returns the component's thinking status
func (c *IterationItem) Thoughts() string {
	return "Processing iteration item..."
}

func (c *IterationItem) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}

// LoopParam defines parameters for the Loop component
type LoopParam struct {
	*ComponentParamBase
	StartCpnID    string `json:"start_cpn_id"`
	MaxIterations int    `json:"max_iterations"`
}

// NewLoopParam creates a new LoopParam
func NewLoopParam() *ComponentParamBase {
	base := NewComponentParamBase()
	base.Inputs["start_cpn_id"] = ""
	base.Inputs["max_iterations"] = 100
	return base
}

// Loop implements the Loop component
type Loop struct {
	*ComponentBase
	param        *LoopParam
	currentIndex int
}

// NewLoop creates a new Loop component
func NewLoop(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &LoopParam{
		ComponentParamBase: param,
		MaxIterations:      100,
	}

	if v, ok := param.Inputs["start_cpn_id"]; ok {
		if s, ok := v.(string); ok {
			extended.StartCpnID = s
		}
	}
	if v, ok := param.Inputs["max_iterations"]; ok {
		if i, ok := v.(float64); ok {
			extended.MaxIterations = int(i)
		}
	}

	base := NewComponentBase(canvas, id, param, "Loop")
	return &Loop{
		ComponentBase: base,
		param:         extended,
		currentIndex:  0,
	}
}

// GetStart returns the start component ID
func (c *Loop) GetStart() string {
	return c.param.StartCpnID
}

// Invoke executes the Loop component
func (c *Loop) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("Loop processing") {
		return c.outputAll(), nil
	}

	c.SetOutput("index", c.currentIndex)

	return c.outputAll(), nil
}

// Next moves to the next iteration
func (c *Loop) Next() bool {
	c.currentIndex++
	return c.currentIndex < c.param.MaxIterations
}

// Reset resets the loop
func (c *Loop) Reset(onlyOutput bool) {
	c.ComponentBase.Reset(onlyOutput)
	c.currentIndex = 0
}

// Thoughts returns the component's thinking status
func (c *Loop) Thoughts() string {
	return "Processing loop..."
}

func (c *Loop) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}

// LoopItemParam defines parameters for the LoopItem component
type LoopItemParam struct {
	*ComponentParamBase
}

// NewLoopItemParam creates a new LoopItemParam
func NewLoopItemParam() *ComponentParamBase {
	return NewComponentParamBase()
}

// LoopItem implements the LoopItem component
type LoopItem struct {
	*ComponentBase
	param *LoopItemParam
	ended bool
}

// NewLoopItem creates a new LoopItem component
func NewLoopItem(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &LoopItemParam{
		ComponentParamBase: param,
	}

	base := NewComponentBase(canvas, id, param, "LoopItem")
	return &LoopItem{
		ComponentBase: base,
		param:         extended,
		ended:         false,
	}
}

// End returns whether loop has ended
func (c *LoopItem) End() bool {
	return c.ended
}

// Invoke executes the LoopItem component
func (c *LoopItem) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)

	if c.CheckIfCanceled("LoopItem processing") {
		return c.outputAll(), nil
	}

	// Get parent loop
	parent := c.GetParent()
	if loop, ok := parent.(*Loop); ok {
		c.ended = !loop.Next()
	}

	return c.outputAll(), nil
}

// Thoughts returns the component's thinking status
func (c *LoopItem) Thoughts() string {
	return "Processing loop item..."
}

func (c *LoopItem) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}

// ExitLoopParam defines parameters for the ExitLoop component
type ExitLoopParam struct {
	*ComponentParamBase
}

// NewExitLoopParam creates a new ExitLoopParam
func NewExitLoopParam() *ComponentParamBase {
	return NewComponentParamBase()
}

// ExitLoop implements the ExitLoop component
type ExitLoop struct {
	*ComponentBase
	param *ExitLoopParam
}

// NewExitLoop creates a new ExitLoop component
func NewExitLoop(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
	extended := &ExitLoopParam{
		ComponentParamBase: param,
	}

	base := NewComponentBase(canvas, id, param, "ExitLoop")
	return &ExitLoop{
		ComponentBase: base,
		param:         extended,
	}
}

// Invoke executes the ExitLoop component
func (c *ExitLoop) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	c.SetOutput("_created_time", float64(time.Now().UnixNano())/1e9)
	return c.outputAll(), nil
}

// Thoughts returns the component's thinking status
func (c *ExitLoop) Thoughts() string {
	return "Exiting loop..."
}

func (c *ExitLoop) outputAll() map[string]interface{} {
	result := make(map[string]interface{})
	for k, v := range c.Param.Outputs {
		if out, ok := v.(map[string]interface{}); ok {
			result[k] = out["value"]
		}
	}
	return result
}
