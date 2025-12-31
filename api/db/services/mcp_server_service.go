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
	"encoding/json"
	"fmt"

	"ragflow/api/db"
	"ragflow/common"
)

// MCPServerService provides database operations for MCP servers
type MCPServerService struct{}

// NewMCPServerService creates a new MCPServerService
func NewMCPServerService() *MCPServerService {
	return &MCPServerService{}
}

// MCPServerModel represents the database model for MCP servers
type MCPServerModel struct {
	ID          string `gorm:"primaryKey;column:id;size:32"`
	TenantID    string `gorm:"column:tenant_id;size:32;index"`
	Name        string `gorm:"column:name;size:255"`
	ServerType  string `gorm:"column:server_type;size:32"`
	URL         string `gorm:"column:url;size:1024"`
	Description string `gorm:"column:description;type:text"`
	Headers     string `gorm:"column:headers;type:json"`
	Variables   string `gorm:"column:variables;type:json"`
	CreateDate  string `gorm:"column:create_date"`
	UpdateDate  string `gorm:"column:update_date"`
}

// TableName returns the table name for MCPServer
func (MCPServerModel) TableName() string {
	return "mcp_server"
}

// GetByID retrieves an MCP server by ID
func (s *MCPServerService) GetByID(id string) (*common.MCPServer, error) {
	database := db.GetDB()
	if database == nil {
		return nil, fmt.Errorf("database not initialized")
	}

	var model MCPServerModel
	result := database.DB().Where("id = ?", id).First(&model)
	if result.Error != nil {
		return nil, result.Error
	}

	return s.modelToMCPServer(&model)
}

// GetByTenantID retrieves all MCP servers for a tenant
func (s *MCPServerService) GetByTenantID(tenantID string) ([]*common.MCPServer, error) {
	database := db.GetDB()
	if database == nil {
		return nil, fmt.Errorf("database not initialized")
	}

	var models []MCPServerModel
	result := database.DB().Where("tenant_id = ?", tenantID).Order("create_date DESC").Find(&models)
	if result.Error != nil {
		return nil, result.Error
	}

	servers := make([]*common.MCPServer, 0, len(models))
	for _, model := range models {
		server, err := s.modelToMCPServer(&model)
		if err != nil {
			continue
		}
		servers = append(servers, server)
	}

	return servers, nil
}

// GetByNameAndTenant retrieves an MCP server by name and tenant
func (s *MCPServerService) GetByNameAndTenant(name, tenantID string) (*common.MCPServer, error) {
	database := db.GetDB()
	if database == nil {
		return nil, fmt.Errorf("database not initialized")
	}

	var model MCPServerModel
	result := database.DB().Where("name = ? AND tenant_id = ?", name, tenantID).First(&model)
	if result.Error != nil {
		return nil, result.Error
	}

	return s.modelToMCPServer(&model)
}

// modelToMCPServer converts a database model to common.MCPServer
func (s *MCPServerService) modelToMCPServer(model *MCPServerModel) (*common.MCPServer, error) {
	server := &common.MCPServer{
		ID:          model.ID,
		TenantID:    model.TenantID,
		Name:        model.Name,
		ServerType:  common.MCPServerType(model.ServerType),
		URL:         model.URL,
		Description: model.Description,
		CreateDate:  model.CreateDate,
		UpdateDate:  model.UpdateDate,
	}

	// Parse headers JSON
	if model.Headers != "" {
		var headers map[string]string
		if err := json.Unmarshal([]byte(model.Headers), &headers); err == nil {
			server.Headers = headers
		}
	}

	// Parse variables JSON
	if model.Variables != "" {
		var variables map[string]string
		if err := json.Unmarshal([]byte(model.Variables), &variables); err == nil {
			server.Variables = variables
		}
	}

	return server, nil
}

// Global MCP server service instance
var globalMCPServerService = NewMCPServerService()

// GetMCPServerByID retrieves an MCP server by ID using the global service
func GetMCPServerByID(id string) (*common.MCPServer, error) {
	return globalMCPServerService.GetByID(id)
}

// GetMCPServersByTenantID retrieves all MCP servers for a tenant using the global service
func GetMCPServersByTenantID(tenantID string) ([]*common.MCPServer, error) {
	return globalMCPServerService.GetByTenantID(tenantID)
}
