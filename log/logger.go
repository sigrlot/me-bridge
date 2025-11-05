package log

import (
	"fmt"
	"sync"
)

// 全局日志器实例
var (
	rootLogger *Logger
	once       sync.Once
)

func GetRootLogger() (*Logger, error) {
	if rootLogger == nil {
		return nil, fmt.Errorf("root logger is nil")
	}
	return rootLogger, nil
}

func SetRootLogger(logger *Logger) {
	once.Do(func() {
		rootLogger = logger
	})
}

func init() {
	// 初始化全局日志器
	logger, err := NewLogger("info", "beut", "stdout", "logs/app.log")
	if err != nil {
		panic(fmt.Sprintf("failed to initialize global logger: %v", err))
	}
	rootLogger = logger
}

// 全局便利函数
func WithComponent(component string) *Logger {
	return rootLogger.WithComponent(component)
}

func WithFields(fields ...map[string]any) *Logger {
	return rootLogger.WithFields(fields...)
}

func WithError(err error) *Logger {
	return rootLogger.WithError(err)
}

func Trace(msg string, fields ...map[string]any) {
	rootLogger.Trace(msg, fields...)
}

func Debug(msg string, fields ...map[string]any) {
	rootLogger.Debug(msg, fields...)
}

func Info(msg string, fields ...map[string]any) {
	rootLogger.Info(msg, fields...)
}

func Warn(msg string, fields ...map[string]any) {
	rootLogger.Warn(msg, fields...)
}

func Error(msg string, fields ...map[string]any) {
	rootLogger.Error(msg, fields...)
}

func Fatal(msg string, fields ...map[string]any) {
	rootLogger.Fatal(msg, fields...)
}

func Panic(msg string, fields ...map[string]any) {
	rootLogger.Panic(msg, fields...)
}
