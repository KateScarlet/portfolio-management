//go:build !js

package platform

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"

	"github.com/egoist/mygo"
)

var (
	memMu    sync.RWMutex
	memStore = map[string]string{}
)

func getStoragePlatform(key string) string {
	memMu.RLock()
	defer memMu.RUnlock()
	return memStore[key]
}

func setStoragePlatform(key, value string) {
	memMu.Lock()
	defer memMu.Unlock()
	if value == "" {
		delete(memStore, key)
		return
	}
	memStore[key] = value
}

func navigateOIDCPlatform(baseURL string) {
	_ = mygo.Shell.OpenExternal(strings.TrimRight(baseURL, "/") + "/api/auth/oidc")
}

func isWebAuthnSupportedPlatform() bool {
	return false
}

func authenticatePasskeyPlatform(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
	return nil, errors.New("Passkey 登录仅在浏览器端可用")
}

func registerPasskeyPlatform(_ context.Context, _ json.RawMessage) (json.RawMessage, error) {
	return nil, errors.New("Passkey 注册仅在浏览器端可用")
}
