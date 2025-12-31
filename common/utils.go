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
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// GetUUID generates a UUID v1 style hex string
func GetUUID() string {
	b := make([]byte, 16)
	_, err := rand.Read(b)
	if err != nil {
		// Fallback to timestamp-based ID
		return fmt.Sprintf("%d%d", time.Now().UnixNano(), time.Now().Unix())
	}
	// Set version (4) and variant bits
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b)
}

// GetUUIDWithDashes generates a UUID with dashes
func GetUUIDWithDashes() string {
	b := make([]byte, 16)
	_, err := rand.Read(b)
	if err != nil {
		return fmt.Sprintf("%d-%d", time.Now().UnixNano(), time.Now().Unix())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%s-%s-%s-%s-%s",
		hex.EncodeToString(b[0:4]),
		hex.EncodeToString(b[4:6]),
		hex.EncodeToString(b[6:8]),
		hex.EncodeToString(b[8:10]),
		hex.EncodeToString(b[10:16]))
}

// HashStr2Int converts a string to an integer hash within a range
func HashStr2Int(line string, mod int) int {
	if mod <= 0 {
		mod = 100000000
	}
	h := sha1.New()
	h.Write([]byte(line))
	hash := h.Sum(nil)

	// Convert first 8 bytes to int64
	var result int64
	for i := 0; i < 8 && i < len(hash); i++ {
		result = (result << 8) | int64(hash[i])
	}
	if result < 0 {
		result = -result
	}
	return int(result % int64(mod))
}

// DownloadImg downloads an image from URL and returns base64 encoded data URI
func DownloadImg(url string) (string, error) {
	if url == "" {
		return "", nil
	}

	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" {
		contentType = "image/jpg"
	}

	return fmt.Sprintf("data:%s;base64,%s", contentType, base64.StdEncoding.EncodeToString(data)), nil
}

// ConvertBytes formats size in bytes to human-readable format
func ConvertBytes(sizeInBytes int64) string {
	if sizeInBytes == 0 {
		return "0 B"
	}

	units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
	size := float64(sizeInBytes)
	i := 0

	for size >= 1024 && i < len(units)-1 {
		size /= 1024
		i++
	}

	if i == 0 || size >= 100 {
		return fmt.Sprintf("%.0f %s", size, units[i])
	} else if size >= 10 {
		return fmt.Sprintf("%.1f %s", size, units[i])
	}
	return fmt.Sprintf("%.2f %s", size, units[i])
}

// Once wraps a function to be executed only once
type Once struct {
	done   bool
	mu     sync.Mutex
	result interface{}
	err    error
}

// Do executes the function only once
func (o *Once) Do(f func() (interface{}, error)) (interface{}, error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if !o.done {
		o.result, o.err = f()
		o.done = true
	}
	return o.result, o.err
}

// Min returns the minimum of two integers
func Min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Max returns the maximum of two integers
func Max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// Contains checks if a slice contains a value
func Contains[T comparable](slice []T, val T) bool {
	for _, item := range slice {
		if item == val {
			return true
		}
	}
	return false
}

// Keys returns the keys of a map
func Keys[K comparable, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// Values returns the values of a map
func Values[K comparable, V any](m map[K]V) []V {
	values := make([]V, 0, len(m))
	for _, v := range m {
		values = append(values, v)
	}
	return values
}

// GetProjectBaseDirectory returns the project base directory
func GetProjectBaseDirectory() string {
	// Try to get from environment variable
	if baseDir := os.Getenv("RAGFLOW_BASE_DIR"); baseDir != "" {
		return baseDir
	}

	// Get executable directory
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

// FileExists checks if a file exists
func FileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// EnsureDir ensures a directory exists
func EnsureDir(path string) error {
	return os.MkdirAll(path, 0755)
}

// Ptr returns a pointer to the value
func Ptr[T any](v T) *T {
	return &v
}

// Coalesce returns the first non-zero value
func Coalesce[T comparable](values ...T) T {
	var zero T
	for _, v := range values {
		if v != zero {
			return v
		}
	}
	return zero
}

// CoalesceString returns the first non-empty string
func CoalesceString(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
