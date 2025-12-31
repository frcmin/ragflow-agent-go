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

package services

import (
	"log"
	"ragflow/api/db"
)

// DocumentService provides methods for working with documents
type DocumentService struct{}

// NewDocumentService creates a new DocumentService
func NewDocumentService() *DocumentService {
	return &DocumentService{}
}

// GetMetaByKbs retrieves document metadata for given knowledge base IDs
func (s *DocumentService) GetMetaByKbs(kbIDs []string) map[string]map[string]interface{} {
	if len(kbIDs) == 0 {
		return nil
	}

	var docs []db.Document
	result := db.GetDB().DB().Where("kb_id IN ?", kbIDs).Select("id", "name", "meta_fields", "type").Find(&docs)
	if result.Error != nil {
		log.Printf("Error getting documents: %v", result.Error)
		return nil
	}

	// Aggregate metadata by key
	metaAgg := make(map[string]map[string]interface{})
	for _, doc := range docs {
		if doc.MetaFields != nil {
			for k, v := range doc.MetaFields {
				if _, exists := metaAgg[k]; !exists {
					metaAgg[k] = make(map[string]interface{})
				}
				// Track unique values for each meta key
				if values, ok := metaAgg[k]["values"].([]interface{}); ok {
					// Check if value already exists
					found := false
					for _, existing := range values {
						if existing == v {
							found = true
							break
						}
					}
					if !found {
						metaAgg[k]["values"] = append(values, v)
					}
				} else {
					metaAgg[k]["values"] = []interface{}{v}
				}
			}
		}
	}

	return metaAgg
}

// GetByID retrieves a document by ID
func (s *DocumentService) GetByID(id string) (*db.Document, error) {
	var doc db.Document
	result := db.GetDB().DB().Where("id = ?", id).First(&doc)
	if result.Error != nil {
		return nil, result.Error
	}
	return &doc, nil
}

// GetByKbID retrieves documents by knowledge base ID
func (s *DocumentService) GetByKbID(kbID string) ([]db.Document, error) {
	var docs []db.Document
	result := db.GetDB().DB().Where("kb_id = ?", kbID).Find(&docs)
	if result.Error != nil {
		return nil, result.Error
	}
	return docs, nil
}

// DefaultDocumentService is the global instance
var DefaultDocumentService = NewDocumentService()

// GetDocumentMetaByKbs is a convenience function
func GetDocumentMetaByKbs(kbIDs []string) map[string]map[string]interface{} {
	return DefaultDocumentService.GetMetaByKbs(kbIDs)
}

// MetaFilter filters documents based on metadata conditions
func MetaFilter(metas map[string]map[string]interface{}, conditions []map[string]interface{}, logic string) []string {
	// TODO: Implement actual meta filtering logic
	// For now, return empty list
	return []string{}
}
