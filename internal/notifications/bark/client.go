package bark

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultServerURL     = "https://api.day.app"
	maxResponseBodyBytes = 64 * 1024
)

var (
	// ErrInvalidServerURL is returned when a Bark server URL fails SSRF or syntax validation.
	ErrInvalidServerURL = errors.New("invalid bark server URL")
	errRedirectBlocked  = errors.New("bark server redirects are not allowed")

	// allowUnsafeTargetsForTest is an unexported hook used solely by package-internal httptest unit tests.
	allowUnsafeTargetsForTest bool

	extraDisallowedPrefixes = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),       // "This" network (RFC 1122)
		netip.MustParsePrefix("100.64.0.0/10"),   // Shared Address Space / CGNAT (RFC 6598)
		netip.MustParsePrefix("192.0.0.0/24"),    // IETF Protocol Assignments
		netip.MustParsePrefix("192.0.2.0/24"),    // TEST-NET-1
		netip.MustParsePrefix("198.18.0.0/15"),   // Benchmarking
		netip.MustParsePrefix("198.51.100.0/24"), // TEST-NET-2
		netip.MustParsePrefix("203.0.113.0/24"),  // TEST-NET-3
		netip.MustParsePrefix("240.0.0.0/4"),     // Reserved / Broadcast
		netip.MustParsePrefix("2001:db8::/32"),   // IPv6 Documentation
	}
)

type Client struct {
	deviceKey string
	serverURL string
	pushURL   string
	http      *http.Client
}

// Close releases idle HTTP connections held by this client.
func (c *Client) Close() {
	if c != nil && c.http != nil {
		c.http.CloseIdleConnections()
	}
}

type pushRequest struct {
	DeviceKey string `json:"device_key"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	Group     string `json:"group,omitempty"`
}

type pushResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func isDisallowedIP(addr netip.Addr) bool {
	if !addr.IsValid() {
		return true
	}
	addr = addr.Unmap()
	if addr.IsLoopback() ||
		addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() ||
		addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() ||
		addr.IsUnspecified() ||
		!addr.IsGlobalUnicast() {
		return true
	}
	for _, p := range extraDisallowedPrefixes {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func isDisallowedHostname(host string) bool {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if h == "" {
		return true
	}
	if h == "localhost" ||
		strings.HasSuffix(h, ".localhost") ||
		strings.HasSuffix(h, ".local") ||
		strings.HasSuffix(h, ".internal") {
		return true
	}
	return false
}

// ValidateServerURL validates and normalizes a Bark server base URL, rejecting
// non-HTTP(S) schemes, credentials, query/fragment injection, path traversal,
// and loopback/private/link-local targets.
func ValidateServerURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return defaultServerURL, nil
	}
	// Reject '?' and '#' outright (including empty trailing '#' or '?') so they can never truncate "/push".
	if strings.ContainsAny(trimmed, "?#\r\n") {
		return "", fmt.Errorf("%w: query, fragment, and control characters are not allowed", ErrInvalidServerURL)
	}

	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidServerURL, err)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "https" && scheme != "http" {
		return "", fmt.Errorf("%w: only http and https schemes are allowed", ErrInvalidServerURL)
	}
	if u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return "", fmt.Errorf("%w: userinfo, query, and fragment are not allowed", ErrInvalidServerURL)
	}

	host := u.Hostname()
	if host == "" {
		return "", fmt.Errorf("%w: missing host", ErrInvalidServerURL)
	}
	if portStr := u.Port(); portStr != "" {
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			return "", fmt.Errorf("%w: invalid port", ErrInvalidServerURL)
		}
	}

	if !allowUnsafeTargetsForTest {
		if isDisallowedHostname(host) {
			return "", fmt.Errorf("%w: private or local host is not allowed", ErrInvalidServerURL)
		}
		if addr, err := netip.ParseAddr(host); err == nil {
			if isDisallowedIP(addr) {
				return "", fmt.Errorf("%w: private or non-global IP is not allowed", ErrInvalidServerURL)
			}
		}
	}

	if strings.Contains(u.Path, "..") || strings.Contains(u.RawPath, "..") || strings.Contains(u.Path, "\\") {
		return "", fmt.Errorf("%w: invalid path", ErrInvalidServerURL)
	}
	cleanPath := strings.TrimRight(u.Path, "/")
	normalized := &url.URL{
		Scheme: scheme,
		Host:   u.Host,
		Path:   cleanPath,
	}
	return normalized.String(), nil
}

func newSafeHTTPClient() *http.Client {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		Proxy: nil, // Do not honor arbitrary proxy env that might reach internal services unexpectedly.
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if allowUnsafeTargetsForTest {
				return dialer.DialContext(ctx, network, addr)
			}
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, fmt.Errorf("%w: %w", ErrInvalidServerURL, err)
			}
			if isDisallowedHostname(host) {
				return nil, fmt.Errorf("%w: private or local host is not allowed", ErrInvalidServerURL)
			}
			if ip, err := netip.ParseAddr(host); err == nil {
				if isDisallowedIP(ip) {
					return nil, fmt.Errorf("%w: private or non-global IP is not allowed", ErrInvalidServerURL)
				}
				return dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
			}

			ipAddrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			if len(ipAddrs) == 0 {
				return nil, fmt.Errorf("%w: host resolved to no addresses", ErrInvalidServerURL)
			}

			validIPs := make([]netip.Addr, 0, len(ipAddrs))
			for _, ipAddr := range ipAddrs {
				parsed, ok := netip.AddrFromSlice(ipAddr.IP)
				if !ok || isDisallowedIP(parsed) {
					return nil, fmt.Errorf("%w: resolved to private or non-global IP", ErrInvalidServerURL)
				}
				validIPs = append(validIPs, parsed.Unmap())
			}

			var lastErr error
			for _, ip := range validIPs {
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
	}

	return &http.Client{
		Timeout:   10 * time.Second,
		Transport: transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return errRedirectBlocked
		},
	}
}

func NewClient(deviceKey, serverURL string) (*Client, error) {
	if strings.TrimSpace(deviceKey) == "" {
		return nil, fmt.Errorf("device key is required")
	}
	normalized, err := ValidateServerURL(serverURL)
	if err != nil {
		return nil, err
	}
	parsed, err := url.Parse(normalized)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidServerURL, err)
	}
	pushURL := *parsed
	pushURL.Path = strings.TrimRight(parsed.Path, "/") + "/push"

	return &Client{
		deviceKey: deviceKey,
		serverURL: normalized,
		pushURL:   pushURL.String(),
		http:      newSafeHTTPClient(),
	}, nil
}

func (c *Client) SendNotification(title, body, group string) error {
	payload := pushRequest{
		DeviceKey: c.deviceKey,
		Title:     title,
		Body:      body,
		Group:     group,
	}

	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, c.pushURL, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("failed to build bark request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		slog.Error("failed to send bark notification", "error", err)
		return fmt.Errorf("failed to send bark notification: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			slog.Error("failed to close response body", "error", err)
		}
	}()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes+1))
	if err != nil {
		return fmt.Errorf("failed to read response: %w", err)
	}
	if len(bodyBytes) > maxResponseBodyBytes {
		return fmt.Errorf("bark response body exceeds limit")
	}

	var result pushResponse
	if err := json.Unmarshal(bodyBytes, &result); err != nil {
		return fmt.Errorf("failed to parse response: %w", err)
	}

	if result.Code != 200 {
		return fmt.Errorf("bark API error: %s", result.Message)
	}

	return nil
}

func TestConnection(deviceKey, serverURL string) error {
	c, err := NewClient(deviceKey, serverURL)
	if err != nil {
		return err
	}
	return c.SendNotification("连接测试", "Bark 通知已连接成功！", "portfolio")
}
