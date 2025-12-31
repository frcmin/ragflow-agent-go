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

	"ragflow/agent/types"
	"ragflow/common"
)

// InitRegistry initializes the component registry with types package.
// This should be called once during application startup after RegisterDefaults().
func InitRegistry() {
	types.SetComponentCreator(createComponentWrapper)
	types.SetParamCreator(createParamWrapper)
	common.Infof("Component registry initialized with types package")
}

// createComponentWrapper creates a component instance using the registry
// This bridges types.CanvasInterface to component.CanvasInterface
func createComponentWrapper(componentName string, canvas types.CanvasInterface, id string, param interface{}) (types.ComponentInterface, error) {
	// Cast param to ComponentParamBase
	compParam, ok := param.(*ComponentParamBase)
	if !ok {
		common.Debugf("[createComponent] %s: param is not *ComponentParamBase, creating new one", componentName)
		var err error
		compParam, err = DefaultRegistry.CreateParam(componentName + "Param")
		if err != nil {
			compParam = NewComponentParamBase()
		}
	}

	// Debug logging for Retrieval component
	if componentName == "Retrieval" {
		common.Debugf("[createComponent] Retrieval: param.Inputs=%v", compParam.Inputs)
		if kbIDs, ok := compParam.Inputs["kb_ids"]; ok {
			common.Debugf("[createComponent] Retrieval kb_ids found: %v", kbIDs)
		} else {
			common.Debugf("[createComponent] Retrieval kb_ids NOT in Inputs!")
		}
	}

	// Cast to component.CanvasInterface
	canvasIface, ok := canvas.(CanvasInterface)
	if !ok {
		return nil, fmt.Errorf("canvas does not implement component.CanvasInterface")
	}

	// Create component instance with the param
	cpn, err := DefaultRegistry.CreateComponent(componentName, canvasIface, id, compParam)
	if err != nil {
		return nil, err
	}

	// Cast to types.ComponentInterface
	if cpnIface, ok := cpn.(types.ComponentInterface); ok {
		return cpnIface, nil
	}
	return nil, fmt.Errorf("component %s does not implement types.ComponentInterface", componentName)
}

// createParamWrapper creates a parameter instance using the registry
func createParamWrapper(paramName string) (interface{}, error) {
	return DefaultRegistry.CreateParam(paramName)
}
