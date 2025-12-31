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

import "fmt"

// TaskCanceledException represents a canceled task error
type TaskCanceledException struct {
	Msg string
}

func (e *TaskCanceledException) Error() string {
	return e.Msg
}

// NewTaskCanceledException creates a new TaskCanceledException
func NewTaskCanceledException(msg string) *TaskCanceledException {
	return &TaskCanceledException{Msg: msg}
}

// ComponentError represents a component execution error
type ComponentError struct {
	ComponentID   string
	ComponentType string
	Message       string
}

func (e *ComponentError) Error() string {
	return fmt.Sprintf("[%s:%s] %s", e.ComponentType, e.ComponentID, e.Message)
}

// NewComponentError creates a new ComponentError
func NewComponentError(componentID, componentType, message string) *ComponentError {
	return &ComponentError{
		ComponentID:   componentID,
		ComponentType: componentType,
		Message:       message,
	}
}

// ValidationError represents a validation error
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validation error on field '%s': %s", e.Field, e.Message)
}

// NewValidationError creates a new ValidationError
func NewValidationError(field, message string) *ValidationError {
	return &ValidationError{Field: field, Message: message}
}

// ConfigError represents a configuration error
type ConfigError struct {
	Key     string
	Message string
}

func (e *ConfigError) Error() string {
	return fmt.Sprintf("config error for key '%s': %s", e.Key, e.Message)
}

// NewConfigError creates a new ConfigError
func NewConfigError(key, message string) *ConfigError {
	return &ConfigError{Key: key, Message: message}
}

// LLMError represents an LLM-related error
type LLMError struct {
	Provider string
	Model    string
	Message  string
}

func (e *LLMError) Error() string {
	return fmt.Sprintf("[%s/%s] %s", e.Provider, e.Model, e.Message)
}

// NewLLMError creates a new LLMError
func NewLLMError(provider, model, message string) *LLMError {
	return &LLMError{Provider: provider, Model: model, Message: message}
}

// StorageError represents a storage-related error
type StorageError struct {
	Operation string
	Key       string
	Message   string
}

func (e *StorageError) Error() string {
	return fmt.Sprintf("storage %s error for key '%s': %s", e.Operation, e.Key, e.Message)
}

// NewStorageError creates a new StorageError
func NewStorageError(operation, key, message string) *StorageError {
	return &StorageError{Operation: operation, Key: key, Message: message}
}

// DatabaseError represents a database-related error
type DatabaseError struct {
	Operation string
	Table     string
	Message   string
}

func (e *DatabaseError) Error() string {
	return fmt.Sprintf("database %s error on table '%s': %s", e.Operation, e.Table, e.Message)
}

// NewDatabaseError creates a new DatabaseError
func NewDatabaseError(operation, table, message string) *DatabaseError {
	return &DatabaseError{Operation: operation, Table: table, Message: message}
}
