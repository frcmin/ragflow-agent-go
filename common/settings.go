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
	"crypto/rand"
	"encoding/hex"
	"os"
	"strconv"
	"sync"
)

// Global settings variables
var (
	settingsOnce   sync.Once
	settingsMu     sync.RWMutex
	SYSMEMERYSPACE = "sys_memory_space"
	// LLM settings
	LLM                 interface{}
	LLMFactory          string
	LLMBaseURL          string
	ChatMDL             string
	EmbeddingMDL        string
	RerankMDL           string
	ASRMDL              string
	Image2TextMDL       string
	APIKey              string
	Parsers             string
	HostIP              string
	HostPort            int
	SecretKey           string
	FactoryLLMInfos     []interface{}
	AllowedLLMFactories []string

	// Database settings
	DatabaseType = "mysql"
	Database     map[string]interface{}

	// Authentication settings
	AuthenticationConf   map[string]interface{}
	ClientAuthentication bool
	HTTPAppKey           string
	GithubOAuth          map[string]interface{}
	FeishuOAuth          map[string]interface{}
	OAuthConfig          map[string]interface{}

	// Doc engine settings
	DocEngine         string
	DocEngineInfinity bool

	// Storage settings
	StorageImplType = "MINIO"
	StorageImpl     StorageInterface

	// Doc settings
	DOCMaximumSize     int64 = 128 * 1024 * 1024
	DOCBulkSize        int   = 4
	EmbeddingBatchSize int   = 16
	ParallelDevices    int   = 0

	// SMTP settings
	SMTPConf          map[string]interface{}
	MailServer        string
	MailPort          int
	MailUseSSL        bool = true
	MailUseTLS        bool
	MailUsername      string
	MailPassword      string
	MailDefaultSender [2]string
	MailFrontendURL   string

	// Sandbox settings
	SandboxHost     string
	StrongTestCount int = 8

	// Registration settings
	RegisterEnabled int = 1

	// Config maps for various services
	ES       = make(map[string]interface{})
	INFINITY = make(map[string]interface{})
	AZURE    = make(map[string]interface{})
	S3       = make(map[string]interface{})
	MINIO    = make(map[string]interface{})
	OB       = make(map[string]interface{})
	OSS      = make(map[string]interface{})
	OS       = make(map[string]interface{})
	GCS      = make(map[string]interface{})
)

// StorageInterface defines the interface for storage backends
type StorageInterface interface {
	Get(key string) ([]byte, error)
	Put(key string, data []byte) error
	Delete(key string) error
	Exists(key string) (bool, error)
	List(prefix string) ([]string, error)
}

// GetSVRQueueName returns the queue name with priority
func GetSVRQueueName(priority int) string {
	if priority == 0 {
		return SVRQueueName
	}
	return SVRQueueName + "_" + strconv.Itoa(priority)
}

// GetSVRQueueNames returns all queue names
func GetSVRQueueNames() []string {
	return []string{GetSVRQueueName(1), GetSVRQueueName(0)}
}

// getOrCreateSecretKey gets or creates a secret key
func getOrCreateSecretKey() string {
	// Check environment variable
	secretKey := os.Getenv("RAGFLOW_SECRET_KEY")
	if len(secretKey) >= 32 {
		return secretKey
	}

	// Check configured key
	configuredKey := GetBaseConfigString("secret_key", "")
	if len(configuredKey) >= 32 {
		return configuredKey
	}

	// Generate new key
	key := make([]byte, 32)
	rand.Read(key)
	return hex.EncodeToString(key)
}

// InitSettings initializes all settings
func InitSettings() error {
	var err error
	settingsOnce.Do(func() {
		err = initSettingsInternal()
	})
	return err
}

func initSettingsInternal() error {
	settingsMu.Lock()
	defer settingsMu.Unlock()

	// Database settings
	DatabaseType = getEnvOrDefault("DB_TYPE", "mysql")
	Database = DecryptDatabaseConfig(DatabaseType)

	// LLM settings
	llmSettings := GetBaseConfigMap("user_default_llm")
	llmDefaultModels := make(map[string]interface{})
	if models, ok := llmSettings["default_models"].(map[string]interface{}); ok {
		llmDefaultModels = models
	}

	LLMFactory = getMapStringValue(llmSettings, "factory", "")
	LLMBaseURL = getMapStringValue(llmSettings, "base_url", "")
	APIKey = getMapStringValue(llmSettings, "api_key", "")

	if factories, ok := llmSettings["allowed_factories"].([]string); ok {
		AllowedLLMFactories = factories
	}

	// Parse model configurations
	chatEntry := parseModelEntry(llmDefaultModels["chat_model"])
	embeddingEntry := parseModelEntry(llmDefaultModels["embedding_model"])
	rerankEntry := parseModelEntry(llmDefaultModels["rerank_model"])
	asrEntry := parseModelEntry(llmDefaultModels["asr_model"])
	image2textEntry := parseModelEntry(llmDefaultModels["image2text_model"])

	chatCfg := resolvePerModelConfig(chatEntry, LLMFactory, APIKey, LLMBaseURL)
	embeddingCfg := resolvePerModelConfig(embeddingEntry, LLMFactory, APIKey, LLMBaseURL)
	rerankCfg := resolvePerModelConfig(rerankEntry, LLMFactory, APIKey, LLMBaseURL)
	asrCfg := resolvePerModelConfig(asrEntry, LLMFactory, APIKey, LLMBaseURL)
	image2textCfg := resolvePerModelConfig(image2textEntry, LLMFactory, APIKey, LLMBaseURL)

	ChatMDL = getMapStringValue(chatCfg, "model", "")
	EmbeddingMDL = getMapStringValue(embeddingCfg, "model", "")
	RerankMDL = getMapStringValue(rerankCfg, "model", "")
	ASRMDL = getMapStringValue(asrCfg, "model", "")
	Image2TextMDL = getMapStringValue(image2textCfg, "model", "")

	// Parsers
	Parsers = getMapStringValue(llmSettings, "parsers",
		"naive:General,qa:Q&A,resume:Resume,manual:Manual,table:Table,paper:Paper,book:Book,laws:Laws,presentation:Presentation,picture:Picture,one:One,audio:Audio,email:Email,tag:Tag")

	// Host settings
	ragflowSettings := GetBaseConfigMap(RAGFlowServiceName)
	HostIP = getMapStringValue(ragflowSettings, "host", "127.0.0.1")
	if port, ok := ragflowSettings["http_port"].(int); ok {
		HostPort = port
	}

	// Secret key
	SecretKey = getOrCreateSecretKey()

	// Register enabled
	if val := os.Getenv("REGISTER_ENABLED"); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			RegisterEnabled = i
		}
	}

	// Authentication
	authConf := GetBaseConfigMap("authentication")
	if client, ok := authConf["client"].(map[string]interface{}); ok {
		if sw, ok := client["switch"].(bool); ok {
			ClientAuthentication = sw
		}
		HTTPAppKey = getMapStringValue(client, "http_app_key", "")
	}

	// OAuth
	oauthConf := GetBaseConfigMap("oauth")
	if github, ok := oauthConf["github"].(map[string]interface{}); ok {
		GithubOAuth = github
	}
	if feishu, ok := oauthConf["feishu"].(map[string]interface{}); ok {
		FeishuOAuth = feishu
	}
	OAuthConfig = oauthConf

	// Doc engine
	DocEngine = getEnvOrDefault("DOC_ENGINE", "opensearch")
	DocEngineInfinity = (DocEngine == "infinity")

	// Storage settings
	StorageImplType = getEnvOrDefault("STORAGE_IMPL", "MINIO")

	switch StorageImplType {
	case "AZURE_SPN", "AZURE_SAS":
		AZURE = GetBaseConfigMap("azure")
	case "AWS_S3":
		S3 = GetBaseConfigMap("s3")
	case "MINIO":
		MINIO = DecryptDatabaseConfig("minio")
	case "OSS":
		OSS = GetBaseConfigMap("oss")
	case "GCS":
		GCS = GetBaseConfigMap("gcs")
	}

	// Doc engine config
	switch DocEngine {
	case "elasticsearch":
		ES = GetBaseConfigMap("es")
	case "infinity":
		INFINITY = GetBaseConfigMap("infinity")
		if INFINITY == nil {
			INFINITY = map[string]interface{}{"uri": "infinity:23817"}
		}
	case "opensearch":
		OS = GetBaseConfigMap("os")
	case "oceanbase":
		OB = GetBaseConfigMap("oceanbase")
	}

	// Sandbox settings
	if os.Getenv("SANDBOX_ENABLED") == "1" {
		SandboxHost = getEnvOrDefault("SANDBOX_HOST", "sandbox-executor-manager")
	}

	// SMTP settings
	SMTPConf = GetBaseConfigMap("smtp")
	MailServer = getMapStringValue(SMTPConf, "mail_server", "")
	if port, ok := SMTPConf["mail_port"].(int); ok {
		MailPort = port
	}
	if ssl, ok := SMTPConf["mail_use_ssl"].(bool); ok {
		MailUseSSL = ssl
	}
	if tls, ok := SMTPConf["mail_use_tls"].(bool); ok {
		MailUseTLS = tls
	}
	MailUsername = getMapStringValue(SMTPConf, "mail_username", "")
	MailPassword = getMapStringValue(SMTPConf, "mail_password", "")
	MailFrontendURL = getMapStringValue(SMTPConf, "mail_frontend_url", "")

	// Doc settings
	if val := os.Getenv("MAX_CONTENT_LENGTH"); val != "" {
		if i, err := strconv.ParseInt(val, 10, 64); err == nil {
			DOCMaximumSize = i
		}
	}
	if val := os.Getenv("DOC_BULK_SIZE"); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			DOCBulkSize = i
		}
	}
	if val := os.Getenv("EMBEDDING_BATCH_SIZE"); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			EmbeddingBatchSize = i
		}
	}
	if val := os.Getenv("STRONG_TEST_COUNT"); val != "" {
		if i, err := strconv.Atoi(val); err == nil {
			StrongTestCount = i
		}
	}

	return nil
}

// Helper functions

func getEnvOrDefault(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}

func getMapStringValue(m map[string]interface{}, key, defaultVal string) string {
	if m == nil {
		return defaultVal
	}
	if val, ok := m[key].(string); ok {
		return val
	}
	return defaultVal
}

func parseModelEntry(entry interface{}) map[string]interface{} {
	result := map[string]interface{}{
		"name":     "",
		"factory":  nil,
		"api_key":  nil,
		"base_url": nil,
	}

	switch v := entry.(type) {
	case string:
		result["name"] = v
	case map[string]interface{}:
		if name, ok := v["name"].(string); ok {
			result["name"] = name
		} else if name, ok := v["model"].(string); ok {
			result["name"] = name
		}
		result["factory"] = v["factory"]
		result["api_key"] = v["api_key"]
		result["base_url"] = v["base_url"]
	}

	return result
}

func resolvePerModelConfig(entryDict map[string]interface{}, backupFactory, backupAPIKey, backupBaseURL string) map[string]interface{} {
	name := ""
	if n, ok := entryDict["name"].(string); ok {
		name = n
	}

	mFactory := ""
	if f, ok := entryDict["factory"].(string); ok && f != "" {
		mFactory = f
	} else {
		mFactory = backupFactory
	}

	mAPIKey := ""
	if k, ok := entryDict["api_key"].(string); ok && k != "" {
		mAPIKey = k
	} else {
		mAPIKey = backupAPIKey
	}

	mBaseURL := ""
	if u, ok := entryDict["base_url"].(string); ok && u != "" {
		mBaseURL = u
	} else {
		mBaseURL = backupBaseURL
	}

	// Append factory to name if not present
	if name != "" && mFactory != "" && !containsChar(name, '@') {
		name = name + "@" + mFactory
	}

	return map[string]interface{}{
		"model":    name,
		"factory":  mFactory,
		"api_key":  mAPIKey,
		"base_url": mBaseURL,
	}
}

func containsChar(s string, c rune) bool {
	for _, r := range s {
		if r == c {
			return true
		}
	}
	return false
}
