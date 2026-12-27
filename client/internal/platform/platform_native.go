//go:build !js

package platform

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo"
)

var (
	memMu     sync.RWMutex
	memLoaded bool
	memStore  = map[string]string{}
)

func prefsFilePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return "", errors.New("config dir unavailable")
	}
	return filepath.Join(dir, "portfolio-management", "prefs.json"), nil
}

func ensureLoadedLocked() {
	if memLoaded {
		return
	}
	memLoaded = true
	if testing.Testing() {
		return
	}
	path, err := prefsFilePath()
	if err != nil {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var m map[string]string
	if json.Unmarshal(data, &m) == nil && m != nil {
		memStore = m
	}
}

func persistLocked() {
	if testing.Testing() {
		return
	}
	path, err := prefsFilePath()
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	data, err := json.MarshalIndent(memStore, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(path, data, 0o600)
}

func getStoragePlatform(key string) string {
	memMu.Lock()
	ensureLoadedLocked()
	v := memStore[key]
	memMu.Unlock()
	return v
}

func setStoragePlatform(key, value string) {
	memMu.Lock()
	ensureLoadedLocked()
	if value == "" {
		delete(memStore, key)
	} else {
		memStore[key] = value
	}
	persistLocked()
	memMu.Unlock()
}

func isDesktopPlatform() bool {
	return true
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
