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
	"os"
	"strings"
	"sync"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var (
	logger     *zap.Logger
	sugar      *zap.SugaredLogger
	loggerOnce sync.Once
)

// InitLogger initializes the global zap logger
// mode: "development" or "production"
func InitLogger(mode string) {
	loggerOnce.Do(func() {
		var cfg zap.Config
		if mode == "development" {
			cfg = zap.NewDevelopmentConfig()
			cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
		} else {
			cfg = zap.NewProductionConfig()
		}

		// Set output to stdout
		cfg.OutputPaths = []string{"stdout"}
		cfg.ErrorOutputPaths = []string{"stderr"}

		var err error
		logger, err = cfg.Build(zap.AddCallerSkip(1))
		if err != nil {
			// Fallback to default logger
			logger, _ = zap.NewProduction()
		}
		sugar = logger.Sugar()
	})
}

// InitLoggerWithConfig initializes the global zap logger with LogConfig
func InitLoggerWithConfig(logCfg *LogConfig) {
	loggerOnce.Do(func() {
		var cfg zap.Config

		// Determine mode
		mode := "development"
		if logCfg != nil && logCfg.Mode != "" {
			mode = logCfg.Mode
		}

		if mode == "production" {
			cfg = zap.NewProductionConfig()
		} else {
			cfg = zap.NewDevelopmentConfig()
			cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
		}

		// Apply config settings
		if logCfg != nil {
			// Set log level
			if logCfg.Level != "" {
				switch strings.ToLower(logCfg.Level) {
				case "debug":
					cfg.Level = zap.NewAtomicLevelAt(zapcore.DebugLevel)
				case "info":
					cfg.Level = zap.NewAtomicLevelAt(zapcore.InfoLevel)
				case "warn", "warning":
					cfg.Level = zap.NewAtomicLevelAt(zapcore.WarnLevel)
				case "error":
					cfg.Level = zap.NewAtomicLevelAt(zapcore.ErrorLevel)
				}
			}

			// Set encoding
			if logCfg.Encoding != "" {
				cfg.Encoding = logCfg.Encoding
			}

			// Set output paths
			if len(logCfg.OutputPaths) > 0 {
				cfg.OutputPaths = logCfg.OutputPaths
				cfg.ErrorOutputPaths = logCfg.OutputPaths
			} else {
				cfg.OutputPaths = []string{"stdout"}
				cfg.ErrorOutputPaths = []string{"stderr"}
			}
		} else {
			cfg.OutputPaths = []string{"stdout"}
			cfg.ErrorOutputPaths = []string{"stderr"}
		}

		var err error
		logger, err = cfg.Build(zap.AddCallerSkip(1))
		if err != nil {
			// Fallback to default logger
			logger, _ = zap.NewProduction()
		}
		sugar = logger.Sugar()
	})
}

// GetLogger returns the global zap logger
func GetLogger() *zap.Logger {
	if logger == nil {
		InitLogger(getLogMode())
	}
	return logger
}

// GetSugar returns the global sugared logger (more convenient but slightly slower)
func GetSugar() *zap.SugaredLogger {
	if sugar == nil {
		InitLogger(getLogMode())
	}
	return sugar
}

// getLogMode returns the log mode based on environment
func getLogMode() string {
	if os.Getenv("GO_ENV") == "production" {
		return "production"
	}
	return "development"
}

// Sync flushes any buffered log entries
func SyncLogger() {
	if logger != nil {
		logger.Sync()
	}
}

// Convenience functions for structured logging

// Debug logs a debug message with fields
func Debug(msg string, fields ...zap.Field) {
	GetLogger().Debug(msg, fields...)
}

// Info logs an info message with fields
func Info(msg string, fields ...zap.Field) {
	GetLogger().Info(msg, fields...)
}

// Warn logs a warning message with fields
func Warn(msg string, fields ...zap.Field) {
	GetLogger().Warn(msg, fields...)
}

// Error logs an error message with fields
func Error(msg string, fields ...zap.Field) {
	GetLogger().Error(msg, fields...)
}

// Fatal logs a fatal message and exits
func Fatal(msg string, fields ...zap.Field) {
	GetLogger().Fatal(msg, fields...)
}

// Convenience functions for printf-style logging (using SugaredLogger)

// Debugf logs a debug message with printf-style formatting
func Debugf(template string, args ...interface{}) {
	GetSugar().Debugf(template, args...)
}

// Infof logs an info message with printf-style formatting
func Infof(template string, args ...interface{}) {
	GetSugar().Infof(template, args...)
}

// Warnf logs a warning message with printf-style formatting
func Warnf(template string, args ...interface{}) {
	GetSugar().Warnf(template, args...)
}

// Errorf logs an error message with printf-style formatting
func Errorf(template string, args ...interface{}) {
	GetSugar().Errorf(template, args...)
}

// Fatalf logs a fatal message with printf-style formatting and exits
func Fatalf(template string, args ...interface{}) {
	GetSugar().Fatalf(template, args...)
}
