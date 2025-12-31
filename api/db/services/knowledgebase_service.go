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

// Knowledgebase represents a knowledge base entity
type Knowledgebase struct {
	ID       string `json:"id"`
	TenantID string `json:"tenant_id"`
	Name     string `json:"name"`
	EmbdID   string `json:"embd_id"`
	ParserID string `json:"parser_id"`
	Status   string `json:"status"`
}

// KnowledgebaseService provides methods for working with knowledge bases
type KnowledgebaseService struct{}

// NewKnowledgebaseService creates a new KnowledgebaseService
func NewKnowledgebaseService() *KnowledgebaseService {
	return &KnowledgebaseService{}
}

// GetByName retrieves a knowledge base by name and tenant ID
func (s *KnowledgebaseService) GetByName(name, tenantID string) (bool, *Knowledgebase) {
	var kb db.Knowledgebase
	result := db.GetDB().DB().Where("name = ? AND tenant_id = ?", name, tenantID).First(&kb)
	if result.Error != nil {
		return false, nil
	}
	return true, &Knowledgebase{
		ID:       kb.ID,
		TenantID: kb.TenantID,
		Name:     kb.Name,
		EmbdID:   kb.EmbdID,
		ParserID: kb.ParserID,
		Status:   kb.Status,
	}
}

// GetByID retrieves a knowledge base by ID
func (s *KnowledgebaseService) GetByID(id string) (bool, *Knowledgebase) {
	var kb db.Knowledgebase
	result := db.GetDB().DB().Where("id = ?", id).First(&kb)
	if result.Error != nil {
		return false, nil
	}
	return true, &Knowledgebase{
		ID:       kb.ID,
		TenantID: kb.TenantID,
		Name:     kb.Name,
		EmbdID:   kb.EmbdID,
		ParserID: kb.ParserID,
		Status:   kb.Status,
	}
}

// GetByIDs retrieves multiple knowledge bases by IDs
func (s *KnowledgebaseService) GetByIDs(ids []string) []*Knowledgebase {
	if len(ids) == 0 {
		return nil
	}

	var kbs []db.Knowledgebase
	result := db.GetDB().DB().Where("id IN ?", ids).Find(&kbs)
	if result.Error != nil {
		log.Printf("Error getting knowledge bases: %v", result.Error)
		return nil
	}

	results := make([]*Knowledgebase, len(kbs))
	for i, kb := range kbs {
		results[i] = &Knowledgebase{
			ID:       kb.ID,
			TenantID: kb.TenantID,
			Name:     kb.Name,
			EmbdID:   kb.EmbdID,
			ParserID: kb.ParserID,
			Status:   kb.Status,
		}
	}
	return results
}

// DefaultKnowledgebaseService is the global instance
var DefaultKnowledgebaseService = NewKnowledgebaseService()

// GetByName is a convenience function
func GetKnowledgebaseByName(name, tenantID string) (bool, *Knowledgebase) {
	return DefaultKnowledgebaseService.GetByName(name, tenantID)
}

// GetByID is a convenience function
func GetKnowledgebaseByID(id string) (bool, *Knowledgebase) {
	return DefaultKnowledgebaseService.GetByID(id)
}

// GetByIDs is a convenience function
func GetKnowledgebasesByIDs(ids []string) []*Knowledgebase {
	return DefaultKnowledgebaseService.GetByIDs(ids)
}
