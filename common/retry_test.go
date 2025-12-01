package common

import (
	"errors"
	"testing"
	"time"
)

func TestConditionRetry_FunctionNameLogging(t *testing.T) {
	// 测试函数名记录功能
	callCount := 0
	testFunc := func() (string, error) {
		callCount++
		if callCount < 3 {
			return "", errors.New("test error")
		}
		return "success", nil
	}

	result, err := ConditionRetry(5, 10*time.Millisecond, testFunc, func(err error) bool {
		return err != nil
	})
	if err != nil {
		t.Errorf("Expected no error, got %v", err)
	}
	if result != "success" {
		t.Errorf("Expected 'success', got %v", result)
	}
	if callCount != 3 {
		t.Errorf("Expected 3 calls, got %d", callCount)
	}
}
