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
	"fmt"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
)

// RedisConfig holds Redis configuration
type RedisConfig struct {
	Host     string `json:"host" yaml:"host"`
	Port     int    `json:"port" yaml:"port"`
	DB       int    `json:"db" yaml:"db"`
	Username string `json:"username" yaml:"username"`
	Password string `json:"password" yaml:"password"`
}

// RedisMsg represents a message from Redis stream
type RedisMsg struct {
	consumer  *redis.Client
	queueName string
	groupName string
	msgID     string
	message   map[string]interface{}
}

// NewRedisMsg creates a new RedisMsg
func NewRedisMsg(consumer *redis.Client, queueName, groupName, msgID string, rawMessage string) (*RedisMsg, error) {
	var message map[string]interface{}
	if err := json.Unmarshal([]byte(rawMessage), &message); err != nil {
		return nil, err
	}
	return &RedisMsg{
		consumer:  consumer,
		queueName: queueName,
		groupName: groupName,
		msgID:     msgID,
		message:   message,
	}, nil
}

// Ack acknowledges the message
func (m *RedisMsg) Ack() bool {
	ctx := context.Background()
	err := m.consumer.XAck(ctx, m.queueName, m.groupName, m.msgID).Err()
	if err != nil {
		log.Printf("[EXCEPTION] ack %s: %v", m.queueName, err)
		return false
	}
	return true
}

// GetMessage returns the message content
func (m *RedisMsg) GetMessage() map[string]interface{} {
	return m.message
}

// GetMsgID returns the message ID
func (m *RedisMsg) GetMsgID() string {
	return m.msgID
}

// RedisDB represents a Redis database connection
type RedisDB struct {
	client           *redis.Client
	config           *RedisConfig
	luaDeleteIfEqual *redis.Script
	mu               sync.RWMutex
}

var (
	redisInstance *RedisDB
	redisOnce     sync.Once
)

// LUA script for atomic delete if equal
const luaDeleteIfEqualScript = `
local current_value = redis.call('get', KEYS[1])
if current_value and current_value == ARGV[1] then
    redis.call('del', KEYS[1])
    return 1
end
return 0
`

// InitRedisDB initializes the singleton RedisDB with config (call once at startup)
func InitRedisDB(config *RedisConfig) *RedisDB {
	redisOnce.Do(func() {
		redisInstance = &RedisDB{config: config}
		redisInstance.open()
	})
	return redisInstance
}

// GetRedisDB returns the singleton RedisDB instance
// Must call InitRedisDB first, otherwise uses default config
func GetRedisDB() *RedisDB {
	redisOnce.Do(func() {
		redisInstance = &RedisDB{}
		redisInstance.open()
	})
	return redisInstance
}

// NewRedisDB creates a new independent RedisDB instance (not singleton)
// Use this only when you need a separate connection, otherwise use GetRedisDB()
func NewRedisDB(config *RedisConfig) *RedisDB {
	db := &RedisDB{config: config}
	db.open()
	return db
}

// SetConfig sets the Redis configuration
func (r *RedisDB) SetConfig(config *RedisConfig) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.config = config
	r.open()
}

func (r *RedisDB) open() {
	if r.config == nil {
		r.config = &RedisConfig{
			Host: "localhost",
			Port: 6379,
			DB:   1,
		}
	}

	host := r.config.Host
	port := r.config.Port

	// Parse host:port format
	if strings.Contains(host, ":") {
		parts := strings.Split(host, ":")
		host = parts[0]
		if len(parts) > 1 {
			if p, err := strconv.Atoi(parts[1]); err == nil {
				port = p
			}
		}
	}
	if port == 0 {
		port = 6379
	}

	opts := &redis.Options{
		Addr:     fmt.Sprintf("%s:%d", host, port),
		DB:       r.config.DB,
		Password: r.config.Password,
		Username: r.config.Username,
	}

	r.client = redis.NewClient(opts)
	r.luaDeleteIfEqual = redis.NewScript(luaDeleteIfEqualScript)
}

// Health checks if Redis is healthy
func (r *RedisDB) Health() bool {
	ctx := context.Background()

	if err := r.client.Ping(ctx).Err(); err != nil {
		return false
	}

	testKey := "health_check_test"
	testVal := "test_value"

	if err := r.client.Set(ctx, testKey, testVal, 3*time.Second).Err(); err != nil {
		return false
	}

	result, err := r.client.Get(ctx, testKey).Result()
	if err != nil {
		return false
	}

	return result == testVal
}

// Info returns Redis server info
func (r *RedisDB) Info() map[string]interface{} {
	ctx := context.Background()
	info, err := r.client.Info(ctx).Result()
	if err != nil {
		return nil
	}

	result := make(map[string]interface{})
	lines := strings.Split(info, "\n")
	for _, line := range lines {
		if strings.Contains(line, ":") {
			parts := strings.SplitN(line, ":", 2)
			if len(parts) == 2 {
				key := strings.TrimSpace(parts[0])
				value := strings.TrimSpace(parts[1])
				result[key] = value
			}
		}
	}
	return result
}

// IsAlive checks if Redis is connected
func (r *RedisDB) IsAlive() bool {
	return r.client != nil
}

// Exist checks if a key exists
func (r *RedisDB) Exist(key string) (bool, error) {
	ctx := context.Background()
	result, err := r.client.Exists(ctx, key).Result()
	if err != nil {
		log.Printf("RedisDB.Exist %s got exception: %v", key, err)
		r.open()
		return false, err
	}
	return result > 0, nil
}

// Get retrieves a value by key
func (r *RedisDB) Get(key string) (string, error) {
	ctx := context.Background()
	result, err := r.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return "", nil
	}
	if err != nil {
		log.Printf("RedisDB.Get %s got exception: %v", key, err)
		r.open()
		return "", err
	}
	return result, nil
}

// SetObj sets an object as JSON
func (r *RedisDB) SetObj(key string, obj interface{}, exp time.Duration) error {
	ctx := context.Background()
	data, err := json.Marshal(obj)
	if err != nil {
		return err
	}
	return r.client.Set(ctx, key, string(data), exp).Err()
}

// Set sets a value with expiration
func (r *RedisDB) Set(key, value string, exp time.Duration) error {
	ctx := context.Background()
	return r.client.Set(ctx, key, value, exp).Err()
}

// SAdd adds a member to a set
func (r *RedisDB) SAdd(key, member string) error {
	ctx := context.Background()
	return r.client.SAdd(ctx, key, member).Err()
}

// SRem removes a member from a set
func (r *RedisDB) SRem(key, member string) error {
	ctx := context.Background()
	return r.client.SRem(ctx, key, member).Err()
}

// SMembers returns all members of a set
func (r *RedisDB) SMembers(key string) ([]string, error) {
	ctx := context.Background()
	return r.client.SMembers(ctx, key).Result()
}

// ZAdd adds a member with score to a sorted set
func (r *RedisDB) ZAdd(key string, score float64, member string) error {
	ctx := context.Background()
	return r.client.ZAdd(ctx, key, &redis.Z{Score: score, Member: member}).Err()
}

// ZCount returns the count of members in a score range
func (r *RedisDB) ZCount(key string, min, max float64) (int64, error) {
	ctx := context.Background()
	return r.client.ZCount(ctx, key, fmt.Sprintf("%f", min), fmt.Sprintf("%f", max)).Result()
}

// ZPopMin removes and returns the member with the lowest score
func (r *RedisDB) ZPopMin(key string, count int64) ([]redis.Z, error) {
	ctx := context.Background()
	return r.client.ZPopMin(ctx, key, count).Result()
}

// ZRangeByScore returns members in a score range
func (r *RedisDB) ZRangeByScore(key string, min, max float64) ([]string, error) {
	ctx := context.Background()
	return r.client.ZRangeByScore(ctx, key, &redis.ZRangeBy{
		Min: fmt.Sprintf("%f", min),
		Max: fmt.Sprintf("%f", max),
	}).Result()
}

// Transaction performs a transactional set with NX
func (r *RedisDB) Transaction(key, value string, exp time.Duration) (bool, error) {
	ctx := context.Background()
	result, err := r.client.SetNX(ctx, key, value, exp).Result()
	return result, err
}

// QueueProduct adds a message to a stream
func (r *RedisDB) QueueProduct(queue string, message interface{}) error {
	ctx := context.Background()
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	return r.client.XAdd(ctx, &redis.XAddArgs{
		Stream: queue,
		Values: map[string]interface{}{"message": string(data)},
	}).Err()
}

// QueueConsumer reads a message from a stream
func (r *RedisDB) QueueConsumer(queueName, groupName, consumerName string, msgID string) (*RedisMsg, error) {
	ctx := context.Background()

	if msgID == "" {
		msgID = ">"
	}

	// Ensure group exists
	err := r.ensureConsumerGroup(ctx, queueName, groupName)
	if err != nil {
		return nil, err
	}

	// Read from stream
	streams, err := r.client.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    groupName,
		Consumer: consumerName,
		Streams:  []string{queueName, msgID},
		Count:    1,
		Block:    5 * time.Second,
	}).Result()

	if err == redis.Nil || len(streams) == 0 {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if len(streams[0].Messages) == 0 {
		return nil, nil
	}

	msg := streams[0].Messages[0]
	rawMessage, ok := msg.Values["message"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid message format")
	}

	return NewRedisMsg(r.client, queueName, groupName, msg.ID, rawMessage)
}

func (r *RedisDB) ensureConsumerGroup(ctx context.Context, queueName, groupName string) error {
	// Check if group exists
	groups, err := r.client.XInfoGroups(ctx, queueName).Result()
	if err != nil {
		if strings.Contains(err.Error(), "no such key") {
			// Stream doesn't exist, create it with the group
			return r.client.XGroupCreateMkStream(ctx, queueName, groupName, "0").Err()
		}
		return err
	}

	for _, g := range groups {
		if g.Name == groupName {
			return nil
		}
	}

	// Group doesn't exist, create it
	err = r.client.XGroupCreate(ctx, queueName, groupName, "0").Err()
	if err != nil && strings.Contains(err.Error(), "BUSYGROUP") {
		return nil // Group already exists
	}
	return err
}

// GetPendingMsg returns pending messages
func (r *RedisDB) GetPendingMsg(queue, groupName string) ([]redis.XPendingExt, error) {
	ctx := context.Background()
	return r.client.XPendingExt(ctx, &redis.XPendingExtArgs{
		Stream: queue,
		Group:  groupName,
		Start:  "-",
		End:    "+",
		Count:  10,
	}).Result()
}

// RequeueMsg requeues a message
func (r *RedisDB) RequeueMsg(queue, groupName, msgID string) error {
	ctx := context.Background()

	messages, err := r.client.XRange(ctx, queue, msgID, msgID).Result()
	if err != nil {
		return err
	}

	if len(messages) > 0 {
		err = r.client.XAdd(ctx, &redis.XAddArgs{
			Stream: queue,
			Values: messages[0].Values,
		}).Err()
		if err != nil {
			return err
		}
		return r.client.XAck(ctx, queue, groupName, msgID).Err()
	}
	return nil
}

// QueueInfo returns info about a consumer group
func (r *RedisDB) QueueInfo(queue, groupName string) (map[string]interface{}, error) {
	ctx := context.Background()
	groups, err := r.client.XInfoGroups(ctx, queue).Result()
	if err != nil {
		return nil, err
	}

	for _, group := range groups {
		if group.Name == groupName {
			return map[string]interface{}{
				"name":      group.Name,
				"consumers": group.Consumers,
				"pending":   group.Pending,
			}, nil
		}
	}
	return nil, nil
}

// DeleteIfEqual atomically deletes a key if its value equals the expected value
func (r *RedisDB) DeleteIfEqual(key, expectedValue string) (bool, error) {
	ctx := context.Background()
	result, err := r.luaDeleteIfEqual.Run(ctx, r.client, []string{key}, expectedValue).Result()
	if err != nil {
		return false, err
	}
	return result.(int64) == 1, nil
}

// Delete deletes a key
func (r *RedisDB) Delete(key string) error {
	ctx := context.Background()
	return r.client.Del(ctx, key).Err()
}

// Close closes the Redis connection
func (r *RedisDB) Close() error {
	if r.client != nil {
		return r.client.Close()
	}
	return nil
}

// GetClient returns the underlying Redis client
func (r *RedisDB) GetClient() *redis.Client {
	return r.client
}

// RedisDistributedLock implements a distributed lock using Redis
type RedisDistributedLock struct {
	lockKey         string
	lockValue       string
	timeout         time.Duration
	blockingTimeout time.Duration
	redis           *RedisDB
}

// NewRedisDistributedLock creates a new distributed lock
func NewRedisDistributedLock(lockKey string, lockValue string, timeout, blockingTimeout time.Duration) *RedisDistributedLock {
	if lockValue == "" {
		lockValue = uuid.New().String()
	}
	return &RedisDistributedLock{
		lockKey:         lockKey,
		lockValue:       lockValue,
		timeout:         timeout,
		blockingTimeout: blockingTimeout,
		redis:           GetRedisDB(),
	}
}

// Acquire tries to acquire the lock
func (l *RedisDistributedLock) Acquire() (bool, error) {
	l.redis.DeleteIfEqual(l.lockKey, l.lockValue)
	return l.redis.Transaction(l.lockKey, l.lockValue, l.timeout)
}

// SpinAcquire spins until the lock is acquired
func (l *RedisDistributedLock) SpinAcquire(ctx context.Context) error {
	l.redis.DeleteIfEqual(l.lockKey, l.lockValue)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			acquired, err := l.redis.Transaction(l.lockKey, l.lockValue, l.timeout)
			if err != nil {
				return err
			}
			if acquired {
				return nil
			}
			time.Sleep(10 * time.Second)
		}
	}
}

// Release releases the lock
func (l *RedisDistributedLock) Release() error {
	_, err := l.redis.DeleteIfEqual(l.lockKey, l.lockValue)
	return err
}
