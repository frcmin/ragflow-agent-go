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

package db

import (
	"database/sql/driver"
	"encoding/json"
	"time"
)

// JSONField represents a JSON column in the database
type JSONField map[string]interface{}

// Value implements driver.Valuer
func (j JSONField) Value() (driver.Value, error) {
	if j == nil {
		return "{}", nil
	}
	return json.Marshal(j)
}

// Scan implements sql.Scanner
func (j *JSONField) Scan(value interface{}) error {
	if value == nil {
		*j = make(map[string]interface{})
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		bytes = []byte(value.(string))
	}
	return json.Unmarshal(bytes, j)
}

// ListField represents a JSON array column
type ListField []interface{}

// Value implements driver.Valuer
func (l ListField) Value() (driver.Value, error) {
	if l == nil {
		return "[]", nil
	}
	return json.Marshal(l)
}

// Scan implements sql.Scanner
func (l *ListField) Scan(value interface{}) error {
	if value == nil {
		*l = make([]interface{}, 0)
		return nil
	}
	bytes, ok := value.([]byte)
	if !ok {
		bytes = []byte(value.(string))
	}
	return json.Unmarshal(bytes, l)
}

// BaseModel provides common fields for all models
type BaseModel struct {
	CreateTime int64      `json:"create_time" gorm:"column:create_time;index"`
	CreateDate *time.Time `json:"create_date" gorm:"column:create_date;index"`
	UpdateTime int64      `json:"update_time" gorm:"column:update_time;index"`
	UpdateDate *time.Time `json:"update_date" gorm:"column:update_date;index"`
}

// DataBaseModel extends BaseModel with description
type DataBaseModel struct {
	BaseModel
	Description string `json:"description" gorm:"column:description;type:text"`
}

// User represents a user in the system
type User struct {
	DataBaseModel
	ID              string     `json:"id" gorm:"column:id;primaryKey;size:32"`
	AccessToken     string     `json:"access_token" gorm:"column:access_token;size:255;index"`
	Nickname        string     `json:"nickname" gorm:"column:nickname;size:100;not null;index"`
	Password        string     `json:"password" gorm:"column:password;size:255;index"`
	Email           string     `json:"email" gorm:"column:email;size:255;not null;index"`
	Avatar          string     `json:"avatar" gorm:"column:avatar;type:text"`
	Language        string     `json:"language" gorm:"column:language;size:32;default:English;index"`
	ColorSchema     string     `json:"color_schema" gorm:"column:color_schema;size:32;default:Bright;index"`
	Timezone        string     `json:"timezone" gorm:"column:timezone;size:64;index"`
	LastLoginTime   *time.Time `json:"last_login_time" gorm:"column:last_login_time;index"`
	IsAuthenticated string     `json:"is_authenticated" gorm:"column:is_authenticated;size:1;not null;default:1;index"`
	IsActive        string     `json:"is_active" gorm:"column:is_active;size:1;not null;default:1;index"`
	IsAnonymous     string     `json:"is_anonymous" gorm:"column:is_anonymous;size:1;not null;default:0;index"`
	LoginChannel    string     `json:"login_channel" gorm:"column:login_channel;index"`
	Status          string     `json:"status" gorm:"column:status;size:1;default:1;index"`
	IsSuperuser     bool       `json:"is_superuser" gorm:"column:is_superuser;default:false;index"`
}

// TableName returns the table name for User
func (User) TableName() string {
	return "user"
}

// Tenant represents a tenant in the system
type Tenant struct {
	DataBaseModel
	ID        string `json:"id" gorm:"column:id;primaryKey;size:32"`
	Name      string `json:"name" gorm:"column:name;size:100;index"`
	PublicKey string `json:"public_key" gorm:"column:public_key;size:255;index"`
	LLMID     string `json:"llm_id" gorm:"column:llm_id;size:128;not null;index"`
	EmbdID    string `json:"embd_id" gorm:"column:embd_id;size:128;not null;index"`
	ASRID     string `json:"asr_id" gorm:"column:asr_id;size:128;not null;index"`
	Img2TxtID string `json:"img2txt_id" gorm:"column:img2txt_id;size:128;not null;index"`
	RerankID  string `json:"rerank_id" gorm:"column:rerank_id;size:128;not null;index"`
	TTSID     string `json:"tts_id" gorm:"column:tts_id;size:256;index"`
	ParserIDs string `json:"parser_ids" gorm:"column:parser_ids;size:256;not null;index"`
	Credit    int    `json:"credit" gorm:"column:credit;default:512;index"`
	Status    string `json:"status" gorm:"column:status;size:1;default:1;index"`
}

// TableName returns the table name for Tenant
func (Tenant) TableName() string {
	return "tenant"
}

// UserTenant represents user-tenant relationship
type UserTenant struct {
	DataBaseModel
	ID        string `json:"id" gorm:"column:id;primaryKey;size:32"`
	UserID    string `json:"user_id" gorm:"column:user_id;size:32;not null;index"`
	TenantID  string `json:"tenant_id" gorm:"column:tenant_id;size:32;not null;index"`
	Role      string `json:"role" gorm:"column:role;size:32;not null;index"`
	InvitedBy string `json:"invited_by" gorm:"column:invited_by;size:32;not null;index"`
	Status    string `json:"status" gorm:"column:status;size:1;default:1;index"`
}

// TableName returns the table name for UserTenant
func (UserTenant) TableName() string {
	return "user_tenant"
}

// InvitationCode represents an invitation code
type InvitationCode struct {
	DataBaseModel
	ID        string     `json:"id" gorm:"column:id;primaryKey;size:32"`
	Code      string     `json:"code" gorm:"column:code;size:32;not null;index"`
	VisitTime *time.Time `json:"visit_time" gorm:"column:visit_time;index"`
	UserID    string     `json:"user_id" gorm:"column:user_id;size:32;index"`
	TenantID  string     `json:"tenant_id" gorm:"column:tenant_id;size:32;index"`
	Status    string     `json:"status" gorm:"column:status;size:1;default:1;index"`
}

// TableName returns the table name for InvitationCode
func (InvitationCode) TableName() string {
	return "invitation_code"
}

// LLMFactories represents LLM factory configurations
type LLMFactories struct {
	DataBaseModel
	Name   string `json:"name" gorm:"column:name;primaryKey;size:128;not null"`
	Logo   string `json:"logo" gorm:"column:logo;type:text"`
	Tags   string `json:"tags" gorm:"column:tags;size:255;not null;index"`
	Rank   int    `json:"rank" gorm:"column:rank;default:0"`
	Status string `json:"status" gorm:"column:status;size:1;default:1;index"`
}

// TableName returns the table name for LLMFactories
func (LLMFactories) TableName() string {
	return "llm_factories"
}

// LLM represents an LLM model definition
type LLM struct {
	DataBaseModel
	LLMName   string `json:"llm_name" gorm:"column:llm_name;size:128;not null;index;primaryKey"`
	ModelType string `json:"model_type" gorm:"column:model_type;size:128;not null;index"`
	FID       string `json:"fid" gorm:"column:fid;size:128;not null;index;primaryKey"`
	MaxTokens int    `json:"max_tokens" gorm:"column:max_tokens;default:0"`
	Tags      string `json:"tags" gorm:"column:tags;size:255;not null;index"`
	IsTools   bool   `json:"is_tools" gorm:"column:is_tools;not null;default:false"`
	Status    string `json:"status" gorm:"column:status;size:1;default:1;index"`
}

// TableName returns the table name for LLM
func (LLM) TableName() string {
	return "llm"
}

// TenantLLM represents tenant LLM configuration
type TenantLLM struct {
	DataBaseModel
	TenantID   string `json:"tenant_id" gorm:"column:tenant_id;size:32;not null;index;primaryKey"`
	LLMFactory string `json:"llm_factory" gorm:"column:llm_factory;size:128;not null;index;primaryKey"`
	ModelType  string `json:"model_type" gorm:"column:model_type;size:128;index"`
	LLMName    string `json:"llm_name" gorm:"column:llm_name;size:128;default:'';index;primaryKey"`
	APIKey     string `json:"api_key" gorm:"column:api_key;type:text"`
	APIBase    string `json:"api_base" gorm:"column:api_base;size:255"`
	MaxTokens  int    `json:"max_tokens" gorm:"column:max_tokens;default:8192;index"`
	UsedTokens int    `json:"used_tokens" gorm:"column:used_tokens;default:0;index"`
	Status     string `json:"status" gorm:"column:status;size:1;not null;default:1;index"`
}

// TableName returns the table name for TenantLLM
func (TenantLLM) TableName() string {
	return "tenant_llm"
}

// TenantLangfuse represents Langfuse configuration for a tenant
type TenantLangfuse struct {
	DataBaseModel
	TenantID  string `json:"tenant_id" gorm:"column:tenant_id;primaryKey;size:32;not null"`
	SecretKey string `json:"secret_key" gorm:"column:secret_key;size:2048;not null;index"`
	PublicKey string `json:"public_key" gorm:"column:public_key;size:2048;not null;index"`
	Host      string `json:"host" gorm:"column:host;size:128;not null;index"`
}

// TableName returns the table name for TenantLangfuse
func (TenantLangfuse) TableName() string {
	return "tenant_langfuse"
}

// Knowledgebase represents a knowledge base
type Knowledgebase struct {
	DataBaseModel
	ID                     string     `json:"id" gorm:"column:id;primaryKey;size:32"`
	Avatar                 string     `json:"avatar" gorm:"column:avatar;type:text"`
	TenantID               string     `json:"tenant_id" gorm:"column:tenant_id;size:32;not null;index"`
	Name                   string     `json:"name" gorm:"column:name;size:128;not null;index"`
	Language               string     `json:"language" gorm:"column:language;size:32;default:English;index"`
	EmbdID                 string     `json:"embd_id" gorm:"column:embd_id;size:128;not null;index"`
	Permission             string     `json:"permission" gorm:"column:permission;size:16;not null;default:me;index"`
	CreatedBy              string     `json:"created_by" gorm:"column:created_by;size:32;not null;index"`
	DocNum                 int        `json:"doc_num" gorm:"column:doc_num;default:0;index"`
	TokenNum               int        `json:"token_num" gorm:"column:token_num;default:0;index"`
	ChunkNum               int        `json:"chunk_num" gorm:"column:chunk_num;default:0;index"`
	SimilarityThreshold    float64    `json:"similarity_threshold" gorm:"column:similarity_threshold;default:0.2;index"`
	VectorSimilarityWeight float64    `json:"vector_similarity_weight" gorm:"column:vector_similarity_weight;default:0.3;index"`
	ParserID               string     `json:"parser_id" gorm:"column:parser_id;size:32;not null;default:naive;index"`
	PipelineID             string     `json:"pipeline_id" gorm:"column:pipeline_id;size:32;index"`
	ParserConfig           JSONField  `json:"parser_config" gorm:"column:parser_config;type:text"`
	Pagerank               int        `json:"pagerank" gorm:"column:pagerank;default:0"`
	GraphRAGTaskID         string     `json:"graphrag_task_id" gorm:"column:graphrag_task_id;size:32;index"`
	GraphRAGTaskFinishAt   *time.Time `json:"graphrag_task_finish_at" gorm:"column:graphrag_task_finish_at"`
	RaptorTaskID           string     `json:"raptor_task_id" gorm:"column:raptor_task_id;size:32;index"`
	RaptorTaskFinishAt     *time.Time `json:"raptor_task_finish_at" gorm:"column:raptor_task_finish_at"`
	MindmapTaskID          string     `json:"mindmap_task_id" gorm:"column:mindmap_task_id;size:32;index"`
	MindmapTaskFinishAt    *time.Time `json:"mindmap_task_finish_at" gorm:"column:mindmap_task_finish_at"`
	Status                 string     `json:"status" gorm:"column:status;size:1;default:1;index"`
}

// TableName returns the table name for Knowledgebase
func (Knowledgebase) TableName() string {
	return "knowledgebase"
}

// Document represents a document in a knowledge base
type Document struct {
	DataBaseModel
	ID              string     `json:"id" gorm:"column:id;primaryKey;size:32"`
	Thumbnail       string     `json:"thumbnail" gorm:"column:thumbnail;type:text"`
	KBID            string     `json:"kb_id" gorm:"column:kb_id;size:256;not null;index"`
	ParserID        string     `json:"parser_id" gorm:"column:parser_id;size:32;not null;index"`
	PipelineID      string     `json:"pipeline_id" gorm:"column:pipeline_id;size:32;index"`
	ParserConfig    JSONField  `json:"parser_config" gorm:"column:parser_config;type:text"`
	SourceType      string     `json:"source_type" gorm:"column:source_type;size:128;not null;default:local;index"`
	Type            string     `json:"type" gorm:"column:type;size:32;not null;index"`
	CreatedBy       string     `json:"created_by" gorm:"column:created_by;size:32;not null;index"`
	Name            string     `json:"name" gorm:"column:name;size:255;index"`
	Location        string     `json:"location" gorm:"column:location;size:255;index"`
	Size            int        `json:"size" gorm:"column:size;default:0;index"`
	TokenNum        int        `json:"token_num" gorm:"column:token_num;default:0;index"`
	ChunkNum        int        `json:"chunk_num" gorm:"column:chunk_num;default:0;index"`
	Progress        float64    `json:"progress" gorm:"column:progress;default:0;index"`
	ProgressMsg     string     `json:"progress_msg" gorm:"column:progress_msg;type:text;default:''"`
	ProcessBeginAt  *time.Time `json:"process_begin_at" gorm:"column:process_begin_at;index"`
	ProcessDuration float64    `json:"process_duration" gorm:"column:process_duration;default:0"`
	MetaFields      JSONField  `json:"meta_fields" gorm:"column:meta_fields;type:text"`
	Suffix          string     `json:"suffix" gorm:"column:suffix;size:32;not null;index"`
	Run             string     `json:"run" gorm:"column:run;size:1;default:0;index"`
	Status          string     `json:"status" gorm:"column:status;size:1;default:1;index"`
}

// TableName returns the table name for Document
func (Document) TableName() string {
	return "document"
}

// File represents a file in the system
type File struct {
	DataBaseModel
	ID         string `json:"id" gorm:"column:id;primaryKey;size:32"`
	ParentID   string `json:"parent_id" gorm:"column:parent_id;size:32;not null;index"`
	TenantID   string `json:"tenant_id" gorm:"column:tenant_id;size:32;not null;index"`
	CreatedBy  string `json:"created_by" gorm:"column:created_by;size:32;not null;index"`
	Name       string `json:"name" gorm:"column:name;size:255;not null;index"`
	Location   string `json:"location" gorm:"column:location;size:255;index"`
	Size       int64  `json:"size" gorm:"column:size;default:0;index"`
	Type       string `json:"type" gorm:"column:type;size:32;index"`
	SourceType string `json:"source_type" gorm:"column:source_type;size:128;default:local;index"`
	Status     string `json:"status" gorm:"column:status;size:1;default:1;index"`
}

// TableName returns the table name for File
func (File) TableName() string {
	return "file"
}

// File2Document represents file to document relationship
type File2Document struct {
	DataBaseModel
	ID         string `json:"id" gorm:"column:id;primaryKey;size:32"`
	FileID     string `json:"file_id" gorm:"column:file_id;size:32;not null;index"`
	DocumentID string `json:"document_id" gorm:"column:document_id;size:32;not null;index"`
}

// TableName returns the table name for File2Document
func (File2Document) TableName() string {
	return "file2document"
}

// Dialog represents a chat dialog
type Dialog struct {
	DataBaseModel
	ID           string    `json:"id" gorm:"column:id;primaryKey;size:32"`
	TenantID     string    `json:"tenant_id" gorm:"column:tenant_id;size:32;not null;index"`
	Name         string    `json:"name" gorm:"column:name;size:255;not null;index"`
	LLMID        string    `json:"llm_id" gorm:"column:llm_id;size:128;index"`
	LLMSetting   JSONField `json:"llm_setting" gorm:"column:llm_setting;type:text"`
	PromptType   string    `json:"prompt_type" gorm:"column:prompt_type;size:16;default:simple;index"`
	PromptConfig JSONField `json:"prompt_config" gorm:"column:prompt_config;type:text"`
	KBIDs        ListField `json:"kb_ids" gorm:"column:kb_ids;type:text"`
	TopN         int       `json:"top_n" gorm:"column:top_n;default:8;index"`
	TopK         int       `json:"top_k" gorm:"column:top_k;default:1024;index"`
	Rerank       bool      `json:"rerank" gorm:"column:rerank;default:false;index"`
	RerankID     string    `json:"rerank_id" gorm:"column:rerank_id;size:128;index"`
	Icon         string    `json:"icon" gorm:"column:icon;type:text"`
	Status       string    `json:"status" gorm:"column:status;size:1;default:1;index"`
}

// TableName returns the table name for Dialog
func (Dialog) TableName() string {
	return "dialog"
}

// Conversation represents a chat conversation
type Conversation struct {
	DataBaseModel
	ID        string    `json:"id" gorm:"column:id;primaryKey;size:32"`
	DialogID  string    `json:"dialog_id" gorm:"column:dialog_id;size:32;not null;index"`
	UserID    string    `json:"user_id" gorm:"column:user_id;size:32;index"`
	Name      string    `json:"name" gorm:"column:name;size:255;index"`
	Message   ListField `json:"message" gorm:"column:message;type:longtext"`
	Reference ListField `json:"reference" gorm:"column:reference;type:longtext"`
	Tokens    int       `json:"tokens" gorm:"column:tokens;default:0;index"`
	Duration  float64   `json:"duration" gorm:"column:duration;default:0"`
	Source    string    `json:"source" gorm:"column:source;size:32;index"`
	Status    string    `json:"status" gorm:"column:status;size:1;default:1;index"`
}

// TableName returns the table name for Conversation
func (Conversation) TableName() string {
	return "conversation"
}

// Task represents a background task
type Task struct {
	DataBaseModel
	ID              string     `json:"id" gorm:"column:id;primaryKey;size:32"`
	DocID           string     `json:"doc_id" gorm:"column:doc_id;size:32;not null;index"`
	FromPage        int        `json:"from_page" gorm:"column:from_page;default:0;index"`
	ToPage          int        `json:"to_page" gorm:"column:to_page;default:100000;index"`
	BeginAt         *time.Time `json:"begin_at" gorm:"column:begin_at;index"`
	ProcessDuration float64    `json:"process_duration" gorm:"column:process_duration;default:0"`
	Progress        float64    `json:"progress" gorm:"column:progress;default:0;index"`
	ProgressMsg     string     `json:"progress_msg" gorm:"column:progress_msg;type:text"`
	TaskType        string     `json:"task_type" gorm:"column:task_type;size:32;index"`
	Priority        int        `json:"priority" gorm:"column:priority;default:0;index"`
	Retry           int        `json:"retry" gorm:"column:retry;default:0;index"`
	DigestConfig    JSONField  `json:"digest_config" gorm:"column:digest_config;type:text"`
	Status          string     `json:"status" gorm:"column:status;size:1;default:0;index"`
}

// TableName returns the table name for Task
func (Task) TableName() string {
	return "task"
}

// APIToken represents an API token
type APIToken struct {
	DataBaseModel
	TenantID  string `json:"tenant_id" gorm:"column:tenant_id;size:32;not null;index;primaryKey"`
	Token     string `json:"token" gorm:"column:token;size:128;not null;index;primaryKey"`
	DialogID  string `json:"dialog_id" gorm:"column:dialog_id;size:32;index"`
	Source    string `json:"source" gorm:"column:source;size:16;index"`
	TokenName string `json:"token_name" gorm:"column:token_name;size:128;index"`
	Beta      string `json:"beta" gorm:"column:beta;size:128;index"`
	Status    string `json:"status" gorm:"column:status;size:1;default:1;index"`
}

// TableName returns the table name for APIToken
func (APIToken) TableName() string {
	return "api_token"
}

// UserCanvas represents a user canvas (agent/dataflow)
type UserCanvas struct {
	DataBaseModel
	ID             string    `json:"id" gorm:"column:id;primaryKey;size:32"`
	Avatar         string    `json:"avatar" gorm:"column:avatar;type:text"`
	UserID         string    `json:"user_id" gorm:"column:user_id;size:255;not null;index"`
	Title          string    `json:"title" gorm:"column:title;size:255;index"`
	Permission     string    `json:"permission" gorm:"column:permission;size:16;not null;default:me;index"`
	CanvasType     string    `json:"canvas_type" gorm:"column:canvas_type;size:32;index"`
	CanvasCategory string    `json:"canvas_category" gorm:"column:canvas_category;size:32;not null;default:agent_canvas;index"`
	DSL            JSONField `json:"dsl" gorm:"column:dsl;type:longtext"`
	Status         string    `json:"status" gorm:"column:status;size:1;default:1;index"`
}

// TableName returns the table name for UserCanvas
func (UserCanvas) TableName() string {
	return "user_canvas"
}

// UserCanvasVersion represents a version of user canvas
type UserCanvasVersion struct {
	DataBaseModel
	ID           string    `json:"id" gorm:"column:id;primaryKey;size:32"`
	UserCanvasID string    `json:"user_canvas_id" gorm:"column:user_canvas_id;size:255;not null;index"`
	Title        string    `json:"title" gorm:"column:title;size:255;index"`
	DSL          JSONField `json:"dsl" gorm:"column:dsl;type:longtext"`
}

// TableName returns the table name for UserCanvasVersion
func (UserCanvasVersion) TableName() string {
	return "user_canvas_version"
}

// API4Conversation represents an API conversation for agents
type API4Conversation struct {
	DataBaseModel
	ID        string    `json:"id" gorm:"column:id;primaryKey;size:32"`
	DialogID  string    `json:"dialog_id" gorm:"column:dialog_id;size:32;not null;index"`
	UserID    string    `json:"user_id" gorm:"column:user_id;size:32;index"`
	Message   ListField `json:"message" gorm:"column:message;type:longtext"`
	Reference ListField `json:"reference" gorm:"column:reference;type:longtext"`
	Source    string    `json:"source" gorm:"column:source;size:32;index"`
	DSL       JSONField `json:"dsl" gorm:"column:dsl;type:longtext"`
	Tokens    int       `json:"tokens" gorm:"column:tokens;default:0;index"`
	Duration  float64   `json:"duration" gorm:"column:duration;default:0"`
	Status    string    `json:"status" gorm:"column:status;size:1;default:1;index"`
}

// TableName returns the table name for API4Conversation
func (API4Conversation) TableName() string {
	return "api_4_conversation"
}
