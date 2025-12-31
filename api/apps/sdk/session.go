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

package sdk

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"ragflow/agent"
	"ragflow/api/db"
	"ragflow/common"

	//"ragflow/common/utils"
	"ragflow/rag/utils"

	"github.com/gin-gonic/gin"
	"github.com/sashabaranov/go-openai"
)

// processCitationImageID processes citation_image_id patterns in the text
// Returns the processed text and whether to skip (continue) the current iteration
func processCitationImageID(ans string, skip *bool, recallTxt *string) (string, bool) {
	if *skip && !strings.Contains(ans, "]") {
		*recallTxt += ans
		//[citation_image_id: 字符串 和recallTxt比较是否完全匹配最短的，如果匹配，则继续，否则，则不继续
		if strings.Contains(*recallTxt, "[citation_image_id:") || strings.Contains("[citation_image_id:", *recallTxt) {
			return ans, true // continue
		} else {
			*skip = false
			*recallTxt = ""
		}
	}

	// 3. 本轮出现了左方括号
	if strings.Contains(ans, "[") {
		*skip = true
		pos := strings.Index(ans, "[")
		eos := strings.Index(ans, "]")

		// 3.1 一次拿到完整 []
		if eos >= 0 {
			*recallTxt += ans[pos : eos+1]
			// 去掉已经处理掉的部分，继续后续
			ans = ans[:pos] + ans[eos+1:]
			*skip = false
		} else {
			// 3.2 只拿到左方括号
			*recallTxt += ans[pos:]
			ans = ans[:pos]
		}
	}

	// 4. 本轮出现了右方括号（且之前没拿到左方括号）
	if *skip && strings.Contains(ans, "]") {
		*skip = false
		eos := strings.Index(ans, "]")
		*recallTxt += ans[:eos+1]
		ans = ans[eos+1:]
	}
	if *skip {
		return ans, true // continue
	}
	return ans, false // don't skip
}

// processJSONBrackets processes JSON bracket patterns ({}) in the text
// Returns the processed text and whether to skip (continue) the current iteration
func processJSONBrackets(ans string, skipJson *bool, recallTxtJson *string) (string, bool) {
	// 2. 如果处于"等待右花括号"状态，且本轮还没拿到右花括号
	if *skipJson && !strings.Contains(ans, "}") {
		*recallTxtJson += ans
		return ans, true // continue
	}

	// 3. 本轮出现了左花括号
	if strings.Contains(ans, "{") {
		*skipJson = true
		pos := strings.Index(ans, "{")
		eos := strings.Index(ans, "}")

		// 3.1 一次拿到完整 {}
		if eos >= 0 {
			*recallTxtJson += ans[pos : eos+1]
			// 去掉已经处理掉的部分，继续后续
			ans = ans[:pos] + ans[eos+1:]
			*skipJson = false
		} else {
			// 3.2 只拿到左花括号
			*recallTxtJson += ans[pos:]
			ans = ans[:pos]
		}
	}

	// 4. 本轮出现了右花括号（且之前没拿到左花括号）
	if *skipJson && strings.Contains(ans, "}") {
		*skipJson = false
		eos := strings.Index(ans, "}")
		*recallTxtJson += ans[:eos+1]
		ans = ans[eos+1:]
	}
	if *skipJson {
		return ans, true // continue
	}
	return ans, false // don't skip
}

// CompletionRequest represents a chat completion request
type CompletionRequest struct {
	Query     string                 `json:"query"`
	SessionID string                 `json:"session_id"`
	Stream    *bool                  `json:"stream"`
	Name      string                 `json:"name"`
	UserID    string                 `json:"user_id"`
	KBIDs     []string               `json:"kb_ids"`
	Extra     map[string]interface{} `json:"extra"`
}

// CompletionResponse represents a chat completion response
type CompletionResponse struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
}

// CompletionData represents the data in a completion response
type CompletionData struct {
	Answer      string                 `json:"answer"`
	Reference   map[string]interface{} `json:"reference"`
	AudioBinary interface{}            `json:"audio_binary"`
	ID          string                 `json:"id"`
	SessionID   string                 `json:"session_id"`
}

// AgentCompletionRequest represents an agent completion request
type AgentCompletionRequest struct {
	Query     string                   `json:"query"`
	SessionID string                   `json:"session_id"`
	Stream    *bool                    `json:"stream"`
	UserID    string                   `json:"user_id"`
	Inputs    map[string]interface{}   `json:"inputs"`
	Files     []interface{}            `json:"files"`
	Messages  []map[string]interface{} `json:"messages"`
}
type RagflowChatMessage struct {
	Event     string                 `json:"event"`
	MessageID string                 `json:"message_id"`
	CreatedAt int64                  `json:"created_at"`
	TaskID    string                 `json:"task_id"`
	Data      map[string]interface{} `json:"data"` //{"content": ""}
	SessionID string                 `json:"session_id"`
}

// RegisterSDKRoutes registers SDK routes
func RegisterSDKRoutes(r *gin.RouterGroup) {
	// Agent completion route
	r.POST("/agents/:agent_id/chat/completions", TokenRequired(), AgentChatCompletionHandler)
	r.POST("/agentbots/:agent_id/completions", TokenRequired(), AgentCompletionHandler)
	r.GET("/agentbots/:agent_id/inputs", TokenRequired(), AgentInputsHandler)
	//新增一个路由，从minio中获取文件
	r.GET("/file/:file_id", AgentFilesHandler)
}

// AgentFilesHandler handles GET /agentbots/:file_id/file
// Downloads a file from MinIO storage
func AgentFilesHandler(c *gin.Context) {
	fileID := c.Param("file_id")
	tenantID := c.GetString("tenant_id")

	if fileID == "" {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "file_id is required",
		})
		return
	}

	// Get MinIO instance
	minioClient := utils.GetRAGFlowMinio()
	if minioClient == nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "Failed to connect to storage",
		})
		return
	}

	// Use tenant_id as bucket name, file_id as object key
	bucket := tenantID
	objectKey := fileID

	// Check if file exists
	if !minioClient.ObjExist(bucket, objectKey, tenantID) {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": fmt.Sprintf("File not found: %s", fileID),
		})
		return
	}

	// Get file from MinIO
	data, err := minioClient.Get(bucket, objectKey, tenantID)
	if err != nil {
		common.Errorf("Failed to get file from MinIO: bucket=%s, key=%s, err=%v", bucket, objectKey, err)
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": fmt.Sprintf("Failed to get file: %v", err),
		})
		return
	}

	if len(data) == 0 {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": "File is empty",
		})
		return
	}

	// Determine content type based on file extension
	contentType := "application/octet-stream"
	if idx := strings.LastIndex(fileID, "."); idx >= 0 {
		ext := strings.ToLower(fileID[idx+1:])
		switch ext {
		case "png":
			contentType = "image/png"
		case "jpg", "jpeg":
			contentType = "image/jpeg"
		case "gif":
			contentType = "image/gif"
		case "webp":
			contentType = "image/webp"
		case "svg":
			contentType = "image/svg+xml"
		case "pdf":
			contentType = "application/pdf"
		case "doc":
			contentType = "application/msword"
		case "docx":
			contentType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
		case "xls":
			contentType = "application/vnd.ms-excel"
		case "xlsx":
			contentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		case "ppt":
			contentType = "application/vnd.ms-powerpoint"
		case "pptx":
			contentType = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
		case "txt":
			contentType = "text/plain"
		case "html", "htm":
			contentType = "text/html"
		case "css":
			contentType = "text/css"
		case "js":
			contentType = "application/javascript"
		case "json":
			contentType = "application/json"
		case "xml":
			contentType = "application/xml"
		case "zip":
			contentType = "application/zip"
		case "mp3":
			contentType = "audio/mpeg"
		case "mp4":
			contentType = "video/mp4"
		case "md", "markdown":
			contentType = "text/markdown"
		}
	}

	// Set response headers
	c.Header("Content-Type", contentType)
	c.Header("Content-Length", fmt.Sprintf("%d", len(data)))

	// Write file data to response
	c.Data(http.StatusOK, contentType, data)
}

// TokenRequired middleware for API token validation
func TokenRequired() gin.HandlerFunc {
	return func(c *gin.Context) {

		common.Infof("REQUEST:req=[%+v]", c.Request)
		token := c.GetHeader("Authorization")
		if token == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"code":    401,
				"message": "Authorization header required",
			})
			c.Abort()
			common.Infof("Authorization header required")
			return
		}

		// Parse Bearer token
		if len(token) > 7 && token[:7] == "Bearer " {
			token = token[7:]
		}

		// TODO: Validate token against database and get tenant_id

		tenantID := validateToken(token)
		if tenantID == "" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"code":    401,
				"message": "Invalid API token",
			})
			c.Abort()
			common.Infof("Invalid API token")
			return
		}

		c.Set("tenant_id", tenantID)
		c.Next()
	}
}

// validateToken validates the API token and returns tenant_id
func validateToken(token string) string {
	if token == "" {
		return ""
	}

	// Query api_token table to get tenant_id
	var apiToken db.APIToken
	result := db.GetDB().DB().Where("beta = ? ", token).First(&apiToken)
	if result.Error != nil {
		log.Printf("Token validation failed: %v", result.Error)
		return ""
	}

	return apiToken.TenantID
}

// AgentCompletionHandler handles POST /agents/:agent_id/completions
func AgentCompletionHandler(c *gin.Context) {
	c.Keys["Ragflow-TypeMessage-Return"] = true

	AgentChatCompletionHandler(c)
}

// AgentInputsHandler handles GET /agentbots/:agent_id/inputs
// Returns agent info: title, avatar, inputs, prologue, mode
func AgentInputsHandler(c *gin.Context) {
	agentID := c.Param("agent_id")
	tenantID := c.GetString("tenant_id")

	// Get canvas from database
	var cvs db.UserCanvas
	result := db.GetDB().DB().Where("id = ?", agentID).First(&cvs)
	if result.Error != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"code":    404,
			"message": fmt.Sprintf("Can't find agent by ID: %s", agentID),
		})
		return
	}

	// Convert DSL to JSON string
	var dsl string
	if cvs.DSL != nil {
		dslBytes, err := json.Marshal(cvs.DSL)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"code":    500,
				"message": "Failed to parse agent DSL",
			})
			return
		}
		dsl = string(dslBytes)
	} else {
		dsl = `{"components": {}}`
	}

	// Create canvas instance
	canvas, err := agent.NewCanvas(dsl, tenantID, agentID, common.GetUUID())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{
			"code":    500,
			"message": "Failed to create canvas",
		})
		return
	}

	// Get inputs from begin component
	//inputs := canvas.GetComponentInputForm("begin")

	c.JSON(http.StatusOK, gin.H{
		"code":    0,
		"message": "success",
		"data": gin.H{
			"title":    cvs.Title,
			"avatar":   cvs.Avatar,
			"inputs":   interface{}(nil),
			"prologue": canvas.GetPrologue(),
			"mode":     canvas.GetMode(),
		},
	})
}

// AgentChatCompletionHandler handles POST /agents/:agent_id/chat/completions
func AgentChatCompletionHandler(c *gin.Context) {
	agentID := c.Param("agent_id")
	tenantID := c.GetString("tenant_id")

	var req AgentCompletionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"code":    400,
			"message": "Invalid request body",
		})
		common.Infof("Invalid request body")
		return
	}

	// Default stream to true
	stream := true
	if req.Stream != nil {
		stream = *req.Stream
	}
	sessionId := req.SessionID
	if sessionId == "" {
		sessionId = common.GetUUID()
		req.SessionID = sessionId
	}
	if stream {
		// Set SSE headers
		c.Header("Content-Type", "text/event-stream; charset=utf-8")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Header("X-Accel-Buffering", "no")

		c.Stream(func(w io.Writer) bool {
			ctx := c.Request.Context()

			// Call agent completion
			eventCh := agentCompletion(ctx, tenantID, agentID, req)
			var recallTxt, recallTxtJson, allSendText, allReceivtext string
			skip := false
			skipJson := false

			for event := range eventCh {
				// Safely extract content from event with nil checks

				data, ok := event["data"].(map[string]interface{})
				if !ok {
					continue
				}

				jsonData, err := json.Marshal(data)
				if err != nil {
					continue
				}

				var chatCompletionStreamResponse openai.ChatCompletionStreamResponse
				if err := json.Unmarshal(jsonData, &chatCompletionStreamResponse); err == nil {
					if len(chatCompletionStreamResponse.Choices) == 0 {
						continue
					}
				}
				ans := chatCompletionStreamResponse.Choices[0].Delta.Content

				if ans == "" {
					continue
				}
				allReceivtext += ans
				//txt += strings.ReplaceAll(strings.ReplaceAll(ans, "\n", ""), "\r", "")
				ans = strings.ReplaceAll(ans, "```json", "")
				ans = strings.ReplaceAll(ans, "```", "")
				ans = strings.ReplaceAll(ans, "json", "")
				if ans == "" {
					continue
				}
				//图片
				ans, skip = processCitationImageID(ans, &skip, &recallTxt)
				if skip {
					continue
				}

				// json串
				ans, skipJson = processJSONBrackets(ans, &skipJson, &recallTxtJson)
				if skipJson {
					continue
				}
				//tmp["data"].(map[string]interface{})["choices"].([]map[string]interface{})[0]["delta"].(map[string]interface{})["content"] = txt.String()

				if c.Keys["Ragflow-TypeMessage-Return"] == true {
					ragflowChatMessage := RagflowChatMessage{
						Event:     "message",
						MessageID: common.GetUUID(),
						TaskID:    agentID,
						Data:      map[string]interface{}{"content": ans},
						SessionID: sessionId,
					}
					// Safely extract created timestamp
					if eventData, ok := event["data"].(map[string]interface{}); ok && eventData != nil {
						if v, ok := eventData["created"].(int64); ok {
							ragflowChatMessage.CreatedAt = v
						}
					}

					msgData, _ := json.Marshal(ragflowChatMessage)
					fmt.Fprintf(w, "data:%s\n\n", string(msgData))
					//common.Infof("RagflowChatMessage: [%s]", string(msgData))
				} else {
					//event["data"]是openai返回的流式格式，需要修改content字段修改后发送,
					ans = strings.ReplaceAll(ans, "\n", "")
					ans = strings.ReplaceAll(ans, "\r", "")
					if ans != "" {
						chatCompletionStreamResponse.Choices[0].Delta.Content = ans
						data, _ := json.Marshal(chatCompletionStreamResponse)
						allSendText += ans
						fmt.Fprintf(w, "data:%s\n\n", string(data)) //openai
						if f, ok := w.(http.Flusher); ok {
							f.Flush()
						}
					}
					if recallTxt != "" {
						citationImagePattern := regexp.MustCompile(`\[citation_image_id:\s*([^\]]+)\]`)
						if matches := citationImagePattern.FindStringSubmatch(recallTxt); len(matches) > 1 {

							chatCompletionStreamResponse.Choices[0].Delta.Content = fmt.Sprintf("</br><img src='http://192.168.1.237/v1/document/image/%s' /></br>", matches[1])
							data, _ := json.Marshal(chatCompletionStreamResponse)
							allSendText += chatCompletionStreamResponse.Choices[0].Delta.Content
							fmt.Fprintf(w, "data:%s\n\n", string(data))
							if f, ok := w.(http.Flusher); ok {
								f.Flush()
							}
							common.Infof("RECALLTXT:recallTxt=[%s]", string(data))
						}
						recallTxt = ""
					}
				}

			}

			fmt.Fprintf(w, "data:[DONE]\n\n")
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			if recallTxtJson != "" {
				redis_key := common.SYSMEMERYSPACE + sessionId
				err := utils.GetRedisDB().Set(redis_key, recallTxtJson, 30*24*time.Hour)
				if err != nil {
					common.Errorf("Redis SET failed: sessionId=%s, key=%s, err=%v", sessionId, redis_key, err)
				}
			}
			common.Infof("RESULT:sessionId=%s;sendClientTxt=[%s] ,receviedTxt=[%s]", sessionId, allSendText, allReceivtext)
			return false
		})
	} else {
		// Non-streaming
		ctx := c.Request.Context()
		eventCh := agentCompletion(ctx, tenantID, agentID, req)

		fullContent := ""
		reference := make(map[string]interface{})
		var finalAns map[string]interface{}

		for event := range eventCh {
			if eventType, ok := event["event"].(string); ok {
				if eventType == "message" {
					if data, ok := event["data"].(map[string]interface{}); ok {
						if content, ok := data["content"].(string); ok {
							fullContent += content
						}
						if ref, ok := data["reference"].(map[string]interface{}); ok {
							for k, v := range ref {
								reference[k] = v
							}
						}
					}
				}
			}
			finalAns = event
		}

		if finalAns != nil {
			if data, ok := finalAns["data"].(map[string]interface{}); ok {
				data["content"] = fullContent
				data["reference"] = reference
			}
		}

		c.JSON(http.StatusOK, gin.H{
			"code":    0,
			"message": "success",
			"data":    finalAns,
		})
	}
}

// agentCompletion performs agent-based completion using Canvas
func agentCompletion(ctx context.Context, tenantID, agentID string, req AgentCompletionRequest) <-chan map[string]interface{} {
	ch := make(chan map[string]interface{})

	go func() {
		defer close(ch)

		// Get canvas DSL from database
		var cvs db.UserCanvas
		result := db.GetDB().DB().Where("user_id = ? AND id = ?", tenantID, agentID).First(&cvs)
		if result.Error != nil {
			log.Printf("Failed to get canvas: %v", result.Error)
			ch <- map[string]interface{}{
				"event": "error",
				"data": map[string]interface{}{
					"content": "Agent not found.",
				},
			}
			return
		}

		sessionID := req.SessionID
		if req.Messages != nil {
			cvs.DSL["history"] = req.Messages
		} else {
			cvs.DSL["history"] = []map[string]interface{}{}
		}
		// Convert DSL to JSON string
		var dsl string
		if cvs.DSL != nil {
			dslBytes, err := json.Marshal(cvs.DSL)
			if err != nil {
				log.Printf("Failed to marshal DSL: %v", err)
				dsl = `{"components": {}}`
			} else {
				dsl = string(dslBytes)
			}
		} else {
			dsl = `{"components": {}}`
		}

		canvas, err := agent.NewCanvas(dsl, tenantID, agentID, sessionID)
		if err != nil {
			log.Printf("Failed to create canvas: %v", err)
			ch <- map[string]interface{}{
				"event": "error",
				"data": map[string]interface{}{
					"content":    fmt.Sprintf("**ERROR**: %v", err),
					"session_id": sessionID,
				},
			}
			return
		}
		// Ensure Inputs map is initialized before assignment
		if req.Inputs == nil {
			req.Inputs = make(map[string]interface{})
		}

		req.Inputs["session_id"] = sessionID
		common.Infof("Running canvas with Query: [%s];req=[%v]", req.Query, req)
		// Run canvas
		eventCh, err := canvas.Run(ctx, req.Query, map[string]interface{}{
			"user_id": req.UserID,
			"inputs":  req.Inputs,
			"files":   req.Files,
		})
		if err != nil {
			common.Errorf("Failed to run canvas: %v", err)
			ch <- map[string]interface{}{
				"event": "error",
				"data": map[string]interface{}{
					"content":    fmt.Sprintf("**ERROR**: %v", err),
					"session_id": sessionID,
				},
			}
			return
		}
		//_ = eventCh
		// Forward events
		for event := range eventCh {

			data := map[string]interface{}{
				"event":      event.Event,
				"session_id": sessionID,
				"data":       event.Data,
			}

			select {
			case ch <- data:
			case <-ctx.Done():
				return
			}
		}
	}()

	return ch
}

// ChatCompletionOpenAIHandler handles OpenAI-compatible chat completion
func ChatCompletionOpenAIHandler(c *gin.Context) {
	chatID := c.Param("chat_id")
	tenantID := c.GetString("tenant_id")

	var req struct {
		Model     string                   `json:"model"`
		Messages  []map[string]interface{} `json:"messages"`
		Stream    bool                     `json:"stream"`
		Reference bool                     `json:"reference"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": map[string]interface{}{
				"message": "Invalid request body",
				"type":    "invalid_request_error",
			},
		})
		return
	}

	if len(req.Messages) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": map[string]interface{}{
				"message": "You have to provide messages.",
				"type":    "invalid_request_error",
			},
		})
		return
	}

	// TODO: Implement OpenAI-compatible response format
	_ = chatID
	_ = tenantID

	response := map[string]interface{}{
		"id":      fmt.Sprintf("chatcmpl-%s", common.GetUUID()),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   req.Model,
		"choices": []map[string]interface{}{
			{
				"index": 0,
				"message": map[string]interface{}{
					"role":    "assistant",
					"content": "This is a placeholder response.",
				},
				"finish_reason": "stop",
			},
		},
		"usage": map[string]interface{}{
			"prompt_tokens":     0,
			"completion_tokens": 0,
			"total_tokens":      0,
		},
	}

	c.JSON(http.StatusOK, response)
}

// AgentCompletionOpenAIHandler handles OpenAI-compatible agent completion
func AgentCompletionOpenAIHandler(c *gin.Context) {
	agentID := c.Param("agent_id")
	tenantID := c.GetString("tenant_id")

	var req struct {
		Model    string                   `json:"model"`
		Messages []map[string]interface{} `json:"messages"`
		Stream   bool                     `json:"stream"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": map[string]interface{}{
				"message": "Invalid request body",
				"type":    "invalid_request_error",
			},
		})
		return
	}

	// TODO: Implement OpenAI-compatible agent completion
	_ = agentID
	_ = tenantID

	response := map[string]interface{}{
		"id":      fmt.Sprintf("chatcmpl-%s", common.GetUUID()),
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   req.Model,
		"choices": []map[string]interface{}{
			{
				"index": 0,
				"message": map[string]interface{}{
					"role":    "assistant",
					"content": "This is a placeholder response from agent.",
				},
				"finish_reason": "stop",
			},
		},
		"usage": map[string]interface{}{
			"prompt_tokens":     0,
			"completion_tokens": 0,
			"total_tokens":      0,
		},
	}

	c.JSON(http.StatusOK, response)
}
