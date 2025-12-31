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

package utils

// Constants for search
const (
	DefaultMatchVectorTopN = 10
	DefaultMatchSparseTopN = 10
)

// SparseVector represents a sparse vector
type SparseVector struct {
	Indices []int     `json:"indices"`
	Values  []float64 `json:"values,omitempty"`
}

// ToDict converts SparseVector to a map
func (sv *SparseVector) ToDict() map[string]float64 {
	if sv.Values == nil {
		return nil
	}
	result := make(map[string]float64)
	for i, idx := range sv.Indices {
		result[string(rune(idx))] = sv.Values[i]
	}
	return result
}

// FromDict creates a SparseVector from a map
func SparseVectorFromDict(d map[string]interface{}) *SparseVector {
	indices, ok := d["indices"].([]int)
	if !ok {
		return nil
	}
	sv := &SparseVector{Indices: indices}
	if values, ok := d["values"].([]float64); ok {
		sv.Values = values
	}
	return sv
}

// MatchTextExpr represents a text matching expression
type MatchTextExpr struct {
	Fields       []string               `json:"fields"`
	MatchingText string                 `json:"matching_text"`
	TopN         int                    `json:"topn"`
	ExtraOptions map[string]interface{} `json:"extra_options,omitempty"`
}

// MatchDenseExpr represents a dense vector matching expression
type MatchDenseExpr struct {
	VectorColumnName  string                 `json:"vector_column_name"`
	EmbeddingData     []float64              `json:"embedding_data"`
	EmbeddingDataType string                 `json:"embedding_data_type"`
	DistanceType      string                 `json:"distance_type"`
	TopN              int                    `json:"topn"`
	ExtraOptions      map[string]interface{} `json:"extra_options,omitempty"`
}

// MatchSparseExpr represents a sparse vector matching expression
type MatchSparseExpr struct {
	VectorColumnName string                 `json:"vector_column_name"`
	SparseData       *SparseVector          `json:"sparse_data"`
	DistanceType     string                 `json:"distance_type"`
	TopN             int                    `json:"topn"`
	OptParams        map[string]interface{} `json:"opt_params,omitempty"`
}

// MatchTensorExpr represents a tensor matching expression
type MatchTensorExpr struct {
	ColumnName    string                 `json:"column_name"`
	QueryData     []float64              `json:"query_data"`
	QueryDataType string                 `json:"query_data_type"`
	TopN          int                    `json:"topn"`
	ExtraOption   map[string]interface{} `json:"extra_option,omitempty"`
}

// FusionExpr represents a fusion expression
type FusionExpr struct {
	Method       string                 `json:"method"`
	TopN         int                    `json:"topn"`
	FusionParams map[string]interface{} `json:"fusion_params,omitempty"`
}

// MatchExpr is a union type for all match expressions
type MatchExpr interface {
	isMatchExpr()
}

func (MatchTextExpr) isMatchExpr()   {}
func (MatchDenseExpr) isMatchExpr()  {}
func (MatchSparseExpr) isMatchExpr() {}
func (MatchTensorExpr) isMatchExpr() {}
func (FusionExpr) isMatchExpr()      {}

// OrderByExpr represents an order by expression
type OrderByExpr struct {
	OrderFields []OrderField `json:"fields"`
}

// OrderField represents a single order field
type OrderField struct {
	Field     string `json:"field"`
	Ascending bool   `json:"ascending"`
}

// NewOrderByExpr creates a new OrderByExpr
func NewOrderByExpr() *OrderByExpr {
	return &OrderByExpr{OrderFields: make([]OrderField, 0)}
}

// Asc adds an ascending order field
func (o *OrderByExpr) Asc(field string) *OrderByExpr {
	o.OrderFields = append(o.OrderFields, OrderField{Field: field, Ascending: true})
	return o
}

// Desc adds a descending order field
func (o *OrderByExpr) Desc(field string) *OrderByExpr {
	o.OrderFields = append(o.OrderFields, OrderField{Field: field, Ascending: false})
	return o
}

// DocStoreConnection defines the interface for document store connections
type DocStoreConnection interface {
	// Database operations
	DBType() string
	Health() (map[string]interface{}, error)

	// Index operations
	CreateIdx(indexName, knowledgebaseID string, vectorSize int) error
	DeleteIdx(indexName, knowledgebaseID string) error
	IndexExist(indexName, knowledgebaseID string) (bool, error)

	// CRUD operations
	Search(
		selectFields []string,
		highlightFields []string,
		condition map[string]interface{},
		matchExprs []MatchExpr,
		orderBy *OrderByExpr,
		offset int,
		limit int,
		indexNames []string,
		knowledgebaseIDs []string,
		aggFields []string,
		rankFeature map[string]interface{},
	) (interface{}, error)

	Get(chunkID, indexName string, knowledgebaseIDs []string) (map[string]interface{}, error)
	Insert(rows []map[string]interface{}, indexName, knowledgebaseID string) ([]string, error)
	Update(condition, newValue map[string]interface{}, indexName, knowledgebaseID string) (bool, error)
	Delete(condition map[string]interface{}, indexName, knowledgebaseID string) (int, error)

	// Search result helpers
	GetTotal(res interface{}) int
	GetChunkIDs(res interface{}) []string
	GetFields(res interface{}, fields []string) map[string]map[string]interface{}
	GetHighlight(res interface{}, keywords []string, fieldnm string) map[string][]string
	GetAggregation(res interface{}, fieldnm string) map[string]int64

	// SQL
	SQL(sql string, fetchSize int, format string) (interface{}, error)
}

// SearchResult represents a search result
type SearchResult struct {
	Total        int                      `json:"total"`
	Chunks       []map[string]interface{} `json:"chunks"`
	Aggregations map[string]interface{}   `json:"aggregations,omitempty"`
}
