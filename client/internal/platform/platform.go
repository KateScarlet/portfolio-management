package platform

import (
	"context"
	"encoding/json"
)

// GetStorage reads a string preference value (localStorage in browser, config in desktop).
func GetStorage(key string) string {
	return getStoragePlatform(key)
}

// SetStorage stores or removes (when value is empty) a string preference value.
func SetStorage(key, value string) {
	setStoragePlatform(key, value)
}

// IsDesktop reports whether the app is running as a native desktop build (Windows/Linux/macOS) rather than js/wasm.
func IsDesktop() bool {
	return isDesktopPlatform()
}

// NavigateOIDC initiates browser OIDC redirect to /api/auth/oidc.
func NavigateOIDC(baseURL string) {
	navigateOIDCPlatform(baseURL)
}

// IsWebAuthnSupported reports whether Passkey authentication is available in the current runtime.
func IsWebAuthnSupported() bool {
	return isWebAuthnSupportedPlatform()
}

// AuthenticatePasskey invokes navigator.credentials.get in the browser and returns the
// JSON-serialized AuthenticationResponseJSON expected by /api/webauthn/login/finish.
func AuthenticatePasskey(ctx context.Context, optionsJSON json.RawMessage) (json.RawMessage, error) {
	return authenticatePasskeyPlatform(ctx, optionsJSON)
}

// DownloadBytes triggers a browser download (js/wasm) or native Save dialog (!js).
func DownloadBytes(filename, mimeType string, data []byte) error {
	return downloadBytesPlatform(filename, mimeType, data)
}

// PickTextFile prompts the user to select a local text file (CSV/JSON) and returns its name and UTF-8 content.
func PickTextFile(ctx context.Context, accept string) (name string, content string, err error) {
	return pickTextFilePlatform(ctx, accept)
}

// RegisterPasskey invokes navigator.credentials.create in the browser and returns RegistrationResponseJSON.
func RegisterPasskey(ctx context.Context, optionsJSON json.RawMessage) (json.RawMessage, error) {
	return registerPasskeyPlatform(ctx, optionsJSON)
}
