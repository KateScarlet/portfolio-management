package handlers

import (
	"context"
	"encoding/json/v2"
	"strings"
	"testing"
	"time"
	"uuid"

	"portfolio-management/db"
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/go-webauthn/webauthn/webauthn"
)

func TestOIDCIdentityKey_IsolatesIssuersAndNormalizesSlash(t *testing.T) {
	keyA := oidcIdentityKey("https://example.com", "user-123")
	keyASlash := oidcIdentityKey("https://example.com/", "user-123")
	keyB := oidcIdentityKey("https://issuer.example.com", "user-123")

	if !strings.HasPrefix(keyA, "iss:") {
		t.Fatalf("expected iss: prefix, got %q", keyA)
	}
	if len(keyA) > 200 {
		t.Fatalf("expected key length <= 200, got %d", len(keyA))
	}
	if keyA != keyASlash {
		t.Errorf("expected trailing slash normalization to produce identical key, got %q vs %q", keyA, keyASlash)
	}
	if keyA == keyB {
		t.Errorf("expected different issuers with same sub to produce distinct keys, both got %q", keyA)
	}
}

func TestOIDCConfig_RedactsAndPreservesClientSecret(t *testing.T) {
	dir := t.TempDir()
	db.SetBaseDir(dir)
	defer db.SetBaseDir("")

	cfg := &db.Config{
		OIDC: db.OIDCConfig{
			Enabled:      true,
			Issuer:       "https://issuer.example.com",
			ClientID:     "client-1",
			ClientSecret: "super-secret-value",
			RedirectURL:  "http://localhost:3000/api/auth/oidc/callback",
		},
	}

	// GET must never return plaintext clientSecret
	getCtx := app.NewContext(1)
	getCtx.Request.SetRequestURI("/api/oidc/config")
	getCtx.Request.Header.SetMethod("GET")
	GetOIDCConfig(cfg)(context.Background(), getCtx)
	if getCtx.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", getCtx.Response.StatusCode(), string(getCtx.Response.Body()))
	}
	var getResp map[string]any
	if err := json.Unmarshal(getCtx.Response.Body(), &getResp); err != nil {
		t.Fatal(err)
	}
	if getResp["clientSecret"] != "" {
		t.Errorf("expected redacted empty clientSecret, got %v", getResp["clientSecret"])
	}
	if getResp["hasClientSecret"] != true {
		t.Errorf("expected hasClientSecret=true, got %v", getResp["hasClientSecret"])
	}

	// PUT with empty clientSecret must preserve stored secret and still redact response
	putCtx := authReq("PUT", "/api/oidc/config", map[string]any{
		"issuer":       "https://example.com",
		"clientSecret": "",
	})
	UpdateOIDCConfig(cfg)(context.Background(), putCtx)
	if putCtx.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", putCtx.Response.StatusCode(), string(putCtx.Response.Body()))
	}
	if got := cfg.GetOIDC().ClientSecret; got != "super-secret-value" {
		t.Errorf("expected existing ClientSecret to be preserved, got %q", got)
	}
	if got := cfg.GetOIDC().Issuer; got != "https://example.com" {
		t.Errorf("expected Issuer to be updated, got %q", got)
	}
	var putResp map[string]any
	if err := json.Unmarshal(putCtx.Response.Body(), &putResp); err != nil {
		t.Fatal(err)
	}
	if putResp["clientSecret"] != "" || putResp["hasClientSecret"] != true {
		t.Errorf("expected redacted response with hasClientSecret=true, got %+v", putResp)
	}

	// PUT with new non-empty clientSecret updates stored secret while redacting response
	putCtx2 := authReq("PUT", "/api/oidc/config", map[string]any{
		"clientSecret": "rotated-secret",
	})
	UpdateOIDCConfig(cfg)(context.Background(), putCtx2)
	if putCtx2.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", putCtx2.Response.StatusCode(), string(putCtx2.Response.Body()))
	}
	if got := cfg.GetOIDC().ClientSecret; got != "rotated-secret" {
		t.Errorf("expected rotated ClientSecret, got %q", got)
	}
}

func TestOIDCCallback_RequiresNonceAndPKCEVerifier(t *testing.T) {
	database := setupTestDB(t)
	cfg := &db.Config{
		OIDC: db.OIDCConfig{
			Enabled:     true,
			Issuer:      "https://issuer.example.com",
			ClientID:    "client-1",
			RedirectURL: "http://localhost:3000/api/auth/oidc/callback",
		},
	}

	c := app.NewContext(1)
	c.Request.SetRequestURI("/api/auth/oidc/callback?state=valid-state&code=auth-code")
	c.Request.Header.SetMethod("GET")
	c.Request.Header.SetCookie("oidc_state", "valid-state")

	OIDCCallback(database, cfg)(context.Background(), c)

	if c.Response.StatusCode() != 400 {
		t.Fatalf("expected 400 when nonce/verifier cookies are missing, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}
}

func TestWebAuthnConsumeSession_SingleUseAndExpiry(t *testing.T) {
	database := setupTestDB(t)

	// Single-use atomic consume
	if err := saveSession(database, "sess-once", &webauthn.SessionData{Challenge: "chal-1"}); err != nil {
		t.Fatalf("saveSession failed: %v", err)
	}
	first := consumeSession(database, "sess-once")
	if first == nil {
		t.Fatal("expected first consumeSession to return session")
	}
	if second := consumeSession(database, "sess-once"); second != nil {
		t.Fatalf("expected second consumeSession to return nil (single-use), got %+v", second)
	}

	// Expired session must return nil and be removed
	expired := models.WebAuthnSession{
		ID:        "sess-expired",
		Data:      `{"challenge":"chal-expired"}`,
		ExpiresAt: time.Now().Add(-time.Minute),
	}
	if err := database.Create(&expired).Error; err != nil {
		t.Fatalf("create expired session failed: %v", err)
	}
	if got := consumeSession(database, "sess-expired"); got != nil {
		t.Fatalf("expected expired session to return nil, got %+v", got)
	}
	var count int64
	database.Model(&models.WebAuthnSession{}).Where("id = ?", "sess-expired").Count(&count)
	if count != 0 {
		t.Errorf("expected expired session to be deleted on consume, remaining=%d", count)
	}
}

func TestWebAuthnRegisterFinish_RejectsMismatchedUser(t *testing.T) {
	database := setupTestDB(t)
	ownerID := createTestUser(t, database, "owner_wa", "user")
	attackerID := createTestUser(t, database, "attacker_wa", "user")

	cfg := &db.Config{
		WebAuthn: db.WebAuthnConfig{
			Enabled:   true,
			RPID:      "example.com",
			RPOrigins: []string{"https://example.com"},
		},
	}

	if err := saveSession(database, "reg-sess-mismatch", &webauthnRegisterSession{
		UserID: ownerID,
		SessionData: &webauthn.SessionData{
			Challenge: "chal-owner",
			UserID:    ownerID[:],
		},
		CredName: "Owner Key",
	}); err != nil {
		t.Fatalf("saveSession failed: %v", err)
	}

	c := app.NewContext(1)
	c.Request.SetRequestURI("/api/webauthn/register/finish")
	c.Request.Header.SetMethod("POST")
	c.Request.Header.SetCookie("webauthn_session", "reg-sess-mismatch")
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
		UserID:   attackerID,
		Username: "attacker_wa",
		Role:     "user",
	})

	WebAuthnRegisterFinish(database, cfg)(context.Background(), c)

	if c.Response.StatusCode() != 403 {
		t.Fatalf("expected 403 Forbidden for mismatched user, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}
	if replay := consumeSession(database, "reg-sess-mismatch"); replay != nil {
		t.Errorf("expected session to already be consumed after rejected attempt")
	}
}

func TestWebAuthnCredential_UniqueCredentialID(t *testing.T) {
	database := setupTestDB(t)
	userA := createTestUser(t, database, "wa_uniq_a", "user")
	userB := createTestUser(t, database, "wa_uniq_b", "user")

	credID := []byte("unique-credential-id-bytes")
	if err := database.Create(&models.WebAuthnCredential{
		ID:           uuid.New(),
		UserID:       userA,
		CredentialID: credID,
		PublicKey:    []byte("pk-a"),
		Name:         "Key A",
	}).Error; err != nil {
		t.Fatalf("first credential insert failed: %v", err)
	}

	err := database.Create(&models.WebAuthnCredential{
		ID:           uuid.New(),
		UserID:       userB,
		CredentialID: credID,
		PublicKey:    []byte("pk-b"),
		Name:         "Key B",
	}).Error
	if err == nil {
		t.Fatal("expected duplicate CredentialID insert to fail unique constraint")
	}
	if !isDuplicateKeyError(err) {
		t.Errorf("expected duplicate key error, got: %v", err)
	}
}
