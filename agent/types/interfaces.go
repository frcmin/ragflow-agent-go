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

// Package types provides shared interfaces and types for the agent system.
// This package breaks import cycles by providing a common dependency
// that both agent and component packages can import.
package types

import "context"

// CanvasInterface defines the interface that Canvas must implement
// Both agent/canvas.go and agent/component can import this
// This must match component.CanvasInterface exactly
type CanvasInterface interface {
	GetComponent(cpnID string) interface{}         // Returns *RuntimeComponent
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
}

// ComponentInterface defines the interface for all components
type ComponentInterface interface {
	Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error)
	GetID() string
	GetComponentName() string
	SetOutput(key string, value interface{})
	GetOutput(key string) interface{}
	Thoughts() string
}

// ComponentCreator creates component instances dynamically
type ComponentCreator func(componentName string, canvas CanvasInterface, id string, param interface{}) (ComponentInterface, error)

// ParamCreator creates parameter instances dynamically
type ParamCreator func(paramName string) (interface{}, error)

// Registry holds the component and param creators
// This allows canvas to create components without importing component package
type Registry struct {
	componentCreator ComponentCreator
	paramCreator     ParamCreator
}

var globalRegistry = &Registry{}

// SetComponentCreator sets the global component creator
func SetComponentCreator(creator ComponentCreator) {
	globalRegistry.componentCreator = creator
}

// SetParamCreator sets the global param creator
func SetParamCreator(creator ParamCreator) {
	globalRegistry.paramCreator = creator
}

// CreateComponent creates a component using the registered creator
func CreateComponent(componentName string, canvas CanvasInterface, id string, param interface{}) (ComponentInterface, error) {
	if globalRegistry.componentCreator == nil {
		panic("ComponentCreator not registered. Call types.SetComponentCreator() first")
	}
	return globalRegistry.componentCreator(componentName, canvas, id, param)
}

// CreateParam creates a param using the registered creator
func CreateParam(paramName string) (interface{}, error) {
	if globalRegistry.paramCreator == nil {
		panic("ParamCreator not registered. Call types.SetParamCreator() first")
	}
	return globalRegistry.paramCreator(paramName)
}

// StreamFunc is a function type for streaming output values
type StreamFunc func() <-chan string

// StreamFuncSync is a synchronous version that returns all content at once
type StreamFuncSync func() string
