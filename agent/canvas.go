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

package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"ragflow/agent/component"
	"ragflow/agent/types"
	"ragflow/common"
)

// DSL represents the workflow definition
type DSL struct {
	Components map[string]*ComponentDef `json:"components"`
	History    []map[string]interface{} `json:"history"`
	Path       []string                 `json:"path"`
	Retrieval  []map[string]interface{} `json:"retrieval"`
	Globals    map[string]interface{}   `json:"globals"`
	Variables  map[string]interface{}   `json:"variables"`
	Memory     []interface{}            `json:"memory"`
	Graph      map[string]interface{}   `json:"graph"`
	TaskID     string                   `json:"task_id"`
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

// RuntimeComponent represents a component at runtime
type RuntimeComponent struct {
	Def      *ComponentDef
	Instance interface{} // ComponentInterface from component package
	Outputs  map[string]interface{}
}

// Graph represents the workflow graph
type Graph struct {
	path       []string
	components map[string]*RuntimeComponent
	error      string
	dsl        *DSL
	tenantID   string
	taskID     string
	sessionID  string
}

// NewGraph creates a new Graph from DSL JSON
// Python equivalent: Graph.__init__(dsl, tenant_id, task_id)
//
// Python logic:
//
//	def __init__(self, dsl: str, tenant_id=None, task_id=None):
//	    self.path = []
//	    self.components = {}
//	    self.error = ""
//	    self.dsl = json.loads(dsl)
//	    self._tenant_id = tenant_id
//	    self.task_id = task_id if task_id else get_uuid()
//	    self._thread_pool = ThreadPoolExecutor(max_workers=5)
//	    self.load()
func NewGraph(dslJSON string, tenantID, taskID string, sessionID string) (*Graph, error) {
	// Python: self.dsl = json.loads(dsl)
	var dsl DSL
	if err := json.Unmarshal([]byte(dslJSON), &dsl); err != nil {
		return nil, fmt.Errorf("failed to parse DSL: %w", err)
	}

	// Python: self.task_id = task_id if task_id else get_uuid()
	if taskID == "" {
		taskID = common.GetUUID()
	}

	g := &Graph{
		path:       []string{},                         // Python: self.path = []
		components: make(map[string]*RuntimeComponent), // Python: self.components = {}
		error:      "",                                 // Python: self.error = ""
		dsl:        &dsl,
		tenantID:   tenantID, // Python: self._tenant_id = tenant_id
		taskID:     taskID,
		sessionID:  sessionID,
	}

	// Python: self.load()
	if err := g.load(); err != nil {
		return nil, err
	}

	return g, nil
}

// ComponentCreator is a function that creates component instances
// Python: component_class(cpn["obj"]["component_name"])(self, k, param)
type ComponentCreator func(componentName string, canvas interface{}, id string, param interface{}) (interface{}, error)

// ParamCreator is a function that creates parameter instances
// Python: component_class(cpn["obj"]["component_name"] + "Param")()
type ParamCreator func(paramName string) (interface{}, error)

// ParamUpdater is a function that updates parameter with values
// Python: param.update(cpn["obj"]["params"])
type ParamUpdater func(param interface{}, values map[string]interface{}) error

// ParamChecker is a function that validates parameter
// Python: param.check()
type ParamChecker func(param interface{}) error

// load initializes components from DSL
// Python equivalent: Graph.load()
//
// Python logic:
//
//	def load(self):
//	    self.components = self.dsl["components"]
//	    cpn_nms = set([])
//	    for k, cpn in self.components.items():
//	        cpn_nms.add(cpn["obj"]["component_name"])
//	        param = component_class(cpn["obj"]["component_name"] + "Param")()
//	        param.update(cpn["obj"]["params"])
//	        try:
//	            param.check()
//	        except Exception as e:
//	            raise ValueError(self.get_component_name(k) + f": {e}")
//	        cpn["obj"] = component_class(cpn["obj"]["component_name"])(self, k, param)
//	    self.path = self.dsl["path"]
func (g *Graph) load() error {
	for k, cpnDef := range g.dsl.Components {
		if cpnDef.Obj == nil {
			continue
		}

		componentName := cpnDef.Obj.ComponentName
		common.Debugf("[canvas.load] Component %s: downstream=%v, upstream=%v", k, cpnDef.Downstream, cpnDef.Upstream)

		rc := &RuntimeComponent{
			Def:     cpnDef,
			Outputs: make(map[string]interface{}),
		}

		// Python: param = component_class(cpn["obj"]["component_name"] + "Param")()
		// Create parameter instance using types.CreateParam
		var param interface{}
		var err error
		param, err = types.CreateParam(componentName + "Param")
		if err != nil {
			common.Warnf("Failed to create param for %s: %v", componentName, err)
		}

		// Python: param.update(cpn["obj"]["params"])
		// Update param with DSL values
		if param != nil && cpnDef.Obj.Params != nil {
			if componentName == "Retrieval" {
				common.Debugf("[canvas.load] Retrieval cpnDef.Obj.Params=%v", cpnDef.Obj.Params)
				if kbIDs, ok := cpnDef.Obj.Params["kb_ids"]; ok {
					common.Debugf("[canvas.load] Retrieval kb_ids in Params: %v", kbIDs)
				} else {
					common.Debugf("[canvas.load] Retrieval kb_ids NOT in Params!")
				}
			}
			// Try with error return first (ComponentParamBase.Update signature)
			if updater, ok := param.(interface {
				Update(map[string]interface{}) error
			}); ok {
				updater.Update(cpnDef.Obj.Params)
			} else if updater, ok := param.(interface{ Update(map[string]interface{}) }); ok {
				// Fallback to no-error signature
				updater.Update(cpnDef.Obj.Params)
			}
			if componentName == "Retrieval" {
				if compParam, ok := param.(interface{ GetInputs() map[string]interface{} }); ok {
					common.Debugf("[canvas.load] Retrieval after Update, param.Inputs=%v", compParam.GetInputs())
				}
			}
		}

		// Python: param.check()
		// Validate param
		if param != nil {
			if checker, ok := param.(interface{ Check() error }); ok {
				if err := checker.Check(); err != nil {
					return fmt.Errorf("%s: %v", g.GetComponentName(k), err)
				}
			}
		}

		// Python: cpn["obj"] = component_class(cpn["obj"]["component_name"])(self, k, param)
		// Create component instance using types.CreateComponent
		instance, err := types.CreateComponent(
			componentName,
			g,
			k,
			param,
		)
		if err != nil {
			common.Warnf("Failed to create component %s: %v", componentName, err)
		} else {
			rc.Instance = instance
		}

		g.components[k] = rc
	}

	// Python: self.path = self.dsl["path"]
	g.path = g.dsl.Path
	return nil
}

// String serializes the graph to JSON
func (g *Graph) String() string {
	g.dsl.Path = g.path
	g.dsl.TaskID = g.taskID
	data, _ := json.Marshal(g.dsl)
	return string(data)
}

// Reset resets the graph state
func (g *Graph) Reset() {
	g.path = []string{}
	for _, rc := range g.components {
		rc.Outputs = make(map[string]interface{})
	}
}

// GetComponentName returns the display name for a component
func (g *Graph) GetComponentName(cpnID string) string {
	if nodes, ok := g.dsl.Graph["nodes"].([]interface{}); ok {
		for _, n := range nodes {
			if node, ok := n.(map[string]interface{}); ok {
				if node["id"] == cpnID {
					if data, ok := node["data"].(map[string]interface{}); ok {
						if name, ok := data["name"].(string); ok {
							return name
						}
					}
				}
			}
		}
	}
	return ""
}

// GetComponentThoughts returns the thoughts from a component
// Python: def get_component_thoughts(self, cpn_id) -> str: return self.components.get(cpn_id)["obj"].thoughts()
func (g *Graph) GetComponentThoughts(cpnID string) string {
	if cpn, ok := g.components[cpnID]; ok {
		if cpn.Instance != nil {
			// Try to call Thoughts() if the component implements it
			if t, ok := cpn.Instance.(interface{ Thoughts() string }); ok {
				return t.Thoughts()
			}
		}
	}
	return ""
}

// GetComponentType returns the component type
// Python: def get_component_type(self, cpn_id) -> str: return self.components.get(cpn_id)["obj"].component_name
func (g *Graph) GetComponentType(cpnID string) string {
	if cpn, ok := g.components[cpnID]; ok {
		return cpn.Def.Obj.ComponentName
	}
	return ""
}

// GetComponent returns a runtime component by ID (interface{} for CanvasInterface compatibility)
func (g *Graph) GetComponent(cpnID string) interface{} {
	return g.components[cpnID]
}

// getComponent returns a runtime component by ID (internal use with concrete type)
func (g *Graph) getComponent(cpnID string) *RuntimeComponent {
	return g.components[cpnID]
}

// GetComponentInstance returns a component instance by ID
// This implements part of the CanvasInterface for component package
func (g *Graph) GetComponentInstance(cpnID string) interface{} {
	if rc := g.components[cpnID]; rc != nil {
		return rc.Instance
	}
	return nil
}

// GetComponentDownstream returns downstream component IDs
func (g *Graph) GetComponentDownstream(cpnID string) []string {
	if rc := g.components[cpnID]; rc != nil && rc.Def != nil {
		return rc.Def.Downstream
	}
	return nil
}

// GetTenantID returns the tenant ID
func (g *Graph) GetTenantID() string {
	return g.tenantID
}

// GetTaskID returns the task ID
func (g *Graph) GetTaskID() string {
	return g.taskID
}

// imgTagPattern matches <img> tags and <br> tags in content
var imgTagPattern = regexp.MustCompile(`</?br\s*/?>|<img\s+src=['"][^'"]*['"]\s*/?>`)

func (g *Graph) GetSessionID() string {
	return g.sessionID
}

// GetHistory returns conversation history
func (g *Graph) GetHistory(windowSize int) []map[string]interface{} {
	if windowSize <= 0 {
		return nil
	}

	var convs []map[string]interface{}
	history := g.dsl.History

	start := 0
	if len(history) > windowSize*2 {
		start = len(history) - windowSize*2
	}

	for _, m := range history[start:] {
		//if m, ok := h.(map[string]interface{}); ok {
		role, _ := m["role"].(string)
		content := ""
		if obj, ok := m["content"].(map[string]interface{}); ok {
			content, _ = obj["content"].(string)
		} else if s, ok := m["content"].(string); ok {
			content = s
		}
		if role == "assistant" {
			//过滤掉content中的 <img src="图片地址"/> 标签
			content = imgTagPattern.ReplaceAllString(content, "")

			if content == "" && len(convs) > 1 && convs[len(convs)-1]["role"] == "user" {
				convs = convs[:len(convs)-2]
				continue
			}
		}
		convs = append(convs, map[string]interface{}{
			"role":    role,
			"content": content,
		})
		//}
	}
	return convs
}

// Variable pattern for matching {component_id@variable_name} or {sys.xxx}
var variablePattern = regexp.MustCompile(VariableRefPattern)

// GetValueWithVariable resolves variable references in a string
func (g *Graph) GetValueWithVariable(value string) interface{} {
	var outParts []string
	last := 0

	for _, match := range variablePattern.FindAllStringSubmatchIndex(value, -1) {
		outParts = append(outParts, value[last:match[0]])

		key := value[match[2]:match[3]]
		v := g.GetVariableValue(key)

		var rep string
		if v == nil {
			rep = ""
		} else if s, ok := v.(string); ok {
			rep = s
		} else {
			data, _ := json.Marshal(v)
			rep = string(data)
		}

		outParts = append(outParts, rep)
		last = match[1]
	}

	outParts = append(outParts, value[last:])
	return strings.Join(outParts, "")
}

// GetVariableValue gets a variable value by expression
func (g *Graph) GetVariableValue(exp string) interface{} {
	exp = strings.Trim(exp, "{} ")

	if !strings.Contains(exp, "@") {
		return g.dsl.Globals[exp]
	}

	parts := strings.SplitN(exp, "@", 2)
	cpnID := parts[0]
	varNm := parts[1]

	cpn := g.getComponent(cpnID)
	if cpn == nil {
		common.Warnf("Can't find variable: '%s@%s'", cpnID, varNm)
		return nil
	}

	// Split variable name for nested access
	varParts := strings.SplitN(varNm, ".", 2)
	rootKey := varParts[0]
	rest := ""
	if len(varParts) > 1 {
		rest = varParts[1]
	}

	rootVal := cpn.Outputs[rootKey]

	if rest == "" {
		return rootVal
	}

	return g.getVariableParamValue(rootVal, rest)
}

func (g *Graph) getVariableParamValue(obj interface{}, path string) interface{} {
	if path == "" {
		return obj
	}

	cur := obj
	for _, key := range strings.Split(path, ".") {
		if cur == nil {
			return nil
		}

		if s, ok := cur.(string); ok {
			var parsed interface{}
			if err := json.Unmarshal([]byte(s), &parsed); err == nil {
				cur = parsed
			} else {
				return nil
			}
		}

		if m, ok := cur.(map[string]interface{}); ok {
			cur = m[key]
			continue
		}

		if arr, ok := cur.([]interface{}); ok {
			var idx int
			if _, err := fmt.Sscanf(key, "%d", &idx); err == nil && idx >= 0 && idx < len(arr) {
				cur = arr[idx]
				continue
			}
			return nil
		}

		return nil
	}

	return cur
}

// SetVariableValue sets a variable value
func (g *Graph) SetVariableValue(exp string, value interface{}) {
	exp = strings.Trim(exp, "{} ")

	if !strings.Contains(exp, "@") {
		g.dsl.Globals[exp] = value
		return
	}

	parts := strings.SplitN(exp, "@", 2)
	cpnID := parts[0]
	varNm := parts[1]

	cpn := g.getComponent(cpnID)
	if cpn == nil {
		common.Warnf("Can't find variable: '%s@%s'", cpnID, varNm)
		return
	}

	varParts := strings.SplitN(varNm, ".", 2)
	rootKey := varParts[0]

	if len(varParts) == 1 {
		cpn.Outputs[rootKey] = value
		return
	}

	rootVal := cpn.Outputs[rootKey]
	if rootVal == nil {
		rootVal = make(map[string]interface{})
	}

	updatedVal := g.setVariableParamValue(rootVal, varParts[1], value)
	cpn.Outputs[rootKey] = updatedVal
}

func (g *Graph) setVariableParamValue(obj interface{}, path string, value interface{}) interface{} {
	if path == "" {
		return value
	}

	m, ok := obj.(map[string]interface{})
	if !ok {
		m = make(map[string]interface{})
	}

	keys := strings.Split(path, ".")
	cur := m

	for i, key := range keys[:len(keys)-1] {
		if _, ok := cur[key]; !ok {
			cur[key] = make(map[string]interface{})
		}
		if next, ok := cur[key].(map[string]interface{}); ok {
			cur = next
		} else {
			cur[key] = make(map[string]interface{})
			cur = cur[key].(map[string]interface{})
		}
		_ = i
	}

	cur[keys[len(keys)-1]] = value
	return m
}

// IsCanceled checks if the task has been canceled
func (g *Graph) IsCanceled() bool {
	// TODO: Implement Redis check for cancellation
	return false
}

// IsReff checks if an expression is a valid reference
func (g *Graph) IsReff(exp string) bool {
	exp = strings.Trim(exp, "{}")
	if !strings.Contains(exp, "@") {
		_, ok := g.dsl.Globals[exp]
		return ok
	}

	parts := strings.Split(exp, "@")
	if len(parts) != 2 {
		return false
	}

	return g.getComponent(parts[0]) != nil
}

// GetReference returns the current reference data
func (g *Graph) GetReference() map[string]interface{} {
	if len(g.dsl.Retrieval) == 0 {
		return map[string]interface{}{"chunks": map[string]interface{}{}, "doc_aggs": map[string]interface{}{}}
	}
	return g.dsl.Retrieval[len(g.dsl.Retrieval)-1]
}

// AddReference adds reference chunks and doc info
func (g *Graph) AddReference(chunks []interface{}, docInfos []interface{}) {
	if len(g.dsl.Retrieval) == 0 {
		g.dsl.Retrieval = []map[string]interface{}{{"chunks": map[string]interface{}{}, "doc_aggs": map[string]interface{}{}}}
	}

	r := g.dsl.Retrieval[len(g.dsl.Retrieval)-1]
	chunksMap, _ := r["chunks"].(map[string]interface{})
	if chunksMap == nil {
		chunksMap = make(map[string]interface{})
		r["chunks"] = chunksMap
	}

	docAggs, _ := r["doc_aggs"].(map[string]interface{})
	if docAggs == nil {
		docAggs = make(map[string]interface{})
		r["doc_aggs"] = docAggs
	}

	for _, ck := range chunks {
		if chunkMap, ok := ck.(map[string]interface{}); ok {
			if id, ok := chunkMap["id"].(string); ok {
				chunksMap[id] = chunkMap
			}
		}
	}

	for _, doc := range docInfos {
		if docMap, ok := doc.(map[string]interface{}); ok {
			if name, ok := docMap["doc_name"].(string); ok {
				docAggs[name] = docMap
			}
		}
	}
}

// Canvas extends Graph with conversation handling
type Canvas struct {
	*Graph
	history   []map[string]interface{}
	variables map[string]interface{}
	memory    []interface{}
	messageID string
}

// NewCanvas creates a new Canvas from DSL JSON
func NewCanvas(dslJSON string, tenantID, taskID string, sessionID string) (*Canvas, error) {
	var dsl DSL
	if err := json.Unmarshal([]byte(dslJSON), &dsl); err != nil {
		return nil, err
	}

	if dsl.Globals == nil {
		dsl.Globals = map[string]interface{}{
			"sys.query":              "",
			"sys.user_id":            tenantID,
			"sys.conversation_turns": 0,
			"sys.files":              []interface{}{},
		}
	}

	updatedDSL, _ := json.Marshal(dsl)

	graph, err := NewGraph(string(updatedDSL), tenantID, taskID, sessionID)
	if err != nil {
		return nil, err
	}

	return &Canvas{
		Graph:     graph,
		history:   dsl.History,
		variables: dsl.Variables,
		memory:    dsl.Memory,
	}, nil
}

// Run executes the workflow with the given query
func (c *Canvas) Run(ctx context.Context, query string, kwargs map[string]interface{}) (<-chan WorkflowEvent, error) {
	out := make(chan WorkflowEvent, 100)

	go func() {
		defer close(out)

		startTime := time.Now()
		c.messageID = common.GetUUID()
		createdAt := time.Now().Unix()

		c.addUserInput(query)

		for _, rc := range c.components {
			rc.Outputs = make(map[string]interface{})
		}

		if query != "" {
			c.dsl.Globals["sys.query"] = query
		}
		if userID, ok := kwargs["user_id"]; ok {
			c.dsl.Globals["sys.user_id"] = userID
		}

		turns := 0
		if t, ok := c.dsl.Globals["sys.conversation_turns"].(float64); ok {
			turns = int(t)
		}
		c.dsl.Globals["sys.conversation_turns"] = turns + 1

		if c.IsCanceled() {
			common.Infof("sessionId=%s, Task has been canceled", c.sessionID)
			return
		}

		if len(c.path) == 0 || !strings.Contains(strings.ToLower(c.path[len(c.path)-1]), "userfillup") {
			c.path = append(c.path, "begin")
			c.dsl.Retrieval = append(c.dsl.Retrieval, map[string]interface{}{"chunks": map[string]interface{}{}, "doc_aggs": map[string]interface{}{}})
		}

		c.executeWorkflow(ctx, out, kwargs, startTime, createdAt)
	}()

	return out, nil
}

// executeWorkflow follows Python canvas.py logic:
// 1. For begin/userfillup: pass {"inputs": kwargs.get("inputs", {})}
// 2. For others: call component's GetInput() to get resolved inputs
// 3. Call component.Invoke() and sync outputs
func (c *Canvas) executeWorkflow(ctx context.Context, out chan<- WorkflowEvent, kwargs map[string]interface{}, startTime time.Time, createdAt int64) {
	idx := len(c.path) - 1
	partials := []string{} // Track components with deferred node_finished (Python: partials = [])

	for idx < len(c.path) {
		if c.IsCanceled() {
			c.error = "Task has been canceled"
			break
		}

		to := len(c.path)

		// Execute components
		i := idx
		for i < to {
			cpnID := c.path[i]
			cpn := c.getComponent(cpnID)
			if cpn == nil {
				i++
				continue
			}

			componentName := strings.ToLower(cpn.Def.Obj.ComponentName)
			cpn.Outputs["_created_time"] = float64(time.Now().UnixNano()) / 1e9

			// Prepare call kwargs based on component type (following Python _run_batch logic)
			var callKwargs map[string]interface{}
			var shouldInvoke bool

			if componentName == "begin" || componentName == "userfillup" {
				// Begin and UserFillUp: call_kwargs = {"inputs": kwargs.get("inputs", {})}
				callKwargs = map[string]interface{}{}

				if inputs, ok := kwargs["inputs"]; ok {
					callKwargs["inputs"] = inputs
				} else {
					callKwargs["inputs"] = map[string]interface{}{}
				}
				shouldInvoke = true
				i++
			} else {
				// Python logic (for...else construct):
				// for _, ele in cpn.get_input_elements().items():
				//     if isinstance(ele, dict) and ele.get("_cpn_id") and
				//        ele.get("_cpn_id") not in self.path[:i] and
				//        self.path[0].lower().find("userfillup") < 0:
				//         self.path.pop(i)  # Remove CURRENT component (not dependency)
				//         t -= 1
				//         break
				// else:  # No break = all dependencies satisfied
				//     call_kwargs = cpn.get_input()
				//     task_fn = cpn.invoke
				//     i += 1
				//
				// If a component's dependency (_cpn_id) hasn't been executed yet (not in path[:i]),
				// remove the CURRENT component from path so it can be processed later
				// (it will be re-added when the dependency's downstream extends the path)
				canExecute := true
				if cpn.Instance != nil {
					if getter, ok := cpn.Instance.(interface{ GetInputElements() map[string]interface{} }); ok {
						inputElements := getter.GetInputElements()
						for _, ele := range inputElements {
							// Only process elements that are maps (from GetInputElementsFromText)
							if eleMap, ok := ele.(map[string]interface{}); ok {
								// Python: ele.get("_cpn_id") - check if dependency component ID exists
								if depCpnID, exists := eleMap["_cpn_id"]; exists {
									depCpnIDStr, isStr := depCpnID.(string)
									if isStr && depCpnIDStr != "" {
										// Python: ele.get("_cpn_id") not in self.path[:i]
										// Check if dependency component has been executed (is in path before current index)
										dependencyExecuted := false
										for j := 0; j < i; j++ {
											if c.path[j] == depCpnIDStr {
												dependencyExecuted = true
												break
											}
										}
										// Python: self.path[0].lower().find("userfillup") < 0
										// Check if first component in path is NOT userfillup
										isNotUserFillUp := len(c.path) == 0 || !strings.Contains(strings.ToLower(c.path[0]), "userfillup")

										// If dependency NOT executed AND path doesn't start with userfillup
										// -> Remove CURRENT component from path (defer it)
										if !dependencyExecuted && isNotUserFillUp {
											// Python: self.path.pop(i) - remove current component
											c.path = append(c.path[:i], c.path[i+1:]...)
											// Python: t -= 1 - adjust upper bound
											to--
											canExecute = false
											break // Python: break out of for loop
										}
									}
								}
							}
						}
					}
				}

				// Python for...else: if no break occurred (all dependencies satisfied)
				if canExecute {
					// Python: call_kwargs = cpn.get_input()
					callKwargs = c.getComponentInput(cpn)
					shouldInvoke = true
					// Python: i += 1
					i++
				}
				// If canExecute is false, i stays the same, next iteration will check
				// the new component that moved into this index position
			}

			// Skip if should not invoke
			if !shouldInvoke {
				continue
			}

			// Invoke the component using instance's Invoke method
			c.invokeComponent(ctx, cpn, callKwargs)

			// Sync outputs from component instance (Python: cpn_obj.output())
			c.syncComponentOutputs(cpn)

			// Calculate elapsed time
			createdTime, _ := cpn.Outputs["_created_time"].(float64)
			elapsedTime := float64(time.Now().UnixNano())/1e9 - createdTime
			cpn.Outputs["_elapsed_time"] = elapsedTime

			// Check for errors
			if errStr, ok := cpn.Outputs["_ERROR"].(string); ok && errStr != "" {
				c.error = errStr
			}

			// Post-processing of component invocation (Python canvas.py lines 482-601)
			c.postProcessComponent(ctx, out, cpn, cpnID, componentName, callKwargs, createdAt, &partials)

			// Handle path extension based on component type
			if c.error == "" {
				c.extendPathFromComponent(cpn, componentName)
			}
		}

		if c.error != "" {
			common.Errorf("Runtime Error: %s", c.error)
			break
		}

		idx = to

		// Handle UserFillUp components (Python canvas.py lines 608-622)
		if c.hasUserFillUpInRemainingPath(idx) {
			if c.handleUserFillUp(ctx, out, kwargs, idx, createdAt) {
				return
			}
		}
	}

	c.path = c.path[:idx]

	/*
		// Emit final event
		if c.error == "" {
			var outputs interface{}
			if len(c.path) > 0 {
				if lastCpn := c.getComponent(c.path[len(c.path)-1]); lastCpn != nil {
					outputs = lastCpn.Outputs
					// Add to history
					c.history = append(c.history, map[string]interface{}{
						"role":    "assistant",
						"content": lastCpn.Outputs,
					})
				}
			}

		} else if strings.Contains(c.error, "Task has been canceled") {
			out <- WorkflowEvent{
				Event:     "workflow_finished",
				MessageID: c.messageID,
				CreatedAt: createdAt,
				TaskID:    c.taskID,
				Data: map[string]interface{}{
					"inputs":       kwargs,
					"outputs":      "Task has been canceled",
					"elapsed_time": time.Since(startTime).Seconds(),
				},
			}
		}*/
}

// processBeginInputs processes inputs from the Begin component's DSL params
func (c *Canvas) processBeginInputs(cpn *RuntimeComponent, callKwargs map[string]interface{}) {
	if params := cpn.Def.Obj.Params; params != nil {
		if inputs, ok := params["inputs"].(map[string]interface{}); ok {
			for key, inputDef := range inputs {
				if inputMap, ok := inputDef.(map[string]interface{}); ok {
					if value, exists := inputMap["value"]; exists {
						// Store in outputs for downstream access
						cpn.Outputs[key] = value
						// Also set in globals for sys.xxx pattern
						if strings.HasPrefix(key, "llmVars.") {
							c.dsl.Globals[key] = value
						}
					}
				}
			}
		}
	}
}

// resolveComponentInputs resolves variable references for component inputs
func (c *Canvas) resolveComponentInputs(cpn *RuntimeComponent) map[string]interface{} {
	result := make(map[string]interface{})
	if params := cpn.Def.Obj.Params; params != nil {
		if inputs, ok := params["inputs"].(map[string]interface{}); ok {
			for key, inputDef := range inputs {
				if inputMap, ok := inputDef.(map[string]interface{}); ok {
					if value, exists := inputMap["value"]; exists {
						// Check if value is a variable reference
						if strVal, ok := value.(string); ok && c.IsReff(strVal) {
							result[key] = c.GetVariableValue(strVal)
						} else {
							result[key] = value
						}
					}
				}
			}
		}
	}
	return result
}

// ComponentInputGetter interface for getting component inputs
type ComponentInputGetter interface {
	GetInput(key string) interface{}
}

// getComponentInput gets inputs from component instance
// Python: call_kwargs = cpn.get_input() where cpn = self.get_component_obj(path[i])
func (c *Canvas) getComponentInput(cpn *RuntimeComponent) map[string]interface{} {
	// Python: cpn.get_input() calls the component's get_input() method directly
	// Python: cpn = self.get_component_obj(path[i]) returns components[cpn_id]["obj"]
	// In Go: cpn.Instance is the component object (ComponentInterface)
	if cpn.Instance != nil {
		if getter, ok := cpn.Instance.(ComponentInputGetter); ok {
			// Python: call_kwargs = cpn.get_input()
			if result, ok := getter.GetInput("").(map[string]interface{}); ok {
				return result
			}
			return make(map[string]interface{})
		}
	}
	return c.resolveComponentInputs(cpn)
}

// ComponentOutputGetter interface for getting component outputs
type ComponentOutputGetter interface {
	Output(key string) interface{}
	Error() string
}

// syncComponentOutputs syncs outputs from component instance to RuntimeComponent
// This mirrors Python's cpn_obj.output() behavior
func (c *Canvas) syncComponentOutputs(cpn *RuntimeComponent) {
	if cpn.Instance == nil {
		return
	}

	if getter, ok := cpn.Instance.(ComponentOutputGetter); ok {
		// Sync common output keys
		outputKeys := []string{"content", "_next", "attachment", "tips", "items", "result"}
		for _, key := range outputKeys {
			if val := getter.Output(key); val != nil {
				cpn.Outputs[key] = val
			}
		}

		// Sync error
		if errStr := getter.Error(); errStr != "" {
			cpn.Outputs["_ERROR"] = errStr
		}
	}
}

// ComponentInvoker is the interface that components must implement
type ComponentInvoker interface {
	Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error)
	Output(key string) interface{}
	Error() string
}

// invokeComponent invokes a component's logic
// This uses the component's Instance.Invoke() method if available
func (c *Canvas) invokeComponent(ctx context.Context, cpn *RuntimeComponent, kwargs map[string]interface{}) {
	componentName := strings.ToLower(cpn.Def.Obj.ComponentName)
	common.Debugf("Invoking component: %s", cpn.Def.Obj.ComponentName)

	// Try to use the component instance's Invoke method
	if cpn.Instance != nil {
		if invoker, ok := cpn.Instance.(ComponentInvoker); ok {
			outputs, err := invoker.Invoke(ctx, kwargs)
			if err != nil {
				cpn.Outputs["_ERROR"] = err.Error()
				common.Errorf("Component %s error: %v", componentName, err)
			} else {
				// Copy outputs from component to RuntimeComponent.Outputs
				for k, v := range outputs {
					cpn.Outputs[k] = v
				}
			}
			// Check for error in component
			if errStr := invoker.Error(); errStr != "" {
				cpn.Outputs["_ERROR"] = errStr
			}
			return
		}
	}

	// Fallback: handle components without Instance (legacy handling)
	switch componentName {
	case "begin":
		// Begin processes inputs from DSL params
		c.processBeginInputs(cpn, kwargs)
		common.Debugf("Executed Begin component (fallback)")

	case "message":
		// Message component outputs a static message
		if msg, ok := cpn.Def.Obj.Params["message"].(string); ok {
			resolved := c.GetValueWithVariable(msg)
			cpn.Outputs["content"] = resolved
		}

	case "switch", "categorize":
		// Switch/Categorize evaluates conditions and sets _next
		next := c.evaluateSwitchConditions(cpn, kwargs)
		cpn.Outputs["_next"] = next

	case "llm", "agent":
		common.Debugf("Executing %s component - LLM call placeholder", componentName)
		cpn.Outputs["content"] = "[LLM response placeholder]"

	case "iteration":
		if itemsRef, ok := cpn.Def.Obj.Params["items_ref"].(string); ok {
			items := c.GetVariableValue(itemsRef)
			cpn.Outputs["items"] = items
		}

	case "variableassigner":
		c.executeVariableAssigner(cpn)

	default:
		common.Debugf("Executing component: %s (generic handler)", componentName)
		for k, v := range kwargs {
			cpn.Outputs[k] = v
		}
	}
}

// evaluateSwitchConditions evaluates switch/categorize conditions
func (c *Canvas) evaluateSwitchConditions(cpn *RuntimeComponent, kwargs map[string]interface{}) []string {
	var nextPaths []string

	if conditions, ok := cpn.Def.Obj.Params["conditions"].([]interface{}); ok {
		for _, cond := range conditions {
			if condMap, ok := cond.(map[string]interface{}); ok {
				if c.evaluateCondition(condMap, kwargs) {
					if to, ok := condMap["to"].(string); ok {
						nextPaths = append(nextPaths, to)
						break // Take first matching condition
					}
				}
			}
		}
	}

	// Default case
	if len(nextPaths) == 0 && len(cpn.Def.Downstream) > 0 {
		nextPaths = append(nextPaths, cpn.Def.Downstream[len(cpn.Def.Downstream)-1])
	}

	return nextPaths
}

// evaluateCondition evaluates a single condition
func (c *Canvas) evaluateCondition(condMap map[string]interface{}, kwargs map[string]interface{}) bool {
	// Simple condition evaluation - can be extended
	if varRef, ok := condMap["variable"].(string); ok {
		value := c.GetVariableValue(varRef)
		op, _ := condMap["operator"].(string)
		expected := condMap["value"]

		switch op {
		case "equals", "==":
			return fmt.Sprintf("%v", value) == fmt.Sprintf("%v", expected)
		case "not_equals", "!=":
			return fmt.Sprintf("%v", value) != fmt.Sprintf("%v", expected)
		case "contains":
			return strings.Contains(fmt.Sprintf("%v", value), fmt.Sprintf("%v", expected))
		case "not_empty":
			return value != nil && fmt.Sprintf("%v", value) != ""
		case "empty":
			return value == nil || fmt.Sprintf("%v", value) == ""
		}
	}
	return false
}

// executeVariableAssigner executes variable assignment operations
func (c *Canvas) executeVariableAssigner(cpn *RuntimeComponent) {
	if variables, ok := cpn.Def.Obj.Params["variables"].([]interface{}); ok {
		for _, item := range variables {
			if varItem, ok := item.(map[string]interface{}); ok {
				variable, _ := varItem["variable"].(string)
				operator, _ := varItem["operator"].(string)
				parameter := varItem["parameter"]

				if variable == "" {
					continue
				}

				currentValue := c.GetVariableValue(variable)
				newValue := c.applyOperator(currentValue, operator, parameter)
				c.SetVariableValue(variable, newValue)
			}
		}
	}
}

// applyOperator applies an operator to a value
func (c *Canvas) applyOperator(current interface{}, operator string, parameter interface{}) interface{} {
	switch operator {
	case "set", "=":
		if paramStr, ok := parameter.(string); ok && c.IsReff(paramStr) {
			return c.GetVariableValue(paramStr)
		}
		return parameter
	case "append":
		if arr, ok := current.([]interface{}); ok {
			return append(arr, parameter)
		}
		return []interface{}{current, parameter}
	case "add", "+":
		if num, ok := current.(float64); ok {
			if pNum, ok := parameter.(float64); ok {
				return num + pNum
			}
		}
		return current
	default:
		return parameter
	}
}

// extendPathFromComponent extends the path based on component type and outputs
func (c *Canvas) extendPathFromComponent(cpn *RuntimeComponent, componentName string) {
	// Helper to append path safely (Python: _append_path)
	appendPath := func(cpnID string) {
		if len(c.path) > 0 && c.path[len(c.path)-1] == cpnID {
			return
		}
		c.path = append(c.path, cpnID)
	}

	// Helper to extend path (Python: _extend_path)
	extendPath := func(cpnIDs []string) {
		for _, cpnID := range cpnIDs {
			appendPath(cpnID)
		}
	}

	switch componentName {
	case "iterationitem", "loopitem":
		// Check if iteration/loop ended (Python lines 588-591)
		if cpn.Instance != nil {
			if ender, ok := cpn.Instance.(interface{ End() bool }); ok && ender.End() {
				// Get parent's downstream
				if parentCpn := c.getComponent(cpn.Def.ParentID); parentCpn != nil {
					extendPath(parentCpn.Def.Downstream)
				}
				return
			}
		}
		// Normal downstream for iteration item
		extendPath(cpn.Def.Downstream)

	case "switch", "categorize":
		// Use _next from outputs (Python line 593)
		if next, ok := cpn.Outputs["_next"].([]string); ok {
			extendPath(next)
		} else if next, ok := cpn.Outputs["_next"].([]interface{}); ok {
			for _, n := range next {
				if nStr, ok := n.(string); ok {
					appendPath(nStr)
				}
			}
		}

	case "iteration", "loop":
		// Append the iteration/loop start component (Python line 595)
		if cpn.Instance != nil {
			if starter, ok := cpn.Instance.(interface{ GetStart() string }); ok {
				if startID := starter.GetStart(); startID != "" {
					appendPath(startID)
					return
				}
			}
		}
		// Fallback: find iteration/loop item
		for cid, comp := range c.components {
			if strings.ToLower(comp.Def.Obj.ComponentName) == componentName+"item" {
				if comp.Def.ParentID == c.path[len(c.path)-1] {
					c.path = append(c.path, cid)
					break
				}
			}
		}

	case "exitloop":
		// Extend with parent (loop) downstream (Python lines 596-597)
		if cpn.Instance != nil {
			if parentGetter, ok := cpn.Instance.(interface{ GetParent() interface{} }); ok {
				if parent := parentGetter.GetParent(); parent != nil {
					if parentCpn := c.getComponent(cpn.Def.ParentID); parentCpn != nil {
						if strings.ToLower(parentCpn.Def.Obj.ComponentName) == "loop" {
							extendPath(parentCpn.Def.Downstream)
							return
						}
					}
				}
			}
		}
		extendPath(cpn.Def.Downstream)

	default:
		// Check if no downstream and has parent (Python lines 598-599)
		if len(cpn.Def.Downstream) == 0 && cpn.Def.ParentID != "" {
			if cpn.Instance != nil {
				if parentGetter, ok := cpn.Instance.(interface{ GetParent() interface{} }); ok {
					if parent := parentGetter.GetParent(); parent != nil {
						if starter, ok := parent.(interface{ GetStart() string }); ok {
							if startID := starter.GetStart(); startID != "" {
								appendPath(startID)
								return
							}
						}
					}
				}
			}
		}
		// Normal downstream extension (Python line 601)
		extendPath(cpn.Def.Downstream)
	}
}

// isInPath checks if a component ID is already in the path
func (c *Canvas) isInPath(cpnID string) bool {
	for _, p := range c.path {
		if p == cpnID {
			return true
		}
	}
	return false
}

func (c *Canvas) addUserInput(question string) {
	c.history = append(c.history, map[string]interface{}{
		"role":    "user",
		"content": question,
	})
}

// GetPrologue returns the prologue message
func (c *Canvas) GetPrologue() string {
	if begin := c.getComponent("begin"); begin != nil {
		if prologue, ok := begin.Def.Obj.Params["prologue"].(string); ok {
			return prologue
		}
	}
	return "Hi! I'm your smart assistant. What can I do for you?"
}

// GetMode returns the workflow mode
func (c *Canvas) GetMode() string {
	if begin := c.getComponent("begin"); begin != nil {
		if mode, ok := begin.Def.Obj.Params["mode"].(string); ok {
			return mode
		}
	}
	return "conversational"
}

// GetComponentInputForm returns the input form for a component by ID
// Python: canvas.get_component_input_form(cpn_id)
func (c *Canvas) GetComponentInputForm(cpnID string) map[string]interface{} {
	cpn := c.getComponent(cpnID)
	if cpn == nil {
		return make(map[string]interface{})
	}
	if cpn.Instance != nil {
		if getter, ok := cpn.Instance.(interface{ GetInputForm() map[string]interface{} }); ok {
			return getter.GetInputForm()
		}
	}
	// Fallback to Params.Inputs if component doesn't have GetInputForm
	if inputs, ok := cpn.Def.Obj.Params["inputs"].(map[string]interface{}); ok {
		return inputs
	}
	return make(map[string]interface{})
}

// WorkflowEvent represents an event during workflow execution
// WorkflowEvent represents a workflow event (internal format)
// This format is used for canvas workflow events (node_started, message, etc.)
type WorkflowEvent struct {
	Event     string                 `json:"event"`
	MessageID string                 `json:"message_id"`
	CreatedAt int64                  `json:"created_at"`
	TaskID    string                 `json:"task_id"`
	Data      map[string]interface{} `json:"data"`
}

// buildOpenAIChunkData builds OpenAI-compatible streaming response data
// Python: response = {"id": ..., "choices": [...], "object": "chat.completion.chunk", ...}
func (c *Canvas) buildOpenAIChunkData(content string, isFinal bool) map[string]interface{} {
	finishReason := interface{}(nil)
	if isFinal {
		finishReason = "stop"
	}

	return map[string]interface{}{
		"id":      "chatcmpl-" + c.messageID,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   "ragflow",
		"choices": []map[string]interface{}{
			{
				"index": 0,
				"delta": map[string]interface{}{
					"role":    "assistant",
					"content": content,
				},
				"finish_reason": finishReason,
			},
		},
		"system_fingerprint": "",
		"usage":              nil,
	}
}

// buildOpenAIFinalChunk builds the final chunk with usage info
func (c *Canvas) buildOpenAIFinalChunk(promptTokens, completionTokens int) map[string]interface{} {
	return map[string]interface{}{
		"id":      "chatcmpl-" + c.messageID,
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   "ragflow",
		"choices": []map[string]interface{}{
			{
				"index": 0,
				"delta": map[string]interface{}{
					"content": nil,
				},
				"finish_reason": "stop",
			},
		},
		"system_fingerprint": "",
		"usage": map[string]interface{}{
			"prompt_tokens":     promptTokens,
			"completion_tokens": completionTokens,
			"total_tokens":      promptTokens + completionTokens,
		},
	}
}

// String serializes the canvas to JSON
func (c *Canvas) String() string {
	c.dsl.History = c.history
	c.dsl.Memory = c.memory
	return c.Graph.String()
}

// ResetCanvas resets the canvas state
func (c *Canvas) ResetCanvas(keepMemory bool) {
	c.Graph.Reset()
	if !keepMemory {
		c.history = nil
		c.memory = nil
		c.dsl.Retrieval = nil
	}
}

// postProcessComponent handles post-processing after component invocation
// This mirrors Python canvas.py lines 485-601
func (c *Canvas) postProcessComponent(ctx context.Context, out chan<- WorkflowEvent, cpn *RuntimeComponent, cpnID, componentName string, callKwargs map[string]interface{}, createdAt int64, partials *[]string) {
	otherBranch := false

	// Handle Message component specially (Python lines 485-549)
	if componentName == "message" {
		content := cpn.Outputs["content"]

		// Check if content is a StreamFunc (like Python's partial)
		if streamFn, ok := content.(component.StreamFuncSync); ok {
			// Execute the stream function to get actual content
			actualContent := streamFn()
			cpn.Outputs["content"] = actualContent

			// Non-streaming output - send as OpenAI-compatible format
			out <- WorkflowEvent{
				Event:     "message",
				MessageID: c.messageID,
				CreatedAt: createdAt,
				TaskID:    c.taskID,
				Data:      c.buildOpenAIChunkData(actualContent, false),
			}
		} else if streamCh, ok := content.(component.StreamFunc); ok {
			// Streaming output - send each chunk in OpenAI-compatible format
			var allContent strings.Builder
			for chunkContent := range streamCh() {
				allContent.WriteString(chunkContent)
				// Stream each chunk in OpenAI format
				out <- WorkflowEvent{
					Event:     "message",
					MessageID: c.messageID,
					CreatedAt: createdAt,
					TaskID:    c.taskID,
					Data:      c.buildOpenAIChunkData(chunkContent, false),
				}
			}
			cpn.Outputs["content"] = allContent.String()
		} else if content != nil {
			// Regular string content - send as OpenAI-compatible format
			contentStr := fmt.Sprintf("%v", content)
			out <- WorkflowEvent{
				Event:     "message",
				MessageID: c.messageID,
				CreatedAt: createdAt,
				TaskID:    c.taskID,
				Data:      c.buildOpenAIChunkData(contentStr, false),
			}
		}

		// Emit message_end event (Python lines 537-542)
		messageEnd := map[string]interface{}{}
		if attachment, ok := cpn.Outputs["attachment"].(map[string]interface{}); ok {
			messageEnd["attachment"] = attachment
		}
		// Check for citation in content
		if contentStr, ok := cpn.Outputs["content"].(string); ok {
			if regexp.MustCompile(`\[ID:[ 0-9]+\]`).MatchString(contentStr) {
				messageEnd["reference"] = c.GetReference()
			}
		}
		/*out <- WorkflowEvent{
			Event:     "message_end",
			MessageID: c.messageID,
			CreatedAt: createdAt,
			TaskID:    c.taskID,
			Data:      messageEnd,
		}*/

		// Process pending partials (Python lines 544-549)
		// Note: In Python, this loop processes components whose output
		// changed from partial to string. After Message's streaming consumes
		// a partial, the source component's output is updated.
		for len(*partials) > 0 {
			partialCpnID := (*partials)[0]
			partialCpn := c.getComponent(partialCpnID)
			if partialCpn == nil {
				*partials = (*partials)[1:]
				continue
			}
			partialContent := partialCpn.Outputs["content"]
			// Check if still a StreamFunc - if so, break and wait
			if _, isStream := partialContent.(component.StreamFuncSync); isStream {
				break
			}
			if _, isStream := partialContent.(component.StreamFunc); isStream {
				break
			}
			// Output is now resolved (string), emit node_finished
			c.emitNodeFinished(out, partialCpn, partialCpnID, createdAt)
			*partials = (*partials)[1:]
		}
	} else if content, ok := cpn.Outputs["content"]; ok && content != nil {
		// Non-message component with content
		/*out <- WorkflowEvent{
			Event:     "message",
			MessageID: c.messageID,
			CreatedAt: createdAt,
			TaskID:    c.taskID,
			Data: map[string]interface{}{
				"content": content,
			},
		}*/
	}

	// Handle errors and exception handler (Python lines 551-561)
	if c.error != "" {
		// Check for exception handler
		if cpn.Instance != nil {
			if exHandler, ok := cpn.Instance.(interface {
				ExceptionHandler() map[string]interface{}
			}); ok {
				ex := exHandler.ExceptionHandler()
				if ex != nil {
					if gotoPath, ok := ex["goto"].([]string); ok && len(gotoPath) > 0 {
						c.path = append(c.path, gotoPath...)
						otherBranch = true
						c.error = "" // Clear error since we have a handler
					} else if defaultVal, ok := ex["default_value"].(string); ok && defaultVal != "" {
						/*out <- WorkflowEvent{
							Event:     "message",
							MessageID: c.messageID,
							CreatedAt: createdAt,
							TaskID:    c.taskID,
							Data:      map[string]interface{}{"content": defaultVal},
						}
						out <- WorkflowEvent{
							Event:     "message_end",
							MessageID: c.messageID,
							CreatedAt: createdAt,
							TaskID:    c.taskID,
							Data:      map[string]interface{}{},
						}*/
						c.error = "" // Clear error since we have default value
					}
				}
			}
		}
	}

	// Handle node_finished for non-iteration/loop components (Python lines 563-571)
	if componentName != "iteration" && componentName != "loop" {
		content := cpn.Outputs["content"]
		_, isStreamSync := content.(component.StreamFuncSync)
		_, isStream := content.(component.StreamFunc)

		if isStreamSync || isStream {
			if c.error != "" {
				// If error, set content to nil and emit node_finished
				cpn.Outputs["content"] = nil
				c.emitNodeFinished(out, cpn, cpnID, createdAt)
			} else {
				// Add to partials for deferred node_finished
				*partials = append(*partials, cpnID)
			}
		} else {
			c.emitNodeFinished(out, cpn, cpnID, createdAt)
		}
	}

	// Handle special component types for path extension (Python lines 573-601)
	if otherBranch {
		return // Path already extended by exception handler
	}
}

// emitNodeFinished emits a node_finished event
func (c *Canvas) emitNodeFinished(out chan<- WorkflowEvent, cpn *RuntimeComponent, cpnID string, createdAt int64) {
	/*out <- WorkflowEvent{
		Event:     "node_finished",
		MessageID: c.messageID,
		CreatedAt: createdAt,
		TaskID:    c.taskID,
		Data: map[string]interface{}{
			"component_id":   cpnID,
			"component_name": c.GetComponentName(cpnID),
			"component_type": cpn.Def.Obj.ComponentName,
			"outputs":        cpn.Outputs,
			"error":          cpn.Outputs["_ERROR"],
			"elapsed_time":   cpn.Outputs["_elapsed_time"],
		},
	}*/
}

// hasUserFillUpInRemainingPath checks if there are UserFillUp components in remaining path
func (c *Canvas) hasUserFillUpInRemainingPath(idx int) bool {
	for i := idx; i < len(c.path); i++ {
		cpn := c.getComponent(c.path[i])
		if cpn != nil && strings.ToLower(cpn.Def.Obj.ComponentName) == "userfillup" {
			return true
		}
	}
	return false
}

// handleUserFillUp processes UserFillUp components (Python lines 608-622)
// Returns true if we should return from executeWorkflow
func (c *Canvas) handleUserFillUp(ctx context.Context, out chan<- WorkflowEvent, kwargs map[string]interface{}, idx int, createdAt int64) bool {
	// Reorder path: UserFillUp components first
	var userFillUpPath []string
	var otherPath []string

	for i := idx; i < len(c.path); i++ {
		cpn := c.getComponent(c.path[i])
		if cpn != nil && strings.ToLower(cpn.Def.Obj.ComponentName) == "userfillup" {
			userFillUpPath = append(userFillUpPath, c.path[i])
		} else {
			otherPath = append(otherPath, c.path[i])
		}
	}

	path := append(userFillUpPath, otherPath...)
	anotherInputs := make(map[string]interface{})
	//tips := ""

	for _, cpnID := range path {
		cpn := c.getComponent(cpnID)
		if cpn == nil {
			continue
		}

		if strings.ToLower(cpn.Def.Obj.ComponentName) == "userfillup" {
			// Invoke the UserFillUp component
			c.invokeComponent(ctx, cpn, map[string]interface{}{})
			c.syncComponentOutputs(cpn)

			// Get input elements
			if cpn.Instance != nil {
				if getter, ok := cpn.Instance.(interface {
					GetInputElements() map[string]interface{}
				}); ok {
					for k, v := range getter.GetInputElements() {
						anotherInputs[k] = v
					}
				}
			}

			// Check for tips
			/*
				if cpn.Instance != nil {
					if paramGetter, ok := cpn.Instance.(interface {
						GetParam(key string) interface{}
						Output(key string) interface{}
					}); ok {
						if enableTips, ok := paramGetter.GetParam("enable_tips").(bool); ok && enableTips {
							if t, ok := paramGetter.Output("tips").(string); ok {
								tips = t
							}
						}
					}
				}*/
		}
	}

	c.path = path

	// Emit user_inputs event
	/*
		out <- WorkflowEvent{
			Event:     "user_inputs",
			MessageID: c.messageID,
			CreatedAt: createdAt,
			TaskID:    c.taskID,
			Data: map[string]interface{}{
				"inputs": anotherInputs,
				"tips":   tips,
			},
		}*/

	return true
}
