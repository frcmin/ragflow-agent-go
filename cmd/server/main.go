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

package main

import (
	"context"
	"flag"
	"fmt"

	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"ragflow/agent/component"
	"ragflow/api/apps"
	"ragflow/api/db"
	"ragflow/common"
	"ragflow/rag/utils"
)

const banner = `
    ____   ___    ______ ______ __
   / __ \ /   |  / ____// ____// /____  _      __
  / /_/ // /| | / / __ / /_   / // __ \| | /| / /
 / _, _// ___ |/ /_/ // __/  / // /_/ /| |/ |/ /
/_/ |_|/_/  |_|\____//_/    /_/ \____/ |__/|__/

`

// Version will be set during build
var Version = "development"

func main() {
	// Parse command line flags
	versionFlag := flag.Bool("version", false, "Print version and exit")
	debugFlag := flag.Bool("debug", false, "Enable debug mode")
	initSuperuser := flag.Bool("init-superuser", false, "Initialize superuser")
	autoMigrate := flag.Bool("migrate", false, "Auto migrate database tables (only needed on first run or schema changes)")
	host := flag.String("host", "", "Server host (default from config or 0.0.0.0)")
	port := flag.String("port", "", "Server port (default from config or 9380)")
	configDir := flag.String("c", "d:/project/qnzs/ragflow/ragflow-go", "Config directory path (default: ./conf or $RAGFLOW_BASE_DIR/conf)")
	flag.Parse()
	common.Infof("configDir:%s", *configDir)
	if *versionFlag {
		common.Debugf("RAGFlow version: %s\n", Version)
		os.Exit(0)
	}

	// Set base directory from config flag if provided
	if *configDir != "" {
		os.Setenv("RAGFLOW_BASE_DIR", *configDir)
	}

	// Initialize settings and configs first (needed for logger config)
	if err := common.InitSettings(); err != nil {
		fmt.Printf("Warning: Failed to initialize settings: %v\n", err)
	}
	if err := common.InitConfigs(); err != nil {
		fmt.Printf("Warning: Failed to load configs: %v\n", err)
	}

	// Initialize logger with config
	logCfg := common.GetLogConfig()
	common.InitLoggerWithConfig(logCfg)
	defer common.SyncLogger()

	// Print banner
	common.Infof("%s", banner)
	common.Infof("RAGFlow version: %s", Version)
	common.Infof("Project base: %s", common.GetProjectBaseDirectory())
	common.Infof("Config path: %s", common.ConfRealpath(common.ServiceConf))
	if logCfg != nil {
		common.Infof("Log config: level=%s, mode=%s, encoding=%s", logCfg.Level, logCfg.Mode, logCfg.Encoding)
	}

	// Register component defaults and initialize registry
	component.RegisterDefaults()
	component.InitRegistry()

	if redisConfig := common.GetRedisConfig(); redisConfig != nil && redisConfig.Host != "" {

		common.Debugf("Using redis config: %s:%d/%s:%s", redisConfig.Host, redisConfig.Port, redisConfig.DB, redisConfig.Password)
		utils.InitRedisDB(&utils.RedisConfig{Host: redisConfig.Host, Port: redisConfig.Port, DB: redisConfig.DB, Password: redisConfig.Password})
	} else {
		common.Debugf("No redis config found, using default redis config")
		return
	}

	// Initialize MinIO client
	if minioConfig := common.GetMinioConfig(); minioConfig != nil && minioConfig.Host != "" {
		common.Infof("Initializing MinIO client: %s", minioConfig.Host)
		utils.InitMinio(&utils.MinioConfig{
			Host:     minioConfig.Host,
			User:     minioConfig.User,
			Password: minioConfig.Password,
			Secure:   false, // Default to non-secure, can be configured
		})
		common.Infof("MinIO client initialized successfully")
	} else {
		common.Warnf("No MinIO config found, using default MinIO config")
	}

	// Get MySQL config from typed config or fallback to defaults
	var dbConfig *db.Config
	if mysqlCfg := common.GetMySQLConfig(); mysqlCfg != nil && mysqlCfg.Host != "" {
		dbConfig = &db.Config{
			Host:     mysqlCfg.Host,
			Port:     mysqlCfg.Port,
			User:     mysqlCfg.User,
			Password: mysqlCfg.Password,
			Name:     mysqlCfg.Name,
			Type:     common.DatabaseType,
		}
		common.Debugf("Using MySQL config: %s:%d/%s", mysqlCfg.Host, mysqlCfg.Port, mysqlCfg.Name)
	} else {
		dbConfig = &db.Config{
			Host:     common.GetBaseConfigString("database.host", "localhost"),
			Port:     common.GetBaseConfigInt("database.port", 3306),
			User:     common.GetBaseConfigString("database.user", "root"),
			Password: common.GetBaseConfigString("database.password", ""),
			Name:     common.GetBaseConfigString("database.name", "ragflow"),
			Type:     common.DatabaseType,
		}
		common.Debugf("Using default MySQL config: %s:%d/%s", dbConfig.Host, dbConfig.Port, dbConfig.Name)
	}

	database, err := db.InitDB(dbConfig)
	if err != nil {
		common.Debugf("Failed to initialize database: %v", err)
	}
	defer database.Close()

	// Auto migrate tables (only if flag is set)
	if *autoMigrate {
		common.Infof("Running database auto-migration...")
		if err := database.AutoMigrate(
			&db.User{},
			&db.Tenant{},
			&db.UserTenant{},
			&db.Knowledgebase{},
			&db.Document{},
			&db.File{},
			&db.Dialog{},
			&db.Conversation{},
			&db.Task{},
			&db.APIToken{},
			&db.LLMFactories{},
			&db.LLM{},
			&db.TenantLLM{},
		); err != nil {
			common.Fatalf("Failed to migrate database: %v", err)
		}
		common.Debugf("Database migration completed.")
	}

	// Initialize superuser if requested
	if *initSuperuser {
		common.Debugf("Initializing superuser...")
		// TODO: Initialize superuser
	}

	// Create router
	router := apps.NewRouter(*debugFlag)

	// Determine server address from flags or config
	serverHost := *host
	serverPort := *port
	if serverHost == "" {
		if cfg := common.GetServiceConfig(); cfg != nil && cfg.Ragflow.Host != "" {
			serverHost = cfg.Ragflow.Host
		} else {
			serverHost = "0.0.0.0"
		}
	}
	if serverPort == "" {
		if cfg := common.GetServiceConfig(); cfg != nil && cfg.Ragflow.HTTPPort > 0 {
			serverPort = fmt.Sprintf("%d", cfg.Ragflow.HTTPPort)
		} else {
			serverPort = "9380"
		}
	}

	// Create server
	addr := serverHost + ":" + serverPort
	server := &http.Server{
		Addr:         addr,
		Handler:      router,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in goroutine
	go func() {
		common.Debugf("RAGFlow HTTP server starting on %s...", addr)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			common.Debugf("Server error: %v", err)
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	common.Debugf("Received interrupt signal, shutting down...")

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		common.Errorf("Server forced to shutdown: %v", err)
	}

	common.Debugf("Server stopped")
}
