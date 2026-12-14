package cron

import (
	"testing"
	"time"
)

// TestShouldLogSkipRateLimitsPerLink 校验同一链路在限流窗口内只放行一次，窗口过后恢复放行。
func TestShouldLogSkipRateLimitsPerLink(t *testing.T) {
	// 使用零值 CronService，同时覆盖 skipLogAt 懒初始化。
	var s CronService

	if !s.shouldLogSkip("127.0.0.1:2404") {
		t.Fatal("first call should be allowed")
	}
	if s.shouldLogSkip("127.0.0.1:2404") {
		t.Fatal("second call within interval should be skipped")
	}
	if !s.shouldLogSkip("127.0.0.2:2404") {
		t.Fatal("different link should not be affected by other link")
	}

	s.skipLogAt["127.0.0.1:2404"] = time.Now().Add(-skipLogInterval - time.Second)
	if !s.shouldLogSkip("127.0.0.1:2404") {
		t.Fatal("call after interval should be allowed again")
	}
}
