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
	"io"
	"log"
	"sync"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// MinioConfig holds MinIO configuration
type MinioConfig struct {
	Host     string `json:"host" yaml:"host"`
	User     string `json:"user" yaml:"user"`
	Password string `json:"password" yaml:"password"`
	Secure   bool   `json:"secure" yaml:"secure"`
}

// RAGFlowMinio wraps the MinIO client
type RAGFlowMinio struct {
	conn   *minio.Client
	config *MinioConfig
	mu     sync.RWMutex
}

var (
	minioInstance *RAGFlowMinio
	minioOnce     sync.Once
	minioConfig   *MinioConfig // Global config to be set before first use
)

// InitMinio initializes the MinIO client with the given config
// This should be called in main.go before any GetRAGFlowMinio() calls
func InitMinio(config *MinioConfig) {
	minioConfig = config
}

// GetRAGFlowMinio returns the singleton MinIO instance
func GetRAGFlowMinio() *RAGFlowMinio {
	minioOnce.Do(func() {
		minioInstance = &RAGFlowMinio{config: minioConfig}
		minioInstance.open()
	})
	return minioInstance
}

// NewRAGFlowMinio creates a new RAGFlowMinio instance
func NewRAGFlowMinio(config *MinioConfig) *RAGFlowMinio {
	m := &RAGFlowMinio{config: config}
	m.open()
	return m
}

// SetConfig sets the MinIO configuration
func (m *RAGFlowMinio) SetConfig(config *MinioConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.config = config
	m.open()
}

func (m *RAGFlowMinio) open() {
	if m.config == nil {
		m.config = &MinioConfig{
			Host:     "localhost:9000",
			User:     "minioadmin",
			Password: "minioadmin",
			Secure:   false,
		}
	}

	var err error
	m.conn, err = minio.New(m.config.Host, &minio.Options{
		Creds:  credentials.NewStaticV4(m.config.User, m.config.Password, ""),
		Secure: m.config.Secure,
	})
	if err != nil {
		log.Printf("Fail to connect to MinIO %s: %v", m.config.Host, err)
	}
}

func (m *RAGFlowMinio) close() {
	m.conn = nil
}

// Health checks if MinIO is healthy
func (m *RAGFlowMinio) Health() error {
	ctx := context.Background()
	bucket := "health_check_bucket"
	fnm := "health_check_file"
	data := []byte("_t@@@1")

	exists, err := m.conn.BucketExists(ctx, bucket)
	if err != nil {
		return err
	}
	if !exists {
		if err := m.conn.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
			return err
		}
	}

	_, err = m.conn.PutObject(ctx, bucket, fnm, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{})
	return err
}

// Put uploads an object to MinIO
func (m *RAGFlowMinio) Put(bucket, fnm string, data []byte, tenantID string) error {
	ctx := context.Background()

	for i := 0; i < 3; i++ {
		// Ensure bucket exists
		exists, err := m.conn.BucketExists(ctx, bucket)
		if err != nil {
			log.Printf("Fail to check bucket %s: %v", bucket, err)
			m.open()
			time.Sleep(time.Second)
			continue
		}
		if !exists {
			if err := m.conn.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
				log.Printf("Fail to create bucket %s: %v", bucket, err)
				m.open()
				time.Sleep(time.Second)
				continue
			}
		}

		_, err = m.conn.PutObject(ctx, bucket, fnm, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{})
		if err != nil {
			log.Printf("Fail to put %s/%s: %v", bucket, fnm, err)
			m.open()
			time.Sleep(time.Second)
			continue
		}
		return nil
	}
	return nil
}

// Rm removes an object from MinIO
func (m *RAGFlowMinio) Rm(bucket, fnm string, tenantID string) error {
	ctx := context.Background()
	return m.conn.RemoveObject(ctx, bucket, fnm, minio.RemoveObjectOptions{})
}

// Get retrieves an object from MinIO
func (m *RAGFlowMinio) Get(bucket, filename string, tenantID string) ([]byte, error) {
	ctx := context.Background()

	obj, err := m.conn.GetObject(ctx, bucket, filename, minio.GetObjectOptions{})
	if err != nil {
		log.Printf("Fail to get %s/%s: %v", bucket, filename, err)
		m.open()
		return nil, err
	}
	defer obj.Close()

	return io.ReadAll(obj)
}

// ObjExist checks if an object exists
func (m *RAGFlowMinio) ObjExist(bucket, filename string, tenantID string) bool {
	ctx := context.Background()

	exists, err := m.conn.BucketExists(ctx, bucket)
	if err != nil || !exists {
		return false
	}

	_, err = m.conn.StatObject(ctx, bucket, filename, minio.StatObjectOptions{})
	if err != nil {
		errResp := minio.ToErrorResponse(err)
		if errResp.Code == "NoSuchKey" || errResp.Code == "NoSuchBucket" || errResp.Code == "ResourceNotFound" {
			return false
		}
		log.Printf("obj_exist %s/%s got exception: %v", bucket, filename, err)
		return false
	}
	return true
}

// BucketExists checks if a bucket exists
func (m *RAGFlowMinio) BucketExists(bucket string) bool {
	ctx := context.Background()
	exists, err := m.conn.BucketExists(ctx, bucket)
	if err != nil {
		log.Printf("bucket_exist %s got exception: %v", bucket, err)
		return false
	}
	return exists
}

// GetPresignedURL gets a presigned URL for an object
func (m *RAGFlowMinio) GetPresignedURL(bucket, fnm string, expires time.Duration, tenantID string) (string, error) {
	ctx := context.Background()

	for i := 0; i < 10; i++ {
		url, err := m.conn.PresignedGetObject(ctx, bucket, fnm, expires, nil)
		if err != nil {
			log.Printf("Fail to get_presigned %s/%s: %v", bucket, fnm, err)
			m.open()
			time.Sleep(time.Second)
			continue
		}
		return url.String(), nil
	}
	return "", nil
}

// RemoveBucket removes a bucket and all its contents
func (m *RAGFlowMinio) RemoveBucket(bucket string) error {
	ctx := context.Background()

	exists, err := m.conn.BucketExists(ctx, bucket)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}

	// List and remove all objects
	objectsCh := m.conn.ListObjects(ctx, bucket, minio.ListObjectsOptions{Recursive: true})
	for obj := range objectsCh {
		if obj.Err != nil {
			return obj.Err
		}
		if err := m.conn.RemoveObject(ctx, bucket, obj.Key, minio.RemoveObjectOptions{}); err != nil {
			return err
		}
	}

	return m.conn.RemoveBucket(ctx, bucket)
}

// Copy copies an object from source to destination
func (m *RAGFlowMinio) Copy(srcBucket, srcPath, destBucket, destPath string) error {
	ctx := context.Background()

	// Ensure destination bucket exists
	exists, err := m.conn.BucketExists(ctx, destBucket)
	if err != nil {
		return err
	}
	if !exists {
		if err := m.conn.MakeBucket(ctx, destBucket, minio.MakeBucketOptions{}); err != nil {
			return err
		}
	}

	// Check source object exists
	_, err = m.conn.StatObject(ctx, srcBucket, srcPath, minio.StatObjectOptions{})
	if err != nil {
		log.Printf("Source object not found: %s/%s: %v", srcBucket, srcPath, err)
		return err
	}

	// Copy the object
	src := minio.CopySrcOptions{
		Bucket: srcBucket,
		Object: srcPath,
	}
	dst := minio.CopyDestOptions{
		Bucket: destBucket,
		Object: destPath,
	}
	_, err = m.conn.CopyObject(ctx, dst, src)
	return err
}

// Move moves an object from source to destination
func (m *RAGFlowMinio) Move(srcBucket, srcPath, destBucket, destPath string) error {
	if err := m.Copy(srcBucket, srcPath, destBucket, destPath); err != nil {
		log.Printf("Copy failed, move aborted: %s/%s", srcBucket, srcPath)
		return err
	}
	return m.Rm(srcBucket, srcPath, "")
}

// Close closes the MinIO connection
func (m *RAGFlowMinio) Close() {
	m.close()
}
