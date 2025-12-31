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

package retriever

import (
	"context"
	"encoding/json"
	"fmt"
	"ragflow/api/db/services"
	"ragflow/common"
	"ragflow/rag/utils"

	"github.com/olivere/elastic/v7"
)

// DocStoreType defines the document store type
type DocStoreType string

const (
	DocStoreES      DocStoreType = "elasticsearch"
	DocStoreOS      DocStoreType = "opensearch"
	DefaultDocStore DocStoreType = DocStoreOS
)

// RetrievalResult contains the results of a retrieval operation
type RetrievalResult struct {
	Chunks  []map[string]interface{} `json:"chunks"`
	DocAggs []map[string]interface{} `json:"doc_aggs"`
}

// Retriever defines the interface for retrieval operations
type Retriever interface {
	Retrieval(
		ctx context.Context,
		query string,
		embdModel *services.LLMBundle,
		tenantIDs []string,
		kbIDs []string,
		page int,
		topN int,
		similarityThreshold float64,
		vectorWeight float64,
		options RetrievalOptions,
	) (*RetrievalResult, error)

	RetrievalByTOC(
		ctx context.Context,
		query string,
		chunks []map[string]interface{},
		tenantIDs []string,
		chatModel *services.LLMBundle,
		topN int,
	) ([]map[string]interface{}, error)

	RetrievalByChildren(
		ctx context.Context,
		chunks []map[string]interface{},
		tenantIDs []string,
	) []map[string]interface{}
}

// RetrievalOptions contains optional parameters for retrieval
type RetrievalOptions struct {
	DocIDs      []string
	Aggs        bool
	RerankModel *services.LLMBundle
	RankFeature map[string]interface{}
}

// KGRetriever defines the interface for knowledge graph retrieval
type KGRetriever interface {
	Retrieval(
		ctx context.Context,
		query string,
		tenantIDs []string,
		kbIDs []string,
		embdModel *services.LLMBundle,
		chatModel *services.LLMBundle,
	) (map[string]interface{}, error)
}

// DefaultRetriever is a basic implementation of Retriever
type DefaultRetriever struct {
	DocStoreType DocStoreType
}

// NewDefaultRetriever creates a new DefaultRetriever based on DOC_ENGINE config
func NewDefaultRetriever() *DefaultRetriever {
	// Use DOC_ENGINE from common settings
	docStoreType := DefaultDocStore
	if common.DocEngine == "opensearch" {
		docStoreType = DocStoreOS
	} else if common.DocEngine == "elasticsearch" {
		docStoreType = DocStoreES
	}
	return &DefaultRetriever{
		DocStoreType: docStoreType,
	}
}

// NewRetrieverWithDocStore creates a retriever with specific doc store type
func NewRetrieverWithDocStore(docStoreType DocStoreType) *DefaultRetriever {
	return &DefaultRetriever{
		DocStoreType: docStoreType,
	}
}

// Retrieval performs a retrieval operation
// Python: es_conn.py search() with knn and query_string
func (r *DefaultRetriever) Retrieval(
	ctx context.Context,
	query string,
	embdModel *services.LLMBundle,
	tenantIDs []string,
	kbIDs []string,
	page int,
	topN int,
	similarityThreshold float64,
	vectorWeight float64,
	options RetrievalOptions,
) (*RetrievalResult, error) {
	common.Debugf("Retrieval called: query=%s, kbIDs=%v, topN=%d, vectorWeight=%f", query, kbIDs, topN, vectorWeight)

	if len(kbIDs) == 0 {
		return &RetrievalResult{
			Chunks:  []map[string]interface{}{},
			DocAggs: []map[string]interface{}{},
		}, nil
	}

	// Get embedding for the query using Embed method
	var queryVector []float64
	if embdModel != nil && query != "" {
		vecs, err := embdModel.Embed(ctx, []string{query})
		if err != nil {
			common.Errorf("Failed to encode query: %v", err)
		} else if len(vecs) > 0 {
			queryVector = vecs[0]
		}
	}

	// Build index names from tenant IDs
	indexNames := make([]string, len(tenantIDs))
	for i, tid := range tenantIDs {
		indexNames[i] = "ragflow_" + tid
	}

	// Perform search based on doc store type
	var chunks []map[string]interface{}
	var docAggs []map[string]interface{}
	var err error

	if r.DocStoreType == DocStoreOS {
		// Use OpenSearch
		osConn := utils.GetOSConnection()
		if osConn == nil || osConn.GetClient() == nil {
			common.Warnf("OpenSearch connection not available")
			return &RetrievalResult{
				Chunks:  []map[string]interface{}{},
				DocAggs: []map[string]interface{}{},
			}, nil
		}
		chunks, docAggs, err = r.hybridSearchOS(
			ctx,
			osConn,
			indexNames,
			kbIDs,
			query,
			queryVector,
			topN,
			similarityThreshold,
			vectorWeight,
			options,
		)
	} else {
		// Use Elasticsearch (default)
		esConn := utils.GetESConnection()
		if esConn == nil || esConn.GetClient() == nil {
			common.Warnf("Elasticsearch connection not available")
			return &RetrievalResult{
				Chunks:  []map[string]interface{}{},
				DocAggs: []map[string]interface{}{},
			}, nil
		}
		chunks, docAggs, err = r.hybridSearchES(
			ctx,
			esConn,
			indexNames,
			kbIDs,
			query,
			queryVector,
			topN,
			similarityThreshold,
			vectorWeight,
			options,
		)
	}
	if err != nil {
		common.Errorf("Hybrid search error: %v", err)
		return &RetrievalResult{
			Chunks:  []map[string]interface{}{},
			DocAggs: []map[string]interface{}{},
		}, nil
	}

	// Rerank if rerank model is provided
	if options.RerankModel != nil && len(chunks) > 0 {
		chunks = r.rerank(query, chunks, options.RerankModel, topN)
	}

	return &RetrievalResult{
		Chunks:  chunks,
		DocAggs: docAggs,
	}, nil
}

// hybridSearchES performs hybrid search with Elasticsearch
// Python: es_conn.py search() with MatchTextExpr and MatchDenseExpr
func (r *DefaultRetriever) hybridSearchES(
	ctx context.Context,
	esConn *utils.ESConnection,
	indexNames []string,
	kbIDs []string,
	query string,
	queryVector []float64,
	topN int,
	similarityThreshold float64,
	vectorWeight float64,
	options RetrievalOptions,
) ([]map[string]interface{}, []map[string]interface{}, error) {
	// Build filter query for kb_ids
	boolQuery := elastic.NewBoolQuery()
	boolQuery.Filter(elastic.NewTermsQuery("kb_id", stringsToInterfaces(kbIDs)...))

	// Add doc_id filter if provided
	if len(options.DocIDs) > 0 {
		boolQuery.Filter(elastic.NewTermsQuery("doc_id", stringsToInterfaces(options.DocIDs)...))
	}

	// Available filter
	boolQuery.Filter(elastic.NewBoolQuery().MustNot(elastic.NewRangeQuery("available_int").Lt(1)))

	// Text matching
	if query != "" {
		textBoost := 1.0 - vectorWeight
		textQuery := elastic.NewQueryStringQuery(query).
			Field("content_ltks").
			Field("title_tks").
			DefaultOperator("OR").
			Boost(textBoost)
		boolQuery.Must(textQuery)
	}

	// Build the search
	searchService := esConn.GetClient().Search().
		Index(indexNames...).
		Query(boolQuery).
		Size(topN * 2). // Get more for filtering
		TrackTotalHits(true)

	// Add KNN (vector search) if vector is available
	if len(queryVector) > 0 {
		// Python: vector_column_name = f"q_{len(embedding_data)}_vec"
		vectorColumnName := fmt.Sprintf("q_%d_vec", len(queryVector))
		// For ES 8.x, use knn search
		// Note: This is a simplified version; actual implementation may vary based on ES version
		knnQuery := map[string]interface{}{
			"field":          vectorColumnName,
			"query_vector":   queryVector,
			"k":              topN,
			"num_candidates": topN * 2,
		}
		if similarityThreshold > 0 {
			knnQuery["similarity"] = similarityThreshold
		}
		_ = knnQuery // TODO: Add KNN to search when elastic library supports it fully
	}

	// Aggregation for doc_aggs
	if options.Aggs {
		searchService.Aggregation("aggs_doc_id", elastic.NewTermsAggregation().Field("doc_id").Size(1000))
	}

	// Execute search
	result, err := searchService.Do(ctx)
	if err != nil {
		return nil, nil, err
	}

	// Parse results
	chunks := make([]map[string]interface{}, 0)
	for _, hit := range result.Hits.Hits {
		var chunk map[string]interface{}
		if err := json.Unmarshal(hit.Source, &chunk); err != nil {
			common.Errorf("Failed to unmarshal hit: %v", err)
			continue
		}
		chunk["id"] = hit.Id
		if hit.Score != nil {
			chunk["score"] = *hit.Score
		}
		// Check similarity threshold
		if hit.Score != nil && similarityThreshold > 0 && *hit.Score < similarityThreshold {
			continue
		}
		chunks = append(chunks, chunk)
		if len(chunks) >= topN {
			break
		}
	}

	// Parse aggregations
	docAggs := make([]map[string]interface{}, 0)
	if options.Aggs && result.Aggregations != nil {
		if agg, found := result.Aggregations.Terms("aggs_doc_id"); found {
			for _, bucket := range agg.Buckets {
				docAggs = append(docAggs, map[string]interface{}{
					"doc_id": bucket.Key,
					"count":  bucket.DocCount,
				})
			}
		}
	}

	return chunks, docAggs, nil
}

// rerank uses a rerank model to reorder chunks
func (r *DefaultRetriever) rerank(
	query string,
	chunks []map[string]interface{},
	rerankModel *services.LLMBundle,
	topN int,
) []map[string]interface{} {
	if rerankModel == nil || len(chunks) == 0 {
		return chunks
	}

	// Extract content from chunks
	texts := make([]string, len(chunks))
	for i, chunk := range chunks {
		if content, ok := chunk["content_with_weight"].(string); ok {
			texts[i] = content
		} else if content, ok := chunk["content_ltks"].(string); ok {
			texts[i] = content
		} else {
			texts[i] = ""
		}
	}

	// Call rerank model
	scores, err := rerankModel.Rerank(context.Background(), query, texts)
	if err != nil {
		common.Errorf("Rerank error: %v", err)
		return chunks
	}

	// Sort by rerank scores
	if len(scores) != len(chunks) {
		return chunks
	}

	// Create scored chunks and sort
	type scoredChunk struct {
		chunk map[string]interface{}
		score float64
	}
	scoredChunks := make([]scoredChunk, len(chunks))
	for i, chunk := range chunks {
		scoredChunks[i] = scoredChunk{chunk: chunk, score: scores[i]}
	}

	// Sort by score descending (simple bubble sort for small arrays)
	for i := 0; i < len(scoredChunks)-1; i++ {
		for j := 0; j < len(scoredChunks)-1-i; j++ {
			if scoredChunks[j].score < scoredChunks[j+1].score {
				scoredChunks[j], scoredChunks[j+1] = scoredChunks[j+1], scoredChunks[j]
			}
		}
	}

	// Extract reranked chunks
	reranked := make([]map[string]interface{}, 0, topN)
	for i := 0; i < len(scoredChunks) && i < topN; i++ {
		scoredChunks[i].chunk["rerank_score"] = scoredChunks[i].score
		reranked = append(reranked, scoredChunks[i].chunk)
	}

	return reranked
}

// stringsToInterfaces converts string slice to interface slice for ES terms query
func stringsToInterfaces(strs []string) []interface{} {
	result := make([]interface{}, len(strs))
	for i, s := range strs {
		result[i] = s
	}
	return result
}

// hybridSearchOS performs hybrid search with OpenSearch
// Python: opensearch_conn.py search() with MatchTextExpr and MatchDenseExpr
func (r *DefaultRetriever) hybridSearchOS(
	ctx context.Context,
	osConn *utils.OSConnection,
	indexNames []string,
	kbIDs []string,
	query string,
	queryVector []float64,
	topN int,
	similarityThreshold float64,
	vectorWeight float64,
	options RetrievalOptions,
) ([]map[string]interface{}, []map[string]interface{}, error) {
	// Build match expressions for OpenSearch
	matchExprs := make([]utils.MatchExpr, 0)

	// TODO: Implement proper query tokenization like Python's FulltextQueryer
	// For now, skip text query and rely on pure KNN vector search
	// This will be fixed when we implement rag_tokenizer in Go
	_ = query // Suppress unused warning

	// Add vector match expression if vector is available
	if len(queryVector) > 0 {
		// Python: vector_column_name = f"q_{len(embedding_data)}_vec"
		vectorColumnName := fmt.Sprintf("q_%d_vec", len(queryVector))
		denseExpr := utils.MatchDenseExpr{
			VectorColumnName: vectorColumnName,
			EmbeddingData:    queryVector,
			TopN:             topN,
			ExtraOptions: map[string]interface{}{
				"similarity": similarityThreshold,
			},
		}
		matchExprs = append(matchExprs, denseExpr)

		// Add fusion expression for weighted sum
		fusionExpr := utils.FusionExpr{
			Method: "weighted_sum",
			FusionParams: map[string]interface{}{
				"weights": "" + floatToStr(1.0-vectorWeight) + "," + floatToStr(vectorWeight),
			},
		}
		matchExprs = append(matchExprs, fusionExpr)
	}

	// Build condition
	condition := make(map[string]interface{})
	if len(options.DocIDs) > 0 {
		condition["doc_id"] = options.DocIDs
	}
	condition["available_int"] = 1

	// Build aggregation fields
	aggFields := []string{}
	if options.Aggs {
		aggFields = append(aggFields, "doc_id")
	}

	// Execute search
	result, err := osConn.Search(
		[]string{},          // selectFields
		[]string{},          // highlightFields
		condition,           // condition
		matchExprs,          // matchExprs
		nil,                 // orderBy
		0,                   // offset
		topN*2,              // limit
		indexNames,          // indexNames
		kbIDs,               // knowledgebaseIds
		aggFields,           // aggFields
		options.RankFeature, // rankFeature
	)
	if err != nil {
		return nil, nil, err
	}

	// Parse results from OpenSearch response
	// Note: similarity_threshold is used as KNN boost in OpenSearch, NOT as post-filter
	// Actual threshold filtering happens after reranking in Python
	chunks := make([]map[string]interface{}, 0)
	common.Debugf("[hybridSearchOS] Parsing results, topN=%d", topN)
	if resultMap, ok := result.(map[string]interface{}); ok {
		if hits, ok := resultMap["hits"].(map[string]interface{}); ok {
			if hitsArray, ok := hits["hits"].([]interface{}); ok {
				common.Debugf("[hybridSearchOS] Processing %d hits", len(hitsArray))
				for i, hit := range hitsArray {
					_ = i
					if hitMap, ok := hit.(map[string]interface{}); ok {
						if source, ok := hitMap["_source"].(map[string]interface{}); ok {
							source["id"] = hitMap["_id"]
							if score, ok := hitMap["_score"].(float64); ok {
								source["score"] = score
								//	common.Debugf("[hybridSearchOS] hit[%d] score=%v", i, score)
							}
							chunks = append(chunks, source)
							if len(chunks) >= topN {
								break
							}
						}
					}
				}
			}
		}
	}
	common.Debugf("[hybridSearchOS] Final chunks count: %d", len(chunks))

	// Parse aggregations
	docAggs := make([]map[string]interface{}, 0)
	if options.Aggs {
		aggResult := osConn.GetAggregation(result, "doc_id")
		for docID, count := range aggResult {
			docAggs = append(docAggs, map[string]interface{}{
				"doc_id": docID,
				"count":  count,
			})
		}
	}

	return chunks, docAggs, nil
}

// floatToStr converts float64 to string
func floatToStr(f float64) string {
	return fmt.Sprintf("%.2f", f)
}

// RetrievalByTOC performs TOC-based retrieval
func (r *DefaultRetriever) RetrievalByTOC(
	ctx context.Context,
	query string,
	chunks []map[string]interface{},
	tenantIDs []string,
	chatModel *services.LLMBundle,
	topN int,
) ([]map[string]interface{}, error) {
	common.Debugf("RetrievalByTOC called: query=%s, chunks=%d", query, len(chunks))
	return chunks, nil
}

// RetrievalByChildren expands chunks by their children
func (r *DefaultRetriever) RetrievalByChildren(
	ctx context.Context,
	chunks []map[string]interface{},
	tenantIDs []string,
) []map[string]interface{} {
	common.Debugf("RetrievalByChildren called: chunks=%d", len(chunks))
	return chunks
}

// DefaultKGRetriever is a basic implementation of KGRetriever
type DefaultKGRetriever struct{}

// NewDefaultKGRetriever creates a new DefaultKGRetriever
func NewDefaultKGRetriever() *DefaultKGRetriever {
	return &DefaultKGRetriever{}
}

// Retrieval performs knowledge graph retrieval
func (r *DefaultKGRetriever) Retrieval(
	ctx context.Context,
	query string,
	tenantIDs []string,
	kbIDs []string,
	embdModel *services.LLMBundle,
	chatModel *services.LLMBundle,
) (map[string]interface{}, error) {
	common.Debugf("KG Retrieval called: query=%s, kbIDs=%v", query, kbIDs)
	return map[string]interface{}{
		"content_with_weight": "",
	}, nil
}

// Global instances
var (
	GlobalRetriever   Retriever   = NewDefaultRetriever()
	GlobalKGRetriever KGRetriever = NewDefaultKGRetriever()
)
