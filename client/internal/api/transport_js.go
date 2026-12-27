//go:build js && wasm

package api

import "net/http"

func newPlatformHTTPClient() *http.Client {
	return &http.Client{}
}

func preparePlatformRequest(req *http.Request) {
	// Ensure browser fetch sends HttpOnly auth_token cookies.
	req.Header.Set("js.fetch:credentials", "include")
}
