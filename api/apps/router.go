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

package apps

import (
	"net/http"
	"time"

	"ragflow/api/apps/sdk"

	"github.com/gin-gonic/gin"
)

// Response represents a standard API response
type Response struct {
	RetCode int         `json:"retcode"`
	RetMsg  string      `json:"retmsg"`
	Data    interface{} `json:"data,omitempty"`
}

// Success returns a success response
func Success(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Response{
		RetCode: 0,
		RetMsg:  "success",
		Data:    data,
	})
}

// Error returns an error response
func Error(c *gin.Context, code int, msg string) {
	c.JSON(http.StatusOK, Response{
		RetCode: code,
		RetMsg:  msg,
	})
}

// NewRouter creates a new Gin router
func NewRouter(debug bool) *gin.Engine {
	if !debug {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Logger())
	router.Use(gin.Recovery())
	router.Use(CORSMiddleware())

	// Health check
	router.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status": "ok",
			"time":   time.Now().Format(time.RFC3339),
		})
	})

	// API v1 routes
	// v1 := router.Group("/api/v1")
	// {

	// 	// Chat/Dialog routes
	// 	// chat := v1.Group("/chat", AuthMiddleware())
	// 	// {

	// 	// 	chat.POST("/:dialog_id/completion", ChatCompletionHandler)
	// 	// }

	// }

	// SDK API routes (for external access)
	sdkGroup := router.Group("/api/v1")
	{
		sdk.RegisterSDKRoutes(sdkGroup)
	}

	return router
}

// CORSMiddleware handles CORS
func CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}

// AuthMiddleware provides authentication
func AuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := c.GetHeader("Authorization")
		if token == "" {
			Error(c, 401, "Authorization header required")
			c.Abort()
			return
		}

		// TODO: Validate token and get user info
		// For now, just pass through
		c.Next()
	}
}
