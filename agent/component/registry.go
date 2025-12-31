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
	"fmt"
	"sync"
)

// ComponentFactory creates a component instance
type ComponentFactory func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface

// ParamFactory creates a parameter instance
type ParamFactory func() *ComponentParamBase

// Registry manages component and parameter registration
type Registry struct {
	mu                 sync.RWMutex
	componentFactories map[string]ComponentFactory
	paramFactories     map[string]ParamFactory
}

// NewRegistry creates a new Registry
func NewRegistry() *Registry {
	return &Registry{
		componentFactories: make(map[string]ComponentFactory),
		paramFactories:     make(map[string]ParamFactory),
	}
}

// RegisterComponent registers a component factory
func (r *Registry) RegisterComponent(name string, factory ComponentFactory) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.componentFactories[name] = factory
}

// RegisterParam registers a parameter factory
func (r *Registry) RegisterParam(name string, factory ParamFactory) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.paramFactories[name] = factory
}

// CreateComponent creates a component instance
func (r *Registry) CreateComponent(name string, canvas CanvasInterface, id string, param *ComponentParamBase) (ComponentInterface, error) {
	r.mu.RLock()
	factory, ok := r.componentFactories[name]
	r.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("unknown component: %s", name)
	}
	return factory(canvas, id, param), nil
}

// CreateParam creates a parameter instance
func (r *Registry) CreateParam(name string) (*ComponentParamBase, error) {
	r.mu.RLock()
	factory, ok := r.paramFactories[name]
	r.mu.RUnlock()

	if !ok {
		// Return default param if not registered
		return NewComponentParamBase(), nil
	}
	return factory(), nil
}

// HasComponent checks if a component is registered
func (r *Registry) HasComponent(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.componentFactories[name]
	return ok
}

// GetComponentClass looks up component class by name
// This mimics Python's component_class function
func (r *Registry) GetComponentClass(className string) (ComponentFactory, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if factory, ok := r.componentFactories[className]; ok {
		return factory, nil
	}
	return nil, fmt.Errorf("can't import %s", className)
}

// DefaultRegistry is the global component registry
var DefaultRegistry = NewRegistry()

// RegisterDefaults registers all default components
func RegisterDefaults() {
	// Register Begin component
	DefaultRegistry.RegisterComponent("Begin", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewBegin(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("BeginParam", NewBeginParam)

	// Register Message component
	DefaultRegistry.RegisterComponent("Message", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewMessage(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("MessageParam", NewMessageParam)

	// Register LLM component
	DefaultRegistry.RegisterComponent("LLM", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewLLM(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("LLMParam", NewLLMParam)

	// Register Categorize component
	DefaultRegistry.RegisterComponent("Categorize", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewCategorize(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("CategorizeParam", NewCategorizeParam)

	// Register Switch component
	DefaultRegistry.RegisterComponent("Switch", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewSwitch(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("SwitchParam", NewSwitchParam)

	// Register UserFillUp component
	DefaultRegistry.RegisterComponent("UserFillUp", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewUserFillUp(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("UserFillUpParam", NewUserFillUpParam)

	// Register Invoke component
	DefaultRegistry.RegisterComponent("Invoke", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewInvoke(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("InvokeParam", NewInvokeParam)

	// Register Iteration component
	DefaultRegistry.RegisterComponent("Iteration", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewIteration(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("IterationParam", NewIterationParam)

	// Register IterationItem component
	DefaultRegistry.RegisterComponent("IterationItem", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewIterationItem(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("IterationItemParam", NewIterationItemParam)

	// Register Loop component
	DefaultRegistry.RegisterComponent("Loop", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewLoop(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("LoopParam", NewLoopParam)

	// Register LoopItem component
	DefaultRegistry.RegisterComponent("LoopItem", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewLoopItem(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("LoopItemParam", NewLoopItemParam)

	// Register ExitLoop component
	DefaultRegistry.RegisterComponent("ExitLoop", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewExitLoop(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("ExitLoopParam", NewExitLoopParam)

	// Register Webhook component
	DefaultRegistry.RegisterComponent("Webhook", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewWebhook(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("WebhookParam", NewWebhookParam)

	// Register VariableAggregator component
	DefaultRegistry.RegisterComponent("VariableAggregator", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewVariableAggregator(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("VariableAggregatorParam", NewVariableAggregatorParam)

	// Register VariableAssigner component
	DefaultRegistry.RegisterComponent("VariableAssigner", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewVariableAssigner(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("VariableAssignerParam", NewVariableAssignerParam)

	// Register Agent component (with tools support)
	DefaultRegistry.RegisterComponent("Agent", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewAgent(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("AgentParam", NewAgentParam)

	DefaultRegistry.RegisterComponent("Retrieval", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewRetrieval(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("RetrievalParam", NewRetrievalParam)

	// Register DataOperations component
	DefaultRegistry.RegisterComponent("DataOperations", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewDataOperations(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("DataOperationsParam", NewDataOperationsParam)

	// Register ListOperations component
	DefaultRegistry.RegisterComponent("ListOperations", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewListOperations(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("ListOperationsParam", NewListOperationsParam)

	// Register StringTransform component
	DefaultRegistry.RegisterComponent("StringTransform", func(canvas CanvasInterface, id string, param *ComponentParamBase) ComponentInterface {
		return NewStringTransform(canvas, id, param)
	})
	DefaultRegistry.RegisterParam("StringTransformParam", NewStringTransformParam)
}

// toolCanvasAdapter adapts CanvasInterface to tools.ToolCanvasInterface
type toolCanvasAdapter struct {
	canvas CanvasInterface
}

func (a *toolCanvasAdapter) GetTenantID() string { return a.canvas.GetTenantID() }
func (a *toolCanvasAdapter) GetTaskID() string   { return a.canvas.GetTaskID() }
func (a *toolCanvasAdapter) GetVariableValue(exp string) interface{} {
	return a.canvas.GetVariableValue(exp)
}
func (a *toolCanvasAdapter) GetValueWithVariable(value string) interface{} {
	return a.canvas.GetValueWithVariable(value)
}
func (a *toolCanvasAdapter) SetVariableValue(exp string, value interface{}) {
	a.canvas.SetVariableValue(exp, value)
}
func (a *toolCanvasAdapter) GetComponentName(cpnID string) string {
	return a.canvas.GetComponentName(cpnID)
}
func (a *toolCanvasAdapter) AddReference(chunks []interface{}, docInfos []interface{}) {
	a.canvas.AddReference(chunks, docInfos)
}
func (a *toolCanvasAdapter) GetReference() map[string]interface{} { return a.canvas.GetReference() }
func (a *toolCanvasAdapter) IsCanceled() bool                     { return a.canvas.IsCanceled() }
