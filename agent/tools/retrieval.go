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

package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"ragflow/api/db/services"
	"ragflow/common"
	"ragflow/rag/retriever"
	"regexp"
	"strings"
)

// RetrievalParam defines parameters for the Retrieval tool
type RetrievalParam struct {
	*ToolParamBase
	SimilarityThreshold      float64                `json:"similarity_threshold"`
	KeywordsSimilarityWeight float64                `json:"keywords_similarity_weight"`
	TopN                     int                    `json:"top_n"`
	TopK                     int                    `json:"top_k"`
	KbIDs                    []string               `json:"kb_ids"`
	KbVars                   []string               `json:"kb_vars"`
	RerankID                 string                 `json:"rerank_id"`
	EmptyResponse            string                 `json:"empty_response"`
	UseKG                    bool                   `json:"use_kg"`
	CrossLanguages           []string               `json:"cross_languages"`
	TOCEnhance               bool                   `json:"toc_enhance"`
	MetaDataFilter           map[string]interface{} `json:"meta_data_filter"`
}

// NewRetrievalParam creates a new RetrievalParam
func NewRetrievalParam() *RetrievalParam {
	base := NewToolParamBase()
	base.Meta = ToolMeta{
		Name:        "search_my_dateset",
		Description: "This tool can be utilized for relevant content searching in the datasets.",
		Parameters: map[string]ToolParameter{
			"query": {
				Type:        "string",
				Description: "The keywords to search the dataset. The keywords should be the most important words/terms(includes synonyms) from the original request.",
				Default:     "",
				Required:    true,
			},
		},
	}
	base.FunctionName = "search_my_dateset"
	base.Description = "This tool can be utilized for relevant content searching in the datasets."
	base.InitInputs()

	return &RetrievalParam{
		ToolParamBase:            base,
		SimilarityThreshold:      0.2,
		KeywordsSimilarityWeight: 0.5,
		TopN:                     8,
		TopK:                     1024,
		KbIDs:                    []string{},
		KbVars:                   []string{},
		RerankID:                 "",
		EmptyResponse:            "",
		UseKG:                    false,
		CrossLanguages:           []string{},
		TOCEnhance:               false,
		MetaDataFilter:           map[string]interface{}{},
	}
}

// Check validates the parameters
func (p *RetrievalParam) Check() error {
	if err := p.CheckDecimalFloat(p.SimilarityThreshold, "[Retrieval] Similarity threshold"); err != nil {
		return err
	}
	if err := p.CheckDecimalFloat(p.KeywordsSimilarityWeight, "[Retrieval] Keyword similarity weight"); err != nil {
		return err
	}
	if err := p.CheckPositiveNumber(p.TopN, "[Retrieval] Top N"); err != nil {
		return err
	}
	return nil
}

// GetInputForm returns the input form definition
func (p *RetrievalParam) GetInputForm() map[string]interface{} {
	return map[string]interface{}{
		"query": map[string]interface{}{
			"name": "Query",
			"type": "line",
		},
	}
}

// Update updates parameters from a map
func (p *RetrievalParam) Update(params map[string]interface{}) {
	p.ToolParamBase.Update(params)

	if v, ok := params["similarity_threshold"].(float64); ok {
		p.SimilarityThreshold = v
	}
	if v, ok := params["keywords_similarity_weight"].(float64); ok {
		p.KeywordsSimilarityWeight = v
	}
	if v, ok := params["top_n"].(float64); ok {
		p.TopN = int(v)
	}
	if v, ok := params["top_n"].(int); ok {
		p.TopN = v
	}
	if v, ok := params["top_k"].(float64); ok {
		p.TopK = int(v)
	}
	if v, ok := params["kb_ids"].([]interface{}); ok {
		p.KbIDs = make([]string, len(v))
		for i, id := range v {
			if s, ok := id.(string); ok {
				p.KbIDs[i] = s
			}
		}
	}
	if v, ok := params["kb_ids"].([]string); ok {
		p.KbIDs = v
	}
	if v, ok := params["rerank_id"].(string); ok {
		p.RerankID = v
	}
	if v, ok := params["empty_response"].(string); ok {
		p.EmptyResponse = v
	}
	if v, ok := params["use_kg"].(bool); ok {
		p.UseKG = v
	}
	if v, ok := params["cross_languages"].([]interface{}); ok {
		p.CrossLanguages = make([]string, len(v))
		for i, lang := range v {
			if s, ok := lang.(string); ok {
				p.CrossLanguages[i] = s
			}
		}
	}
	if v, ok := params["toc_enhance"].(bool); ok {
		p.TOCEnhance = v
	}
	if v, ok := params["meta_data_filter"].(map[string]interface{}); ok {
		p.MetaDataFilter = v
	}
}

// Retrieval is the Retrieval tool component
type Retrieval struct {
	*ToolBase
	param *RetrievalParam
}

// NewRetrieval creates a new Retrieval tool
func NewRetrieval(canvas ToolCanvasInterface, id string, param *RetrievalParam) *Retrieval {
	return &Retrieval{
		ToolBase: NewToolBase(canvas, id, param.ToolParamBase),
		param:    param,
	}
}

// Invoke executes the retrieval tool
func (r *Retrieval) Invoke(ctx context.Context, kwargs map[string]interface{}) (map[string]interface{}, error) {
	if r.CheckIfCanceled("Retrieval processing") {
		return r.OutputAll(), nil
	}

	// Get query from kwargs
	query, _ := kwargs["query"].(string)
	if query == "" {
		r.SetOutput("formalized_content", r.param.EmptyResponse)
		return r.OutputAll(), nil
	}

	// Resolve knowledge base IDs
	kbIDs, err := r.resolveKbIDs()
	if err != nil {
		r.SetOutput("_ERROR", err.Error())
		return r.OutputAll(), err
	}

	if len(kbIDs) == 0 {
		return r.OutputAll(), fmt.Errorf("no dataset is selected")
	}

	// Get knowledge bases
	kbs := services.GetKnowledgebasesByIDs(kbIDs)
	if len(kbs) == 0 {
		return r.OutputAll(), fmt.Errorf("no dataset is selected")
	}

	// Verify all KBs use the same embedding model
	embdIDs := make(map[string]bool)
	for _, kb := range kbs {
		embdIDs[kb.EmbdID] = true
	}
	if len(embdIDs) > 1 {
		return r.OutputAll(), fmt.Errorf("knowledge bases use different embedding models")
	}

	// Create embedding model
	var embdModel *services.LLMBundle
	for _, kb := range kbs {
		if kb.EmbdID != "" {
			embdModel = services.NewLLMBundle(r.Canvas.GetTenantID(), services.LLMTypeEmbedding, kb.EmbdID)
			break
		}
	}

	// Create rerank model if specified
	var rerankModel *services.LLMBundle
	if r.param.RerankID != "" {
		rerankModel = services.NewLLMBundle(kbs[0].TenantID, services.LLMTypeRerank, r.param.RerankID)
	}

	// Process query variables
	vars := GetInputElementsFromText(query)
	varMap := make(map[string]string)
	for k := range vars {
		if val := r.Canvas.GetVariableValue(k); val != nil {
			varMap[k] = fmt.Sprintf("%v", val)
		}
	}
	query = r.StringFormat(query, varMap)

	// Handle metadata filtering
	docIDs := r.handleMetaDataFilter(ctx, kbIDs, query)

	// Clean query
	query = regexp.MustCompile(`(?i)^user[:：\s]*`).ReplaceAllString(query, "")

	// Get tenant IDs
	tenantIDs := make([]string, len(kbs))
	for i, kb := range kbs {
		tenantIDs[i] = kb.TenantID
	}

	// Perform retrieval
	kbInfos, err := retriever.GlobalRetriever.Retrieval(
		ctx,
		query,
		embdModel,
		tenantIDs,
		kbIDs,
		1,
		r.param.TopN,
		r.param.SimilarityThreshold,
		1-r.param.KeywordsSimilarityWeight,
		retriever.RetrievalOptions{
			DocIDs:      docIDs,
			Aggs:        false,
			RerankModel: rerankModel,
		},
	)

	if r.CheckIfCanceled("Retrieval processing") {
		return r.OutputAll(), nil
	}

	if err != nil {
		common.Errorf("Retrieval error: %v", err)
		r.SetOutput("formalized_content", r.param.EmptyResponse)
		return r.OutputAll(), nil
	}

	// TOC enhancement
	if r.param.TOCEnhance && len(kbInfos.Chunks) > 0 {
		chatModel := services.NewLLMBundle(r.Canvas.GetTenantID(), services.LLMTypeChat, "")
		enhancedChunks, err := retriever.GlobalRetriever.RetrievalByTOC(ctx, query, kbInfos.Chunks, tenantIDs, chatModel, r.param.TopN)
		if err == nil && len(enhancedChunks) > 0 {
			kbInfos.Chunks = enhancedChunks
		}
	}

	// Expand by children
	kbInfos.Chunks = retriever.GlobalRetriever.RetrievalByChildren(ctx, kbInfos.Chunks, tenantIDs)

	// Knowledge graph retrieval
	if r.param.UseKG && len(kbs) > 0 {
		chatModel := services.NewLLMBundle(r.Canvas.GetTenantID(), services.LLMTypeChat, "")
		kgResult, err := retriever.GlobalKGRetriever.Retrieval(ctx, query, tenantIDs, kbIDs, embdModel, chatModel)
		if err == nil {
			if content, ok := kgResult["content_with_weight"].(string); ok && content != "" {
				kgChunk := map[string]interface{}{
					"content":             content,
					"content_with_weight": content,
				}
				kbInfos.Chunks = append([]map[string]interface{}{kgChunk}, kbInfos.Chunks...)
			}
		}
	}

	// Clean up chunks
	for _, chunk := range kbInfos.Chunks {
		delete(chunk, "vector")
		delete(chunk, "content_ltks")
	}

	// Check if we have results
	if len(kbInfos.Chunks) == 0 {
		r.SetOutput("formalized_content", r.param.EmptyResponse)
		return r.OutputAll(), nil
	}

	// Add reference to canvas
	chunkInterfaces := make([]interface{}, len(kbInfos.Chunks))
	for i, c := range kbInfos.Chunks {
		chunkInterfaces[i] = c
	}
	docAggInterfaces := make([]interface{}, len(kbInfos.DocAggs))
	for i, d := range kbInfos.DocAggs {
		docAggInterfaces[i] = d
	}
	r.Canvas.AddReference(chunkInterfaces, docAggInterfaces)

	// Format content
	formContent := FormatKBPrompt(map[string]interface{}{
		"chunks":   chunkInterfaces,
		"doc_aggs": docAggInterfaces,
	}, 200000, true)

	r.SetOutput("formalized_content", formContent)
	r.SetOutput("json", kbInfos.Chunks)

	return r.OutputAll(), nil
}

// resolveKbIDs resolves knowledge base IDs including variable references
func (r *Retrieval) resolveKbIDs() ([]string, error) {
	kbIDs := []string{}

	for _, id := range r.param.KbIDs {
		if !strings.Contains(id, "@") {
			kbIDs = append(kbIDs, id)
			continue
		}

		// Variable reference
		kbVal := r.Canvas.GetVariableValue(id)
		if kbVal == nil {
			continue
		}

		// Handle list or single value
		var kbNames []string
		switch v := kbVal.(type) {
		case []interface{}:
			for _, item := range v {
				if s, ok := item.(string); ok {
					kbNames = append(kbNames, s)
				}
			}
		case []string:
			kbNames = v
		case string:
			kbNames = []string{v}
		}

		for _, nameOrID := range kbNames {
			found, kb := services.GetKnowledgebaseByName(nameOrID, r.Canvas.GetTenantID())
			if !found {
				found, kb = services.GetKnowledgebaseByID(nameOrID)
				if !found {
					return nil, fmt.Errorf("dataset(%s) does not exist", nameOrID)
				}
			}
			kbIDs = append(kbIDs, kb.ID)
		}
	}

	// Remove duplicates
	seen := make(map[string]bool)
	result := []string{}
	for _, id := range kbIDs {
		if id != "" && !seen[id] {
			seen[id] = true
			result = append(result, id)
		}
	}

	return result, nil
}

// handleMetaDataFilter handles metadata filtering
func (r *Retrieval) handleMetaDataFilter(ctx context.Context, kbIDs []string, query string) []string {
	if len(r.param.MetaDataFilter) == 0 {
		return nil
	}

	metas := services.GetDocumentMetaByKbs(kbIDs)
	if metas == nil {
		return nil
	}

	method, _ := r.param.MetaDataFilter["method"].(string)

	switch method {
	case "auto":
		// TODO: Auto meta filtering with LLM - requires gen_meta_filter implementation
		// chatModel := services.NewLLMBundle(r.Canvas.GetTenantID(), services.LLMTypeChat, "")
		// filters := genMetaFilter(chatModel, metas, query)
		common.Debugf("auto meta filter not yet implemented")
		return nil

	case "semi_auto":
		// TODO: Semi-auto meta filtering - requires gen_meta_filter implementation
		common.Debugf("semi_auto meta filter not yet implemented")
		return nil

	case "manual":
		filters, ok := r.param.MetaDataFilter["manual"].([]interface{})
		if !ok {
			return nil
		}

		// Process variable references in filter values
		for _, f := range filters {
			if filter, ok := f.(map[string]interface{}); ok {
				if val, ok := filter["value"].(string); ok {
					// Replace variable references
					processed := VariableRefPattern.ReplaceAllStringFunc(val, func(match string) string {
						key := strings.Trim(match, "{}")
						v := r.Canvas.GetVariableValue(key)
						if v == nil {
							return ""
						}
						if s, ok := v.(string); ok {
							return s
						}
						// JSON encode for non-string values
						jsonBytes, err := json.Marshal(v)
						if err != nil {
							return fmt.Sprintf("%v", v)
						}
						return string(jsonBytes)
					})
					filter["value"] = processed
				}
			}
		}

		logic, _ := r.param.MetaDataFilter["logic"].(string)
		if logic == "" {
			logic = "and"
		}

		// Convert filters to the expected format
		filterMaps := make([]map[string]interface{}, 0)
		for _, f := range filters {
			if fm, ok := f.(map[string]interface{}); ok {
				filterMaps = append(filterMaps, fm)
			}
		}

		docIDs := services.MetaFilter(metas, filterMaps, logic)
		if len(filters) > 0 && len(docIDs) == 0 {
			return []string{"-999"}
		}
		return docIDs
	}

	return nil
}

// Thoughts returns the current thinking status
func (r *Retrieval) Thoughts() string {
	query := ""
	if r.Param.Inputs != nil {
		if q, ok := r.Param.Inputs["query"].(string); ok {
			query = q
		}
	}
	return fmt.Sprintf("Keywords: %s\nLooking for the most relevant articles.", query)
}

// GetComponentName returns the component name
func (r *Retrieval) GetComponentName() string {
	return "Retrieval"
}
