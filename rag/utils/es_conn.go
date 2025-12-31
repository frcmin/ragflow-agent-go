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

import (
	"context"
	"encoding/json"
	"log"
	"ragflow/common"
	"sync"
	"time"

	"github.com/olivere/elastic/v7"
)

// ESConfig holds Elasticsearch configuration
type ESConfig struct {
	Hosts       string `json:"hosts" yaml:"hosts"`
	Username    string `json:"username" yaml:"username"`
	Password    string `json:"password" yaml:"password"`
	VerifyCerts bool   `json:"verify_certs" yaml:"verify_certs"`
}

// ESConnection wraps the Elasticsearch client
type ESConnection struct {
	client  *elastic.Client
	config  *ESConfig
	info    map[string]interface{}
	mapping map[string]interface{}
	mu      sync.RWMutex
}

var (
	esInstance *ESConnection
	esOnce     sync.Once
)

// GetESConnection returns the singleton ES instance
// Uses configuration from common.ES (loaded from service_conf.yaml)
func GetESConnection() *ESConnection {
	esOnce.Do(func() {
		// Build config from common.ES settings
		config := buildESConfigFromSettings()
		esInstance = &ESConnection{config: config}
		esInstance.connect()
	})
	return esInstance
}

// buildESConfigFromSettings builds ESConfig from service_conf.yaml via common.GetESConfig()
func buildESConfigFromSettings() *ESConfig {
	config := &ESConfig{
		Hosts: "http://localhost:9200", // default
	}

	// Read from service_conf.yaml via common.GetESConfig()
	esConfig := common.GetESConfig()
	if esConfig == nil {
		log.Printf("Warning: common.GetESConfig() returned nil, using default Elasticsearch config")
		return config
	}

	// Read hosts
	if esConfig.Hosts != "" {
		config.Hosts = esConfig.Hosts
	}

	// Read username
	config.Username = esConfig.Username

	// Read password
	config.Password = esConfig.Password

	log.Printf("Elasticsearch config loaded from service_conf.yaml: hosts=%s, username=%s", config.Hosts, config.Username)
	return config
}

// NewESConnection creates a new ESConnection instance
func NewESConnection(config *ESConfig) *ESConnection {
	es := &ESConnection{config: config}
	es.connect()
	return es
}

// SetConfig sets the ES configuration
func (e *ESConnection) SetConfig(config *ESConfig) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.config = config
	e.connect()
}

func (e *ESConnection) connect() {
	if e.config == nil {
		e.config = &ESConfig{
			Hosts: "http://localhost:9200",
		}
	}

	var opts []elastic.ClientOptionFunc
	opts = append(opts, elastic.SetURL(e.config.Hosts))
	if e.config.Username != "" && e.config.Password != "" {
		opts = append(opts, elastic.SetBasicAuth(e.config.Username, e.config.Password))
	}
	opts = append(opts, elastic.SetSniff(false))
	opts = append(opts, elastic.SetHealthcheck(true))
	opts = append(opts, elastic.SetHealthcheckTimeout(600*time.Second))

	var err error
	e.client, err = elastic.NewClient(opts...)
	if err != nil {
		log.Printf("Failed to connect to Elasticsearch: %v", err)
		return
	}

	e.info = map[string]interface{}{}

	log.Printf("Connected to Elasticsearch %s", e.config.Hosts)
}

// DBType returns the database type
func (e *ESConnection) DBType() string {
	return "elasticsearch"
}

// Health returns the cluster health
func (e *ESConnection) Health() (map[string]interface{}, error) {
	ctx := context.Background()
	health, err := e.client.ClusterHealth().Do(ctx)
	if err != nil {
		return nil, err
	}

	return map[string]interface{}{
		"type":                      "elasticsearch",
		"cluster_name":              health.ClusterName,
		"status":                    health.Status,
		"number_of_nodes":           health.NumberOfNodes,
		"number_of_data_nodes":      health.NumberOfDataNodes,
		"active_primary_shards":     health.ActivePrimaryShards,
		"active_shards":             health.ActiveShards,
		"relocating_shards":         health.RelocatingShards,
		"initializing_shards":       health.InitializingShards,
		"unassigned_shards":         health.UnassignedShards,
		"delayed_unassigned_shards": health.DelayedUnassignedShards,
		"number_of_pending_tasks":   health.NumberOfPendingTasks,
		"number_of_in_flight_fetch": health.NumberOfInFlightFetch,
		"task_max_waiting_in_queue": health.TaskMaxWaitTimeInQueueInMillis,
		"active_shards_percent":     health.ActiveShardsPercentAsNumber,
	}, nil
}

// CreateIndex creates an index with settings and mappings
func (e *ESConnection) CreateIndex(indexName, knowledgebaseID string, vectorSize int) error {
	ctx := context.Background()

	exists, err := e.IndexExists(indexName, knowledgebaseID)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	mapping := e.getDefaultMapping(vectorSize)
	mappingJSON, _ := json.Marshal(mapping)

	_, err = e.client.CreateIndex(indexName).Body(string(mappingJSON)).Do(ctx)
	if err != nil {
		log.Printf("ESConnection.CreateIndex error %s: %v", indexName, err)
		return err
	}
	return nil
}

// DeleteIndex deletes an index
func (e *ESConnection) DeleteIndex(indexName, knowledgebaseID string) error {
	ctx := context.Background()

	if knowledgebaseID != "" {
		// Don't delete index when deleting a knowledge base, only when deleting the whole tenant
		return nil
	}

	_, err := e.client.DeleteIndex(indexName).Do(ctx)
	if err != nil {
		if elastic.IsNotFound(err) {
			return nil
		}
		log.Printf("ESConnection.DeleteIndex error %s: %v", indexName, err)
		return err
	}
	return nil
}

// IndexExists checks if an index exists
func (e *ESConnection) IndexExists(indexName, knowledgebaseID string) (bool, error) {
	ctx := context.Background()
	return e.client.IndexExists(indexName).Do(ctx)
}

// Search performs a search query
func (e *ESConnection) Search(indexNames []string, query elastic.Query, from, size int) (*elastic.SearchResult, error) {
	ctx := context.Background()

	service := e.client.Search().Index(indexNames...).Query(query).From(from).Size(size)
	return service.Do(ctx)
}

// Insert inserts a document
func (e *ESConnection) Insert(indexName, docID string, doc interface{}) error {
	ctx := context.Background()
	_, err := e.client.Index().Index(indexName).Id(docID).BodyJson(doc).Do(ctx)
	return err
}

// Update updates a document
func (e *ESConnection) Update(indexName, docID string, doc interface{}) error {
	ctx := context.Background()
	_, err := e.client.Update().Index(indexName).Id(docID).Doc(doc).Do(ctx)
	return err
}

// Delete deletes a document
func (e *ESConnection) Delete(indexName, docID string) error {
	ctx := context.Background()
	_, err := e.client.Delete().Index(indexName).Id(docID).Do(ctx)
	if elastic.IsNotFound(err) {
		return nil
	}
	return err
}

// Get retrieves a document by ID
func (e *ESConnection) Get(indexName, docID string) (*elastic.GetResult, error) {
	ctx := context.Background()
	return e.client.Get().Index(indexName).Id(docID).Do(ctx)
}

// Bulk performs a bulk operation
func (e *ESConnection) Bulk(requests []elastic.BulkableRequest) error {
	ctx := context.Background()
	service := e.client.Bulk()
	for _, req := range requests {
		service.Add(req)
	}
	_, err := service.Do(ctx)
	return err
}

// Close closes the connection
func (e *ESConnection) Close() {
	// elastic client doesn't need explicit close
}

// GetClient returns the underlying client
func (e *ESConnection) GetClient() *elastic.Client {
	return e.client
}

func (e *ESConnection) getDefaultMapping(vectorSize int) map[string]interface{} {
	if vectorSize <= 0 {
		vectorSize = 1024
	}

	return map[string]interface{}{
		"settings": map[string]interface{}{
			"index": map[string]interface{}{
				"number_of_shards":   1,
				"number_of_replicas": 0,
			},
			"analysis": map[string]interface{}{
				"analyzer": map[string]interface{}{
					"default": map[string]interface{}{
						"type": "standard",
					},
				},
			},
		},
		"mappings": map[string]interface{}{
			"properties": map[string]interface{}{
				"id": map[string]interface{}{
					"type": "keyword",
				},
				"kb_id": map[string]interface{}{
					"type": "keyword",
				},
				"doc_id": map[string]interface{}{
					"type": "keyword",
				},
				"docnm_kwd": map[string]interface{}{
					"type": "keyword",
				},
				"title_tks": map[string]interface{}{
					"type": "text",
				},
				"content_ltks": map[string]interface{}{
					"type": "text",
				},
				"content_with_weight": map[string]interface{}{
					"type": "text",
				},
				"q_vec": map[string]interface{}{
					"type":       "dense_vector",
					"dims":       vectorSize,
					"index":      true,
					"similarity": "cosine",
				},
				"important_kwd": map[string]interface{}{
					"type": "keyword",
				},
				"position_int": map[string]interface{}{
					"type": "integer",
				},
				"available_int": map[string]interface{}{
					"type": "integer",
				},
				"create_time": map[string]interface{}{
					"type": "date",
				},
				"create_timestamp_flt": map[string]interface{}{
					"type": "float",
				},
			},
		},
	}
}
