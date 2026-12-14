package usecase

import (
	"crypto/rand"
	"testing"

	"gos/internal/support/secure"
)

// 用例测试不经过 cmd/server，显式初始化仅本次测试进程使用的密钥。
func TestMain(m *testing.M) {
	secure.SetSecretKey(rand.Text())
	m.Run()
}
