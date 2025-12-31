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

// Service configuration constants
const (
	ServiceConf          = "service_conf.yaml"
	RAGFlowServiceName   = "ragflow"
	SVRQueueName         = "rag_flow_svr_queue"
	SVRConsumerGroupName = "rag_flow_svr_task_broker"
	PageRankFld          = "pagerank_fea"
	TagFld               = "tag_feas"
)

// RetCode represents return codes
type RetCode int

const (
	RetCodeSuccess             RetCode = 0
	RetCodeNotEffective        RetCode = 10
	RetCodeExceptionError      RetCode = 100
	RetCodeArgumentError       RetCode = 101
	RetCodeDataError           RetCode = 102
	RetCodeOperatingError      RetCode = 103
	RetCodeConnectionError     RetCode = 105
	RetCodeRunning             RetCode = 106
	RetCodePermissionError     RetCode = 108
	RetCodeAuthenticationError RetCode = 109
	RetCodeBadRequest          RetCode = 400
	RetCodeUnauthorized        RetCode = 401
	RetCodeForbidden           RetCode = 403
	RetCodeNotFound            RetCode = 404
	RetCodeServerError         RetCode = 500
)

// String returns the string representation of RetCode
func (r RetCode) String() string {
	names := map[RetCode]string{
		RetCodeSuccess:             "SUCCESS",
		RetCodeNotEffective:        "NOT_EFFECTIVE",
		RetCodeExceptionError:      "EXCEPTION_ERROR",
		RetCodeArgumentError:       "ARGUMENT_ERROR",
		RetCodeDataError:           "DATA_ERROR",
		RetCodeOperatingError:      "OPERATING_ERROR",
		RetCodeConnectionError:     "CONNECTION_ERROR",
		RetCodeRunning:             "RUNNING",
		RetCodePermissionError:     "PERMISSION_ERROR",
		RetCodeAuthenticationError: "AUTHENTICATION_ERROR",
		RetCodeBadRequest:          "BAD_REQUEST",
		RetCodeUnauthorized:        "UNAUTHORIZED",
		RetCodeForbidden:           "FORBIDDEN",
		RetCodeNotFound:            "NOT_FOUND",
		RetCodeServerError:         "SERVER_ERROR",
	}
	if name, ok := names[r]; ok {
		return name
	}
	return "UNKNOWN"
}

// StatusEnum represents validity status
type StatusEnum string

const (
	StatusValid   StatusEnum = "1"
	StatusInvalid StatusEnum = "0"
)

// ActiveEnum represents active status
type ActiveEnum string

const (
	ActiveActive   ActiveEnum = "1"
	ActiveInactive ActiveEnum = "0"
)

// LLMType represents the type of LLM service
type LLMType string

const (
	LLMTypeChat        LLMType = "chat"
	LLMTypeEmbedding   LLMType = "embedding"
	LLMTypeSpeech2Text LLMType = "speech2text"
	LLMTypeImage2Text  LLMType = "image2text"
	LLMTypeRerank      LLMType = "rerank"
	LLMTypeTTS         LLMType = "tts"
	LLMTypeOCR         LLMType = "ocr"
)

// TaskStatus represents task execution status
type TaskStatus string

const (
	TaskStatusUnstart  TaskStatus = "0"
	TaskStatusRunning  TaskStatus = "1"
	TaskStatusCancel   TaskStatus = "2"
	TaskStatusDone     TaskStatus = "3"
	TaskStatusFail     TaskStatus = "4"
	TaskStatusSchedule TaskStatus = "5"
)

// IsValid checks if the task status is valid
func (t TaskStatus) IsValid() bool {
	switch t {
	case TaskStatusUnstart, TaskStatusRunning, TaskStatusCancel,
		TaskStatusDone, TaskStatusFail, TaskStatusSchedule:
		return true
	}
	return false
}

// ParserType represents document parser types
type ParserType string

const (
	ParserTypePresentation ParserType = "presentation"
	ParserTypeLaws         ParserType = "laws"
	ParserTypeManual       ParserType = "manual"
	ParserTypePaper        ParserType = "paper"
	ParserTypeResume       ParserType = "resume"
	ParserTypeBook         ParserType = "book"
	ParserTypeQA           ParserType = "qa"
	ParserTypeTable        ParserType = "table"
	ParserTypeNaive        ParserType = "naive"
	ParserTypePicture      ParserType = "picture"
	ParserTypeOne          ParserType = "one"
	ParserTypeAudio        ParserType = "audio"
	ParserTypeEmail        ParserType = "email"
	ParserTypeKG           ParserType = "knowledge_graph"
	ParserTypeTag          ParserType = "tag"
)

// FileSource represents file source types
type FileSource string

const (
	FileSourceLocal         FileSource = ""
	FileSourceKnowledgeBase FileSource = "knowledgebase"
	FileSourceS3            FileSource = "s3"
	FileSourceNotion        FileSource = "notion"
	FileSourceDiscord       FileSource = "discord"
	FileSourceConfluence    FileSource = "confluence"
	FileSourceGmail         FileSource = "gmail"
	FileSourceGoogleDrive   FileSource = "google_drive"
	FileSourceJira          FileSource = "jira"
	FileSourceSharepoint    FileSource = "sharepoint"
	FileSourceSlack         FileSource = "slack"
	FileSourceTeams         FileSource = "teams"
	FileSourceWebDAV        FileSource = "webdav"
	FileSourceMoodle        FileSource = "moodle"
	FileSourceDropbox       FileSource = "dropbox"
)

// PipelineTaskType represents pipeline task types
type PipelineTaskType string

const (
	PipelineTaskTypeParse    PipelineTaskType = "Parse"
	PipelineTaskTypeDownload PipelineTaskType = "Download"
	PipelineTaskTypeRAPTOR   PipelineTaskType = "RAPTOR"
	PipelineTaskTypeGraphRAG PipelineTaskType = "GraphRAG"
	PipelineTaskTypeMindmap  PipelineTaskType = "Mindmap"
)

// MCPServerType represents MCP server types
type MCPServerType string

const (
	MCPServerTypeSSE            MCPServerType = "sse"
	MCPServerTypeStreamableHTTP MCPServerType = "streamable-http"
)

// Storage represents storage backend types
type Storage int

const (
	StorageMinio    Storage = 1
	StorageAzureSPN Storage = 2
	StorageAzureSAS Storage = 3
	StorageAWSS3    Storage = 4
	StorageOSS      Storage = 5
	StorageOpenDAL  Storage = 6
	StorageGCS      Storage = 7
)

// String returns the string representation of Storage
func (s Storage) String() string {
	names := map[Storage]string{
		StorageMinio:    "MINIO",
		StorageAzureSPN: "AZURE_SPN",
		StorageAzureSAS: "AZURE_SAS",
		StorageAWSS3:    "AWS_S3",
		StorageOSS:      "OSS",
		StorageOpenDAL:  "OPENDAL",
		StorageGCS:      "GCS",
	}
	if name, ok := names[s]; ok {
		return name
	}
	return "UNKNOWN"
}

// ParseStorage parses a string to Storage
func ParseStorage(s string) Storage {
	values := map[string]Storage{
		"MINIO":     StorageMinio,
		"AZURE_SPN": StorageAzureSPN,
		"AZURE_SAS": StorageAzureSAS,
		"AWS_S3":    StorageAWSS3,
		"OSS":       StorageOSS,
		"OPENDAL":   StorageOpenDAL,
		"GCS":       StorageGCS,
	}
	if val, ok := values[s]; ok {
		return val
	}
	return StorageMinio
}

// MemoryType represents memory types (bitmask)
type MemoryType int

const (
	MemoryTypeRaw        MemoryType = 0b0001
	MemoryTypeSemantic   MemoryType = 0b0010
	MemoryTypeEpisodic   MemoryType = 0b0100
	MemoryTypeProcedural MemoryType = 0b1000
)

// MemoryStorageType represents memory storage types
type MemoryStorageType string

const (
	MemoryStorageTable MemoryStorageType = "table"
	MemoryStorageGraph MemoryStorageType = "graph"
)

// ForgettingPolicy represents forgetting policies
type ForgettingPolicy string

const (
	ForgettingPolicyFIFO ForgettingPolicy = "fifo"
)

// MineruDefaultConfig contains default Mineru configuration
var MineruDefaultConfig = map[string]interface{}{
	"MINERU_APISERVER":     "",
	"MINERU_OUTPUT_DIR":    "",
	"MINERU_BACKEND":       "pipeline",
	"MINERU_SERVER_URL":    "",
	"MINERU_DELETE_OUTPUT": 1,
}

// MineruEnvKeys contains Mineru environment variable keys
var MineruEnvKeys = []string{
	"MINERU_APISERVER",
	"MINERU_OUTPUT_DIR",
	"MINERU_BACKEND",
	"MINERU_SERVER_URL",
	"MINERU_DELETE_OUTPUT",
}
