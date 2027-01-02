//go:build server

package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"sync"
)

// sessionTokens 保存当前唯一有效的浏览器会话令牌，后一次解锁会替换前一次。
type sessionTokens struct {
	mu    sync.Mutex
	token string
}

func (t *sessionTokens) issue() string {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		t.clear()
		return ""
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	t.mu.Lock()
	t.token = token
	t.mu.Unlock()
	return token
}

func (t *sessionTokens) valid(token string) bool {
	if token == "" {
		return false
	}
	t.mu.Lock()
	current := t.token
	t.mu.Unlock()
	if current == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(token), []byte(current)) == 1
}

func (t *sessionTokens) clear() {
	t.mu.Lock()
	t.token = ""
	t.mu.Unlock()
}
