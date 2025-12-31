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

package common

import (
	"os"
	"path/filepath"
	"sync"

	"gopkg.in/yaml.v3"
)

// ServiceConfig represents the complete service configuration
type ServiceConfig struct {
	Ragflow      RagflowConfig      `yaml:"ragflow"`
	Admin        AdminConfig        `yaml:"admin"`
	MySQL        MySQLConfig        `yaml:"mysql"`
	Minio        MinioConfig        `yaml:"minio"`
	ES           ESConfig           `yaml:"es"`
	OS           OSConfig           `yaml:"os"`
	Infinity     InfinityConfig     `yaml:"infinity"`
	OceanBase    OceanBaseConfig    `yaml:"oceanbase"`
	Redis        RedisConfig        `yaml:"redis"`
	TaskExecutor TaskExecutorConfig `yaml:"task_executor"`
	UserLLM      UserLLMConfig      `yaml:"user_default_llm"`
	Log          LogConfig          `yaml:"log"`
}

// RagflowConfig represents ragflow server configuration
type RagflowConfig struct {
	Host     string `yaml:"host"`
	HTTPPort int    `yaml:"http_port"`
}

// AdminConfig represents admin server configuration
type AdminConfig struct {
	Host     string `yaml:"host"`
	HTTPPort int    `yaml:"http_port"`
}

// MySQLConfig represents MySQL database configuration
type MySQLConfig struct {
	Name             string `yaml:"name"`
	User             string `yaml:"user"`
	Password         string `yaml:"password"`
	Host             string `yaml:"host"`
	Port             int    `yaml:"port"`
	MaxConnections   int    `yaml:"max_connections"`
	StaleTimeout     int    `yaml:"stale_timeout"`
	MaxAllowedPacket int64  `yaml:"max_allowed_packet"`
}

// MinioConfig represents MinIO configuration
type MinioConfig struct {
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	Host     string `yaml:"host"`
}

// ESConfig represents Elasticsearch configuration
type ESConfig struct {
	Hosts    string `yaml:"hosts"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

// OSConfig represents OpenSearch configuration
type OSConfig struct {
	Hosts    string `yaml:"hosts"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
}

// InfinityConfig represents Infinity configuration
type InfinityConfig struct {
	URI    string `yaml:"uri"`
	DBName string `yaml:"db_name"`
}

// OceanBaseConfig represents OceanBase configuration
type OceanBaseConfig struct {
	Scheme string                 `yaml:"scheme"`
	Config OceanBaseConfigDetails `yaml:"config"`
}

// OceanBaseConfigDetails represents OceanBase connection details
type OceanBaseConfigDetails struct {
	DBName   string `yaml:"db_name"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
}

// RedisConfig represents Redis configuration
type RedisConfig struct {
	DB       int    `yaml:"db"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	Host     string `yaml:"host"`
	Port     int    `yaml:"port"`
}

// TaskExecutorConfig represents task executor configuration
type TaskExecutorConfig struct {
	MessageQueueType string `yaml:"message_queue_type"`
}

// LogConfig represents logging configuration
type LogConfig struct {
	Level       string   `yaml:"level"`        // debug, info, warn, error
	Mode        string   `yaml:"mode"`         // development, production
	Encoding    string   `yaml:"encoding"`     // console, json
	OutputPaths []string `yaml:"output_paths"` // stdout, stderr, /path/to/file.log
	MaxSize     int      `yaml:"max_size"`     // max size in MB before rotation
	MaxBackups  int      `yaml:"max_backups"`  // max number of old log files to keep
	MaxAge      int      `yaml:"max_age"`      // max days to retain old log files
	Compress    bool     `yaml:"compress"`     // compress rotated log files
}

// UserLLMConfig represents default LLM configuration
type UserLLMConfig struct {
	Factory       string           `yaml:"factory"`
	APIKey        string           `yaml:"api_key"`
	BaseURL       string           `yaml:"base_url"`
	DefaultModels DefaultLLMModels `yaml:"default_models"`
}

// DefaultLLMModels represents default LLM models configuration
type DefaultLLMModels struct {
	ChatModel       LLMModelConfig `yaml:"chat_model"`
	EmbeddingModel  LLMModelConfig `yaml:"embedding_model"`
	RerankModel     string         `yaml:"rerank_model"`
	ASRModel        LLMModelConfig `yaml:"asr_model"`
	Image2TextModel string         `yaml:"image2text_model"`
}

// LLMModelConfig represents a single LLM model configuration
type LLMModelConfig struct {
	Name    string `yaml:"name"`
	Model   string `yaml:"model"`
	Factory string `yaml:"factory"`
	APIKey  string `yaml:"api_key"`
	BaseURL string `yaml:"base_url"`
}

var (
	configs       map[string]interface{}
	serviceConfig *ServiceConfig
	configsOnce   sync.Once
	configMu      sync.RWMutex
)

// LoadYAMLConf loads a YAML configuration file
func LoadYAMLConf(confPath string) (map[string]interface{}, error) {
	if !filepath.IsAbs(confPath) {
		confPath = filepath.Join(GetProjectBaseDirectory(), confPath)
	}

	data, err := os.ReadFile(confPath)
	if err != nil {
		return nil, err
	}

	var config map[string]interface{}
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, err
	}

	return config, nil
}

// RewriteYAMLConf writes configuration to a YAML file
func RewriteYAMLConf(confPath string, config map[string]interface{}) error {
	if !filepath.IsAbs(confPath) {
		confPath = filepath.Join(GetProjectBaseDirectory(), confPath)
	}

	data, err := yaml.Marshal(config)
	if err != nil {
		return err
	}

	return os.WriteFile(confPath, data, 0644)
}

// ConfRealpath returns the real path of a configuration file
func ConfRealpath(confName string) string {
	confPath := filepath.Join("conf", confName)
	return filepath.Join(GetProjectBaseDirectory(), confPath)
}

// ReadConfig reads configuration from YAML files
func ReadConfig(confName string) (map[string]interface{}, error) {
	if confName == "" {
		confName = ServiceConf
	}

	localConfig := make(map[string]interface{})
	localPath := ConfRealpath("local." + confName)

	// Load local config file if exists
	if FileExists(localPath) {
		var err error
		localConfig, err = LoadYAMLConf(localPath)
		if err != nil {
			return nil, err
		}
	}

	// Load global config
	globalConfigPath := ConfRealpath(confName)
	globalConfig, err := LoadYAMLConf(globalConfigPath)
	if err != nil {
		return nil, err
	}

	// Merge local config into global config
	for k, v := range localConfig {
		globalConfig[k] = v
	}

	return globalConfig, nil
}

// InitConfigs initializes the global configuration
func InitConfigs() error {
	var err error
	configsOnce.Do(func() {
		configs, err = ReadConfig(ServiceConf)
		if err != nil {
			Warnf("Failed to read config: %v", err)
			return
		}
		// Also load typed config
		serviceConfig, err = LoadServiceConfig()
		if err != nil {
			Warnf("Failed to load typed config: %v", err)
		}
	})
	return err
}

// LoadServiceConfig loads the typed service configuration
func LoadServiceConfig() (*ServiceConfig, error) {
	confPath := ConfRealpath(ServiceConf)
	data, err := os.ReadFile(confPath)
	if err != nil {
		return nil, err
	}

	var config ServiceConfig
	if err := yaml.Unmarshal(data, &config); err != nil {
		return nil, err
	}

	return &config, nil
}

// GetServiceConfig returns the typed service configuration
func GetServiceConfig() *ServiceConfig {
	configMu.RLock()
	defer configMu.RUnlock()
	return serviceConfig
}

// GetMySQLConfig returns MySQL configuration
func GetMySQLConfig() *MySQLConfig {
	if cfg := GetServiceConfig(); cfg != nil {
		return &cfg.MySQL
	}
	return nil
}

// GetRedisConfig returns Redis configuration
func GetRedisConfig() *RedisConfig {
	if cfg := GetServiceConfig(); cfg != nil {
		return &cfg.Redis
	}
	return nil
}

// GetMinioConfig returns MinIO configuration
func GetMinioConfig() *MinioConfig {
	if cfg := GetServiceConfig(); cfg != nil {
		return &cfg.Minio
	}
	return nil
}

// GetESConfig returns Elasticsearch configuration
func GetESConfig() *ESConfig {
	if cfg := GetServiceConfig(); cfg != nil {
		return &cfg.ES
	}
	return nil
}

// GetOSConfig returns OpenSearch configuration
func GetOSConfig() *OSConfig {
	if cfg := GetServiceConfig(); cfg != nil {
		return &cfg.OS
	}
	return nil
}

// GetLogConfig returns Log configuration
func GetLogConfig() *LogConfig {
	if cfg := GetServiceConfig(); cfg != nil {
		return &cfg.Log
	}
	return nil
}

// GetConfigs returns the global configuration
func GetConfigs() map[string]interface{} {
	configMu.RLock()
	defer configMu.RUnlock()
	return configs
}

// GetBaseConfig gets a configuration value by key
func GetBaseConfig(key string, defaultVal interface{}) interface{} {
	if key == "" {
		return nil
	}

	configMu.RLock()
	defer configMu.RUnlock()

	if configs == nil {
		// Try environment variable as fallback
		if envVal := os.Getenv(key); envVal != "" {
			return envVal
		}
		return defaultVal
	}

	if val, ok := configs[key]; ok {
		return val
	}

	// Try environment variable as fallback
	if envVal := os.Getenv(key); envVal != "" {
		return envVal
	}

	return defaultVal
}

// GetBaseConfigString gets a string configuration value
func GetBaseConfigString(key string, defaultVal string) string {
	val := GetBaseConfig(key, defaultVal)
	if s, ok := val.(string); ok {
		return s
	}
	return defaultVal
}

// GetBaseConfigInt gets an integer configuration value
func GetBaseConfigInt(key string, defaultVal int) int {
	val := GetBaseConfig(key, defaultVal)
	switch v := val.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return defaultVal
}

// GetBaseConfigBool gets a boolean configuration value
func GetBaseConfigBool(key string, defaultVal bool) bool {
	val := GetBaseConfig(key, defaultVal)
	if b, ok := val.(bool); ok {
		return b
	}
	return defaultVal
}

// GetBaseConfigMap gets a map configuration value
func GetBaseConfigMap(key string) map[string]interface{} {
	val := GetBaseConfig(key, nil)
	if m, ok := val.(map[string]interface{}); ok {
		return m
	}
	return make(map[string]interface{})
}

// DecryptDatabaseConfig decrypts database configuration
func DecryptDatabaseConfig(name string) map[string]interface{} {
	database := GetBaseConfigMap(name)
	// Password decryption would be implemented here if needed
	return database
}

// UpdateConfig updates a configuration value
func UpdateConfig(key string, value interface{}, confName string) error {
	if confName == "" {
		confName = ServiceConf
	}

	confPath := ConfRealpath(confName)

	configMu.Lock()
	defer configMu.Unlock()

	config, err := LoadYAMLConf(confPath)
	if err != nil {
		config = make(map[string]interface{})
	}

	config[key] = value
	return RewriteYAMLConf(confPath, config)
}
