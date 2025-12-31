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
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"ragflow/common"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/opensearch-project/opensearch-go/v2"
	"github.com/opensearch-project/opensearch-go/v2/opensearchapi"
)

const (
	OSAttemptTime = 2
)

// OSConfig holds OpenSearch configuration
type OSConfig struct {
	Hosts       string `json:"hosts" yaml:"hosts"`
	Username    string `json:"username" yaml:"username"`
	Password    string `json:"password" yaml:"password"`
	VerifyCerts bool   `json:"verify_certs" yaml:"verify_certs"`
}

// OSConnection wraps the OpenSearch client
type OSConnection struct {
	client  *opensearch.Client
	config  *OSConfig
	info    map[string]interface{}
	mapping map[string]interface{}
	mu      sync.RWMutex
}

var (
	osInstance *OSConnection
	osOnce     sync.Once
)

// GetOSConnection returns the singleton OpenSearch instance
// Uses configuration from common.OS (loaded from service_conf.yaml)
func GetOSConnection() *OSConnection {
	osOnce.Do(func() {
		// Build config from common.OS settings
		config := buildOSConfigFromSettings()
		osInstance = &OSConnection{config: config}
		osInstance.connect()
	})
	return osInstance
}

// buildOSConfigFromSettings builds OSConfig from service_conf.yaml via common.GetOSConfig()
func buildOSConfigFromSettings() *OSConfig {
	config := &OSConfig{
		Hosts: "http://localhost:9200", // default
	}

	// Read from service_conf.yaml via common.GetOSConfig()
	osConfig := common.GetOSConfig()
	if osConfig == nil {
		log.Printf("Warning: common.GetOSConfig() returned nil, using default OpenSearch config")
		return config
	}

	// Read hosts
	if osConfig.Hosts != "" {
		config.Hosts = osConfig.Hosts
	}

	// Read username
	config.Username = osConfig.Username

	// Read password
	config.Password = osConfig.Password

	log.Printf("OpenSearch config loaded from service_conf.yaml: hosts=%s, username=%s", config.Hosts, config.Username)
	return config
}

// NewOSConnection creates a new OSConnection instance
func NewOSConnection(config *OSConfig) *OSConnection {
	os := &OSConnection{config: config}
	os.connect()
	return os
}

// SetConfig sets the OS configuration
func (o *OSConnection) SetConfig(config *OSConfig) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.config = config
	o.connect()
}

func (o *OSConnection) connect() {
	if o.config == nil {
		o.config = &OSConfig{
			Hosts: "http://localhost:9200",
		}
	}

	hosts := strings.Split(o.config.Hosts, ",")
	for i := range hosts {
		hosts[i] = strings.TrimSpace(hosts[i])
	}

	cfg := opensearch.Config{
		Addresses: hosts,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: !o.config.VerifyCerts},
		},
	}

	if o.config.Username != "" && o.config.Password != "" {
		cfg.Username = o.config.Username
		cfg.Password = o.config.Password
	}

	var err error
	for i := 0; i < OSAttemptTime; i++ {
		o.client, err = opensearch.NewClient(cfg)
		if err != nil {
			common.Errorf("Failed to connect to OpenSearch: %v. Waiting...", err)
			time.Sleep(5 * time.Second)
			continue
		}

		// Get info
		res, err := o.client.Info()
		if err != nil {
			common.Errorf("Failed to get OpenSearch info: %v. Waiting...", err)
			time.Sleep(5 * time.Second)
			continue
		}
		defer res.Body.Close()

		if res.IsError() {
			common.Errorf("OpenSearch info error: %s. Waiting...", res.String())
			time.Sleep(5 * time.Second)
			continue
		}

		if err := json.NewDecoder(res.Body).Decode(&o.info); err != nil {
			common.Errorf("Failed to decode OpenSearch info: %v", err)
		}
		break
	}

	// Check ping
	pingRes, err := o.client.Ping()
	if err != nil || pingRes.IsError() {
		common.Errorf("OpenSearch %s is unhealthy in 120s", o.config.Hosts)
		return
	}

	// Check version
	if version, ok := o.info["version"].(map[string]interface{}); ok {
		if number, ok := version["number"].(string); ok {
			parts := strings.Split(number, ".")
			if len(parts) > 0 {
				majorVersion, _ := strconv.Atoi(parts[0])
				if majorVersion < 2 {
					common.Errorf("OpenSearch version must be >= 2, current: %s", number)
					return
				}
			}
		}
	}

	// Load mapping from conf file
	o.loadMapping()

	common.Infof("OpenSearch %s is healthy", o.config.Hosts)
}

func (o *OSConnection) loadMapping() {
	// Try to find mapping file
	possiblePaths := []string{
		"conf/os_mapping.json",
		"../conf/os_mapping.json",
		"../../conf/os_mapping.json",
	}

	for _, path := range possiblePaths {
		absPath, _ := filepath.Abs(path)
		if _, err := os.Stat(absPath); err == nil {
			data, err := os.ReadFile(absPath)
			if err != nil {
				log.Printf("Failed to read OS mapping file: %v", err)
				return
			}
			if err := json.Unmarshal(data, &o.mapping); err != nil {
				log.Printf("Failed to parse OS mapping file: %v", err)
				return
			}
			return
		}
	}

	// Use default mapping if file not found
	o.mapping = o.getDefaultMapping(1024)
}

// DBType returns the database type
func (o *OSConnection) DBType() string {
	return "opensearch"
}

// Health returns the cluster health
func (o *OSConnection) Health() (map[string]interface{}, error) {
	res, err := o.client.Cluster.Health()
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	if res.IsError() {
		return nil, fmt.Errorf("health check failed: %s", res.String())
	}

	var health map[string]interface{}
	if err := json.NewDecoder(res.Body).Decode(&health); err != nil {
		return nil, err
	}

	health["type"] = "opensearch"
	return health, nil
}

// CreateIdx creates an index
func (o *OSConnection) CreateIdx(indexName, knowledgebaseID string, vectorSize int) error {
	exists, err := o.IndexExist(indexName, knowledgebaseID)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	mappingBody, err := json.Marshal(o.mapping)
	if err != nil {
		return err
	}

	req := opensearchapi.IndicesCreateRequest{
		Index: indexName,
		Body:  bytes.NewReader(mappingBody),
	}

	res, err := req.Do(context.Background(), o.client)
	if err != nil {
		log.Printf("OSConnection.CreateIdx error %s: %v", indexName, err)
		return err
	}
	defer res.Body.Close()

	if res.IsError() {
		log.Printf("OSConnection.CreateIdx error %s: %s", indexName, res.String())
		return fmt.Errorf("create index failed: %s", res.String())
	}

	return nil
}

// DeleteIdx deletes an index
func (o *OSConnection) DeleteIdx(indexName, knowledgebaseID string) error {
	if knowledgebaseID != "" {
		// The index need to be alive after any kb deletion since all kb under this tenant are in one index
		return nil
	}

	req := opensearchapi.IndicesDeleteRequest{
		Index:          []string{indexName},
		AllowNoIndices: boolPtr(true),
	}

	res, err := req.Do(context.Background(), o.client)
	if err != nil {
		log.Printf("OSConnection.DeleteIdx error %s: %v", indexName, err)
		return err
	}
	defer res.Body.Close()

	if res.IsError() && res.StatusCode != 404 {
		log.Printf("OSConnection.DeleteIdx error %s: %s", indexName, res.String())
	}

	return nil
}

// IndexExist checks if an index exists
func (o *OSConnection) IndexExist(indexName, knowledgebaseID string) (bool, error) {
	for i := 0; i < OSAttemptTime; i++ {
		req := opensearchapi.IndicesExistsRequest{
			Index: []string{indexName},
		}

		res, err := req.Do(context.Background(), o.client)
		if err != nil {
			if strings.Contains(err.Error(), "Timeout") || strings.Contains(err.Error(), "Conflict") {
				continue
			}
			log.Printf("OSConnection.IndexExist error: %v", err)
			return false, err
		}
		defer res.Body.Close()

		return res.StatusCode == 200, nil
	}
	return false, nil
}

// Search performs a search query
func (o *OSConnection) Search(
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
) (interface{}, error) {
	// Build bool query
	boolQuery := map[string]interface{}{
		"must":   []interface{}{},
		"filter": []interface{}{},
		"should": []interface{}{},
	}

	// Add kb_id filter
	condition["kb_id"] = knowledgebaseIDs

	// Add condition filters
	for k, v := range condition {
		if k == "_id" {
			continue
		}
		if k == "available_int" {
			if v == 0 || v == "0" {
				boolQuery["filter"] = append(boolQuery["filter"].([]interface{}),
					map[string]interface{}{"range": map[string]interface{}{"available_int": map[string]interface{}{"lt": 1}}})
			} else {
				boolQuery["filter"] = append(boolQuery["filter"].([]interface{}),
					map[string]interface{}{"bool": map[string]interface{}{"must_not": map[string]interface{}{"range": map[string]interface{}{"available_int": map[string]interface{}{"lt": 1}}}}})
			}
			continue
		}
		if v == nil || v == "" {
			continue
		}
		switch val := v.(type) {
		case []interface{}:
			boolQuery["filter"] = append(boolQuery["filter"].([]interface{}),
				map[string]interface{}{"terms": map[string]interface{}{k: val}})
		case []string:
			boolQuery["filter"] = append(boolQuery["filter"].([]interface{}),
				map[string]interface{}{"terms": map[string]interface{}{k: val}})
		case string:
			boolQuery["filter"] = append(boolQuery["filter"].([]interface{}),
				map[string]interface{}{"term": map[string]interface{}{k: val}})
		case int, int64, float64:
			boolQuery["filter"] = append(boolQuery["filter"].([]interface{}),
				map[string]interface{}{"term": map[string]interface{}{k: val}})
		}
	}

	// Determine vector similarity weight
	vectorSimilarityWeight := 0.5
	for _, m := range matchExprs {
		if fusion, ok := m.(FusionExpr); ok {
			if fusion.Method == "weighted_sum" {
				if weights, ok := fusion.FusionParams["weights"].(string); ok {
					parts := strings.Split(weights, ",")
					if len(parts) >= 2 {
						vectorSimilarityWeight, _ = strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
					}
				}
			}
		}
	}

	// Process match expressions
	useKNN := false
	knnQuery := make(map[string]interface{})
	var textQuery map[string]interface{}

	for _, m := range matchExprs {
		switch expr := m.(type) {
		case MatchTextExpr:
			minimumShouldMatch := "0%"
			if msm, ok := expr.ExtraOptions["minimum_should_match"]; ok {
				switch v := msm.(type) {
				case float64:
					minimumShouldMatch = fmt.Sprintf("%d%%", int(v*100))
				case string:
					minimumShouldMatch = v
				}
			}

			textQuery = map[string]interface{}{
				"query_string": map[string]interface{}{
					"fields":               expr.Fields,
					"type":                 "best_fields",
					"query":                expr.MatchingText,
					"minimum_should_match": minimumShouldMatch,
					"boost":                1.0, // Python: boost=1 on query_string
				},
			}
			// Will add to must or should later based on whether KNN is used
			boolQuery["boost"] = 1.0 - vectorSimilarityWeight

		case MatchDenseExpr:
			useKNN = true
			similarity := 0.0
			if sim, ok := expr.ExtraOptions["similarity"].(float64); ok {
				similarity = sim
			}

			knnQuery[expr.VectorColumnName] = map[string]interface{}{
				"vector": expr.EmbeddingData,
				"k":      expr.TopN,
				"filter": map[string]interface{}{"bool": boolQuery}, // Filter only uses filter conditions, not text query
				"boost":  similarity,
			}
		}
	}

	// Add text query to bool query
	// Python puts text query in "must" always, then the entire boolQuery becomes KNN filter
	if textQuery != nil {
		boolQuery["must"] = append(boolQuery["must"].([]interface{}), textQuery)
	}

	// Add rank feature queries
	if rankFeature != nil {
		for fld, sc := range rankFeature {
			fieldName := fld
			if fld != "pagerank_fea" {
				fieldName = fmt.Sprintf("tag_fea.%s", fld)
			}
			boolQuery["should"] = append(boolQuery["should"].([]interface{}),
				map[string]interface{}{
					"rank_feature": map[string]interface{}{
						"field":  fieldName,
						"linear": map[string]interface{}{},
						"boost":  sc,
					},
				})
		}
	}

	// Build search body
	searchBody := make(map[string]interface{})

	if useKNN {
		searchBody["query"] = map[string]interface{}{"knn": knnQuery}
	} else {
		searchBody["query"] = map[string]interface{}{"bool": boolQuery}
	}

	// Add highlighting
	if len(highlightFields) > 0 {
		highlights := make(map[string]interface{})
		for _, field := range highlightFields {
			highlights[field] = map[string]interface{}{
				"force_source":        true,
				"no_match_size":       30,
				"require_field_match": false,
			}
		}
		searchBody["highlight"] = map[string]interface{}{
			"fields": highlights,
		}
	}

	// Add sorting
	if orderBy != nil && len(orderBy.OrderFields) > 0 {
		var sortArray []interface{}
		for _, of := range orderBy.OrderFields {
			order := "asc"
			if !of.Ascending {
				order = "desc"
			}

			orderInfo := map[string]interface{}{"order": order}
			if of.Field == "page_num_int" || of.Field == "top_int" {
				orderInfo["unmapped_type"] = "float"
				orderInfo["mode"] = "avg"
				orderInfo["numeric_type"] = "double"
			} else if strings.HasSuffix(of.Field, "_int") || strings.HasSuffix(of.Field, "_flt") {
				orderInfo["unmapped_type"] = "float"
			} else {
				orderInfo["unmapped_type"] = "text"
			}

			sortArray = append(sortArray, map[string]interface{}{of.Field: orderInfo})
		}
		searchBody["sort"] = sortArray
	}

	// Add aggregations
	if len(aggFields) > 0 {
		aggs := make(map[string]interface{})
		for _, fld := range aggFields {
			aggs[fmt.Sprintf("aggs_%s", fld)] = map[string]interface{}{
				"terms": map[string]interface{}{
					"field": fld,
					"size":  1000000,
				},
			}
		}
		searchBody["aggs"] = aggs
	}

	// Add pagination
	if limit > 0 {
		searchBody["from"] = offset
		searchBody["size"] = limit
	}

	searchBody["track_total_hits"] = true

	bodyJSON, err := json.Marshal(searchBody)
	if err != nil {
		return nil, err
	}

	//	common.Infof("OSConnection.search %v query: %s", indexNames, string(bodyJSON))

	// Execute search with retries
	for i := 0; i < OSAttemptTime; i++ {
		req := opensearchapi.SearchRequest{
			Index:          indexNames,
			Body:           bytes.NewReader(bodyJSON),
			Timeout:        600 * time.Second,
			TrackTotalHits: true,
		}

		res, err := req.Do(context.Background(), o.client)
		if err != nil {
			if strings.Contains(err.Error(), "Timeout") {
				continue
			}
			common.Errorf("OSConnection.search %v error: %v", indexNames, err)
			return nil, err
		}
		defer res.Body.Close()

		if res.IsError() {
			common.Errorf("OSConnection.search %v error: %s", indexNames, res.String())
			return nil, fmt.Errorf("search error: %s", res.String())
		}

		var result map[string]interface{}
		if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
			return nil, err
		}

		if timedOut, ok := result["timed_out"].(bool); ok && timedOut {
			return nil, fmt.Errorf("OpenSearch Timeout")
		}

		// Debug: log the result summary
		if hits, ok := result["hits"].(map[string]interface{}); ok {
			if total, ok := hits["total"].(map[string]interface{}); ok {
				common.Infof("OSConnection.search %v result: total=%v", indexNames, total["value"])
			}
			if hitsList, ok := hits["hits"].([]interface{}); ok {
				common.Infof("OSConnection.search %v result: hits_count=%d", indexNames, len(hitsList))
			}
		}

		return result, nil
	}

	return nil, fmt.Errorf("OSConnection.search timeout for %d times", OSAttemptTime)
}

// Get retrieves a document by ID
func (o *OSConnection) Get(chunkID, indexName string, knowledgebaseIDs []string) (map[string]interface{}, error) {
	for i := 0; i < OSAttemptTime; i++ {
		req := opensearchapi.GetRequest{
			Index:      indexName,
			DocumentID: chunkID,
		}

		res, err := req.Do(context.Background(), o.client)
		if err != nil {
			if strings.Contains(err.Error(), "Timeout") {
				continue
			}
			common.Errorf("OSConnection.Get(%s) error: %v", chunkID, err)
			return nil, err
		}
		defer res.Body.Close()

		if res.StatusCode == 404 {
			return nil, nil
		}

		if res.IsError() {
			return nil, fmt.Errorf("get error: %s", res.String())
		}

		var result map[string]interface{}
		if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
			return nil, err
		}

		if timedOut, ok := result["timed_out"].(bool); ok && timedOut {
			return nil, fmt.Errorf("OpenSearch Timeout")
		}

		if source, ok := result["_source"].(map[string]interface{}); ok {
			source["id"] = chunkID
			return source, nil
		}

		return nil, nil
	}

	return nil, fmt.Errorf("OSConnection.Get timeout for %d times", OSAttemptTime)
}

// Insert inserts documents in bulk
func (o *OSConnection) Insert(documents []map[string]interface{}, indexName, knowledgebaseID string) ([]string, error) {
	if len(documents) == 0 {
		return nil, nil
	}

	var buf bytes.Buffer
	for _, doc := range documents {
		docID, ok := doc["id"].(string)
		if !ok {
			continue
		}

		// Create copy without "id" in body
		docCopy := make(map[string]interface{})
		for k, v := range doc {
			if k != "id" {
				docCopy[k] = v
			}
		}

		// Write action line
		meta := map[string]interface{}{
			"index": map[string]interface{}{
				"_index": indexName,
				"_id":    docID,
			},
		}
		metaJSON, _ := json.Marshal(meta)
		buf.Write(metaJSON)
		buf.WriteByte('\n')

		// Write document line
		docJSON, _ := json.Marshal(docCopy)
		buf.Write(docJSON)
		buf.WriteByte('\n')
	}

	var errors []string
	for i := 0; i < OSAttemptTime; i++ {
		req := opensearchapi.BulkRequest{
			Index:   indexName,
			Body:    &buf,
			Refresh: "false",
			Timeout: 60 * time.Second,
		}

		res, err := req.Do(context.Background(), o.client)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "timeout") {
				errors = append(errors, err.Error())
				time.Sleep(3 * time.Second)
				continue
			}
			common.Errorf("OSConnection.Insert error: %v", err)
			return []string{err.Error()}, err
		}
		defer res.Body.Close()

		if res.IsError() {
			return []string{res.String()}, fmt.Errorf("bulk insert error: %s", res.String())
		}

		var result map[string]interface{}
		if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
			return nil, err
		}

		// Check for errors in response
		if hasErrors, ok := result["errors"].(bool); ok && hasErrors {
			if items, ok := result["items"].([]interface{}); ok {
				for _, item := range items {
					if itemMap, ok := item.(map[string]interface{}); ok {
						for _, action := range []string{"create", "delete", "index", "update"} {
							if actionData, ok := itemMap[action].(map[string]interface{}); ok {
								if errData, ok := actionData["error"]; ok {
									id := actionData["_id"]
									errors = append(errors, fmt.Sprintf("%v:%v", id, errData))
								}
							}
						}
					}
				}
			}
		}

		return errors, nil
	}

	return errors, nil
}

// Update updates documents
func (o *OSConnection) Update(condition, newValue map[string]interface{}, indexName, knowledgebaseID string) (bool, error) {
	// Remove id from newValue
	doc := make(map[string]interface{})
	for k, v := range newValue {
		if k != "id" {
			doc[k] = v
		}
	}

	// Check if updating a specific single document
	if id, ok := condition["id"].(string); ok && id != "" {
		for i := 0; i < OSAttemptTime; i++ {
			updateBody := map[string]interface{}{"doc": doc}
			bodyJSON, _ := json.Marshal(updateBody)

			req := opensearchapi.UpdateRequest{
				Index:      indexName,
				DocumentID: id,
				Body:       bytes.NewReader(bodyJSON),
			}

			res, err := req.Do(context.Background(), o.client)
			if err != nil {
				if regexp.MustCompile(`(?i)(timeout|connection)`).MatchString(err.Error()) {
					continue
				}
				common.Errorf("OSConnection.Update error: %v", err)
				return false, err
			}
			defer res.Body.Close()

			if res.IsError() {
				common.Errorf("OSConnection.Update error: %s", res.String())
				return false, nil
			}

			return true, nil
		}
		return false, nil
	}

	// Update by query for multiple documents
	boolQuery := map[string]interface{}{
		"filter": []interface{}{},
	}

	for k, v := range condition {
		if v == nil || v == "" {
			continue
		}
		if k == "exists" {
			boolQuery["filter"] = append(boolQuery["filter"].([]interface{}),
				map[string]interface{}{"exists": map[string]interface{}{"field": v}})
			continue
		}
		switch val := v.(type) {
		case []interface{}:
			boolQuery["filter"] = append(boolQuery["filter"].([]interface{}),
				map[string]interface{}{"terms": map[string]interface{}{k: val}})
		case []string:
			boolQuery["filter"] = append(boolQuery["filter"].([]interface{}),
				map[string]interface{}{"terms": map[string]interface{}{k: val}})
		case string, int, int64, float64:
			boolQuery["filter"] = append(boolQuery["filter"].([]interface{}),
				map[string]interface{}{"term": map[string]interface{}{k: val}})
		}
	}

	// Build script
	var scripts []string
	params := make(map[string]interface{})

	for k, v := range newValue {
		if k == "remove" {
			switch val := v.(type) {
			case string:
				scripts = append(scripts, fmt.Sprintf("ctx._source.remove('%s');", val))
			case map[string]interface{}:
				for kk, vv := range val {
					scripts = append(scripts, fmt.Sprintf("int i=ctx._source.%s.indexOf(params.p_%s);ctx._source.%s.remove(i);", kk, kk, kk))
					params[fmt.Sprintf("p_%s", kk)] = vv
				}
			}
			continue
		}
		if k == "add" {
			if val, ok := v.(map[string]interface{}); ok {
				for kk, vv := range val {
					scripts = append(scripts, fmt.Sprintf("ctx._source.%s.add(params.pp_%s);", kk, kk))
					if s, ok := vv.(string); ok {
						params[fmt.Sprintf("pp_%s", kk)] = strings.TrimSpace(s)
					}
				}
			}
			continue
		}
		if v == nil && k != "available_int" {
			continue
		}

		switch val := v.(type) {
		case string:
			cleanVal := regexp.MustCompile(`(['\n\r]|\\.)`).ReplaceAllString(val, " ")
			params[fmt.Sprintf("pp_%s", k)] = cleanVal
			scripts = append(scripts, fmt.Sprintf("ctx._source.%s=params.pp_%s;", k, k))
		case int, int64, float64:
			scripts = append(scripts, fmt.Sprintf("ctx._source.%s=%v;", k, val))
		case []interface{}:
			valJSON, _ := json.Marshal(val)
			params[fmt.Sprintf("pp_%s", k)] = string(valJSON)
			scripts = append(scripts, fmt.Sprintf("ctx._source.%s=params.pp_%s;", k, k))
		}
	}

	updateBody := map[string]interface{}{
		"query": map[string]interface{}{"bool": boolQuery},
		"script": map[string]interface{}{
			"source": strings.Join(scripts, ""),
			"params": params,
		},
	}

	bodyJSON, _ := json.Marshal(updateBody)

	for i := 0; i < OSAttemptTime; i++ {
		req := opensearchapi.UpdateByQueryRequest{
			Index:     []string{indexName},
			Body:      bytes.NewReader(bodyJSON),
			Refresh:   boolPtr(true),
			Conflicts: "proceed",
			Slices:    "5",
		}

		res, err := req.Do(context.Background(), o.client)
		if err != nil {
			if regexp.MustCompile(`(?i)(timeout|connection|conflict)`).MatchString(err.Error()) {
				continue
			}
			common.Errorf("OSConnection.Update error: %v", err)
			return false, err
		}
		defer res.Body.Close()

		if res.IsError() {
			common.Errorf("OSConnection.Update error: %s", res.String())
			if regexp.MustCompile(`(?i)(timeout|connection|conflict)`).MatchString(res.String()) {
				continue
			}
			return false, nil
		}

		return true, nil
	}

	return false, nil
}

// Delete deletes documents
func (o *OSConnection) Delete(condition map[string]interface{}, indexName, knowledgebaseID string) (int, error) {
	var query map[string]interface{}

	if id, ok := condition["id"]; ok {
		var chunkIDs []interface{}
		switch v := id.(type) {
		case []interface{}:
			chunkIDs = v
		case []string:
			for _, s := range v {
				chunkIDs = append(chunkIDs, s)
			}
		case string:
			chunkIDs = []interface{}{v}
		}

		if len(chunkIDs) == 0 {
			query = map[string]interface{}{"match_all": map[string]interface{}{}}
		} else {
			query = map[string]interface{}{"ids": map[string]interface{}{"values": chunkIDs}}
		}
	} else {
		boolQuery := map[string]interface{}{
			"must":     []interface{}{},
			"must_not": []interface{}{},
			"filter":   []interface{}{},
		}

		for k, v := range condition {
			if k == "exists" {
				boolQuery["filter"] = append(boolQuery["filter"].([]interface{}),
					map[string]interface{}{"exists": map[string]interface{}{"field": v}})
			} else if k == "must_not" {
				if mn, ok := v.(map[string]interface{}); ok {
					for kk, vv := range mn {
						if kk == "exists" {
							boolQuery["must_not"] = append(boolQuery["must_not"].([]interface{}),
								map[string]interface{}{"exists": map[string]interface{}{"field": vv}})
						}
					}
				}
			} else {
				switch val := v.(type) {
				case []interface{}:
					boolQuery["must"] = append(boolQuery["must"].([]interface{}),
						map[string]interface{}{"terms": map[string]interface{}{k: val}})
				case []string:
					boolQuery["must"] = append(boolQuery["must"].([]interface{}),
						map[string]interface{}{"terms": map[string]interface{}{k: val}})
				case string, int, int64, float64:
					boolQuery["must"] = append(boolQuery["must"].([]interface{}),
						map[string]interface{}{"term": map[string]interface{}{k: val}})
				}
			}
		}

		query = map[string]interface{}{"bool": boolQuery}
	}

	deleteBody := map[string]interface{}{"query": query}
	bodyJSON, _ := json.Marshal(deleteBody)

	//common.Infof("OSConnection.Delete query: %s", string(bodyJSON))

	for i := 0; i < OSAttemptTime; i++ {
		req := opensearchapi.DeleteByQueryRequest{
			Index:   []string{indexName},
			Body:    bytes.NewReader(bodyJSON),
			Refresh: boolPtr(true),
		}

		res, err := req.Do(context.Background(), o.client)
		if err != nil {
			if regexp.MustCompile(`(?i)(timeout|connection)`).MatchString(err.Error()) {
				time.Sleep(3 * time.Second)
				continue
			}
			if regexp.MustCompile(`(?i)not_found`).MatchString(err.Error()) {
				return 0, nil
			}
			common.Errorf("OSConnection.Delete error: %v", err)
			return 0, err
		}
		defer res.Body.Close()

		if res.IsError() {
			if res.StatusCode == 404 {
				return 0, nil
			}
			common.Errorf("OSConnection.Delete error: %s", res.String())
			if regexp.MustCompile(`(?i)(timeout|connection)`).MatchString(res.String()) {
				time.Sleep(3 * time.Second)
				continue
			}
			return 0, nil
		}

		var result map[string]interface{}
		if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
			return 0, err
		}

		if deleted, ok := result["deleted"].(float64); ok {
			return int(deleted), nil
		}

		return 0, nil
	}

	return 0, nil
}

// GetTotal returns the total number of hits
func (o *OSConnection) GetTotal(res interface{}) int {
	if result, ok := res.(map[string]interface{}); ok {
		if hits, ok := result["hits"].(map[string]interface{}); ok {
			if total, ok := hits["total"].(map[string]interface{}); ok {
				if value, ok := total["value"].(float64); ok {
					return int(value)
				}
			}
			if total, ok := hits["total"].(float64); ok {
				return int(total)
			}
		}
	}
	return 0
}

// GetChunkIDs returns the chunk IDs from search result
func (o *OSConnection) GetChunkIDs(res interface{}) []string {
	var ids []string
	if result, ok := res.(map[string]interface{}); ok {
		if hits, ok := result["hits"].(map[string]interface{}); ok {
			if hitsArray, ok := hits["hits"].([]interface{}); ok {
				for _, hit := range hitsArray {
					if hitMap, ok := hit.(map[string]interface{}); ok {
						if id, ok := hitMap["_id"].(string); ok {
							ids = append(ids, id)
						}
					}
				}
			}
		}
	}
	return ids
}

// GetFields returns specified fields from search result
func (o *OSConnection) GetFields(res interface{}, fields []string) map[string]map[string]interface{} {
	result := make(map[string]map[string]interface{})
	if len(fields) == 0 {
		return result
	}

	sources := o.getSource(res)
	for _, source := range sources {
		id, ok := source["id"].(string)
		if !ok {
			continue
		}

		m := make(map[string]interface{})
		for _, field := range fields {
			if v, ok := source[field]; ok && v != nil {
				m[field] = v
			}
		}

		if len(m) > 0 {
			result[id] = m
		}
	}

	return result
}

// GetHighlight returns highlight results
func (o *OSConnection) GetHighlight(res interface{}, keywords []string, fieldnm string) map[string][]string {
	result := make(map[string][]string)

	if resMap, ok := res.(map[string]interface{}); ok {
		if hits, ok := resMap["hits"].(map[string]interface{}); ok {
			if hitsArray, ok := hits["hits"].([]interface{}); ok {
				for _, hit := range hitsArray {
					if hitMap, ok := hit.(map[string]interface{}); ok {
						id, _ := hitMap["_id"].(string)
						if highlight, ok := hitMap["highlight"].(map[string]interface{}); ok {
							var texts []string
							for _, v := range highlight {
								if arr, ok := v.([]interface{}); ok {
									for _, t := range arr {
										if s, ok := t.(string); ok {
											texts = append(texts, s)
										}
									}
								}
							}
							if len(texts) > 0 {
								result[id] = texts
							}
						}
					}
				}
			}
		}
	}

	return result
}

// GetAggregation returns aggregation results
func (o *OSConnection) GetAggregation(res interface{}, fieldnm string) map[string]int64 {
	result := make(map[string]int64)
	aggField := "aggs_" + fieldnm

	if resMap, ok := res.(map[string]interface{}); ok {
		if aggs, ok := resMap["aggregations"].(map[string]interface{}); ok {
			if aggData, ok := aggs[aggField].(map[string]interface{}); ok {
				if buckets, ok := aggData["buckets"].([]interface{}); ok {
					for _, bucket := range buckets {
						if bucketMap, ok := bucket.(map[string]interface{}); ok {
							key := fmt.Sprintf("%v", bucketMap["key"])
							if count, ok := bucketMap["doc_count"].(float64); ok {
								result[key] = int64(count)
							}
						}
					}
				}
			}
		}
	}

	return result
}

// SQL executes an SQL query
func (o *OSConnection) SQL(sql string, fetchSize int, format string) (interface{}, error) {
	log.Printf("OSConnection.SQL get sql: %s", sql)

	// Clean up SQL
	sql = regexp.MustCompile("[ `]+").ReplaceAllString(sql, " ")
	sql = strings.ReplaceAll(sql, "%", "")

	// Replace text matching with MATCH
	re := regexp.MustCompile(` ([a-z_]+_l?tks)( like | ?= ?)'([^']+)'`)
	matches := re.FindAllStringSubmatch(sql, -1)

	for _, m := range matches {
		if len(m) >= 4 {
			fld := m[1]
			v := m[3]
			// Note: tokenize is not implemented here, would need rag_tokenizer
			matchStr := fmt.Sprintf(" MATCH(%s, '%s', 'operator=OR;minimum_should_match=30%%') ", fld, v)
			oldStr := fmt.Sprintf("%s%s'%s'", m[1], m[2], m[3])
			sql = strings.Replace(sql, oldStr, matchStr, 1)
		}
	}

	log.Printf("OSConnection.SQL to os: %s", sql)

	for i := 0; i < OSAttemptTime; i++ {
		sqlBody := map[string]interface{}{
			"query":      sql,
			"fetch_size": fetchSize,
		}
		bodyJSON, _ := json.Marshal(sqlBody)

		// Use raw HTTP request for SQL plugin
		req, _ := http.NewRequest("POST", "/_plugins/_sql?format="+format, bytes.NewReader(bodyJSON))
		req.Header.Set("Content-Type", "application/json")

		res, err := o.client.Perform(req)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "timeout") {
				log.Printf("OSConnection.SQL timeout")
				continue
			}
			log.Printf("OSConnection.SQL error: %v", err)
			return nil, err
		}
		defer res.Body.Close()

		var result interface{}
		if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
			return nil, err
		}

		return result, nil
	}

	log.Printf("OSConnection.SQL timeout for %d times", OSAttemptTime)
	return nil, nil
}

// Helper methods

func (o *OSConnection) getSource(res interface{}) []map[string]interface{} {
	var sources []map[string]interface{}

	if result, ok := res.(map[string]interface{}); ok {
		if hits, ok := result["hits"].(map[string]interface{}); ok {
			if hitsArray, ok := hits["hits"].([]interface{}); ok {
				for _, hit := range hitsArray {
					if hitMap, ok := hit.(map[string]interface{}); ok {
						if source, ok := hitMap["_source"].(map[string]interface{}); ok {
							source["id"] = hitMap["_id"]
							source["_score"] = hitMap["_score"]
							sources = append(sources, source)
						}
					}
				}
			}
		}
	}

	return sources
}

func (o *OSConnection) getDefaultMapping(vectorSize int) map[string]interface{} {
	if vectorSize <= 0 {
		vectorSize = 1024
	}

	return map[string]interface{}{
		"settings": map[string]interface{}{
			"index": map[string]interface{}{
				"number_of_shards":   1,
				"number_of_replicas": 0,
				"knn":                true,
			},
		},
		"mappings": map[string]interface{}{
			"properties": map[string]interface{}{
				"id":                  map[string]interface{}{"type": "keyword"},
				"kb_id":               map[string]interface{}{"type": "keyword"},
				"doc_id":              map[string]interface{}{"type": "keyword"},
				"docnm_kwd":           map[string]interface{}{"type": "keyword"},
				"title_tks":           map[string]interface{}{"type": "text"},
				"content_ltks":        map[string]interface{}{"type": "text"},
				"content_with_weight": map[string]interface{}{"type": "text"},
				"q_vec": map[string]interface{}{
					"type":      "knn_vector",
					"dimension": vectorSize,
					"method": map[string]interface{}{
						"name":       "hnsw",
						"space_type": "cosinesimil",
						"engine":     "nmslib",
					},
				},
				"important_kwd":        map[string]interface{}{"type": "keyword"},
				"position_int":         map[string]interface{}{"type": "integer"},
				"available_int":        map[string]interface{}{"type": "integer"},
				"create_time":          map[string]interface{}{"type": "date"},
				"create_timestamp_flt": map[string]interface{}{"type": "float"},
			},
		},
	}
}

// GetClient returns the underlying client
func (o *OSConnection) GetClient() *opensearch.Client {
	return o.client
}

// Close closes the connection
func (o *OSConnection) Close() {
	// OpenSearch Go client doesn't need explicit close
}

// Helper function
func boolPtr(b bool) *bool {
	return &b
}
