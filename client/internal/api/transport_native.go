//go:build !js

package api

import (
	"net/http"
	"net/http/cookiejar"
	"time"
)

func newPlatformHTTPClient() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{
		Jar:     jar,
		Timeout: 30 * time.Second,
	}
}

func preparePlatformRequest(_ *http.Request) {}
