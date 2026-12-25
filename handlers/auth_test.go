package handlers

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"testing"
	"time"
	"uuid"

	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/route/param"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func createTestUser(t *testing.T, db *gorm.DB, username, role string) uuid.UUID {
	t.Helper()
	err := CreateUserForSetup(db, username, "password123", role)
	if err != nil {
		t.Fatal(err)
	}
	var user models.User
	db.Where("username = ?", username).First(&user)
	return user.ID
}

func jsonBody(body any) []byte {
	b, _ := json.Marshal(body)
	return b
}

func authReq(method, path string, body any) *app.RequestContext {
	b := jsonBody(body)
	c := app.NewContext(1)
	c.Request.SetRequestURI(path)
	c.Request.Header.SetMethod(method)
	c.Request.Header.SetContentTypeBytes([]byte("application/json"))
	c.Request.SetBodyStream(bytes.NewReader(b), len(b))
	return c
}

// --- Register ---

func TestRegister_Success(t *testing.T) {
	db := setupTestDB(t)

	c := authReq("POST", "/api/users", map[string]string{
		"username": "newuser",
		"password": "password123",
		"role":     "user",
	})

	Register(db)(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}

	var resp map[string]any
	if err := json.Unmarshal(c.Response.Body(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp["username"] != "newuser" {
		t.Errorf("expected username 'newuser', got %v", resp["username"])
	}
	if resp["role"] != "user" {
		t.Errorf("expected role 'user', got %v", resp["role"])
	}
}

func TestRegister_ValidationAndDuplicate(t *testing.T) {
	db := setupTestDB(t)
	createTestUser(t, db, "existing", "user")

	cases := []struct {
		name     string
		username string
		password string
		want     int
	}{
		{"empty username", "", "password123", 400},
		{"short password", "newuser", "12345", 400},
		{"duplicate username", "existing", "password123", 409},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := authReq("POST", "/api/users", map[string]string{
				"username": tc.username,
				"password": tc.password,
			})
			Register(db)(context.Background(), c)
			if c.Response.StatusCode() != tc.want {
				t.Errorf("expected %d, got %d: %s", tc.want, c.Response.StatusCode(), string(c.Response.Body()))
			}
		})
	}
}

// --- Login ---

func TestLogin_Success(t *testing.T) {
	db := setupTestDB(t)
	createTestUser(t, db, "loginuser", "user")

	c := authReq("POST", "/api/auth/login", map[string]string{
		"username": "loginuser",
		"password": "password123",
	})

	Login(db, nil)(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}

	var resp map[string]any
	if err := json.Unmarshal(c.Response.Body(), &resp); err != nil {
		t.Fatal(err)
	}
	user, ok := resp["user"].(map[string]any)
	if !ok {
		t.Fatal("expected user in response")
	}
	if user["username"] != "loginuser" {
		t.Errorf("expected username 'loginuser', got %v", user["username"])
	}
}

func TestLogin_ValidationAndAuthFailures(t *testing.T) {
	db := setupTestDB(t)
	createTestUser(t, db, "loginuser2", "user")

	cases := []struct {
		name     string
		username string
		password string
		want     int
	}{
		{"wrong password", "loginuser2", "wrongpassword", 401},
		{"nonexistent user", "nobody", "password123", 401},
		{"empty credentials", "", "", 400},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := authReq("POST", "/api/auth/login", map[string]string{
				"username": tc.username,
				"password": tc.password,
			})
			Login(db, nil)(context.Background(), c)
			if c.Response.StatusCode() != tc.want {
				t.Errorf("expected %d, got %d", tc.want, c.Response.StatusCode())
			}
		})
	}
}

// --- Me ---

func TestMe_AuthStates(t *testing.T) {
	db := setupTestDB(t)
	uid := createTestUser(t, db, "meuser", "user")

	t.Run("authenticated", func(t *testing.T) {
		c := app.NewContext(1)
		c.Request.SetRequestURI("/api/auth/me")
		c.Request.Header.SetMethod("GET")
		c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
			UserID:   uid,
			Username: "meuser",
			Role:     "user",
		})
		Me(db)(context.Background(), c)
		if c.Response.StatusCode() != 200 {
			t.Fatalf("expected 200, got %d", c.Response.StatusCode())
		}
		var resp map[string]any
		if err := json.Unmarshal(c.Response.Body(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp["username"] != "meuser" {
			t.Errorf("expected 'meuser', got %v", resp["username"])
		}
	})

	t.Run("unauthenticated", func(t *testing.T) {
		c := app.NewContext(1)
		c.Request.SetRequestURI("/api/auth/me")
		Me(db)(context.Background(), c)
		if c.Response.StatusCode() != 401 {
			t.Errorf("expected 401, got %d", c.Response.StatusCode())
		}
	})
}

// --- ListUsers ---

func TestListUsers_ReturnsAll(t *testing.T) {
	db := setupTestDB(t)
	createTestUser(t, db, "user1", "user")
	createTestUser(t, db, "user2", "admin")

	c := app.NewContext(1)
	c.Request.SetRequestURI("/api/users")

	ListUsers(db)(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d", c.Response.StatusCode())
	}

	var users []map[string]any
	if err := json.Unmarshal(c.Response.Body(), &users); err != nil {
		t.Fatal(err)
	}
	if len(users) != 2 {
		t.Errorf("expected 2 users, got %d", len(users))
	}
}

// --- DeleteUser ---

func TestDeleteUser_CleansUpRelatedData(t *testing.T) {
	db := setupTestDB(t)
	uid := createTestUser(t, db, "deleteme", "user")

	portfolioID := uuid.New()
	db.Create(&models.Portfolio{ID: portfolioID, UserID: uid, Name: "Test", IsDefault: true})
	db.Create(&models.Holding{ID: uuid.New(), UserID: uid, PortfolioID: portfolioID, AssetId: "stocks", Symbol: "AAPL"})
	db.Create(&models.PortfolioRecord{ID: uuid.New(), UserID: uid, PortfolioID: portfolioID, Timestamp: time.Unix(1, 0), Assets: models.AssetMapColumn{"stocks": decimal.NewFromInt(100)}, Total: decimal.NewFromInt(100)})
	db.Create(&models.Setting{Key: "syncInterval", Value: "5", UserID: uid, PortfolioID: portfolioID})
	db.Create(&models.WebAuthnCredential{ID: uuid.New(), UserID: uid, CredentialID: []byte("test"), PublicKey: []byte("test")})

	adminID := createTestUser(t, db, "admin", "admin")

	c := app.NewContext(1)
	c.Params = param.Params{{Key: "id", Value: uid.String()}}
	c.Request.SetRequestURI("/api/users/" + uid.String())
	c.Request.Header.SetMethod("DELETE")
	c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
		UserID:   adminID,
		Username: "admin",
		Role:     "admin",
	})

	DeleteUser(db, nil)(context.Background(), c)

	if c.Response.StatusCode() != 200 {
		t.Fatalf("expected 200, got %d: %s", c.Response.StatusCode(), string(c.Response.Body()))
	}

	var userCount int64
	db.Model(&models.User{}).Where("id = ?", uid).Count(&userCount)
	if userCount != 0 {
		t.Error("expected user to be deleted")
	}

	var holdingCount int64
	db.Model(&models.Holding{}).Where("user_id = ?", uid).Count(&holdingCount)
	if holdingCount != 0 {
		t.Error("expected holdings to be deleted")
	}

	var recordCount int64
	db.Model(&models.PortfolioRecord{}).Where("user_id = ?", uid).Count(&recordCount)
	if recordCount != 0 {
		t.Error("expected records to be deleted")
	}

	var settingCount int64
	db.Model(&models.Setting{}).Where("user_id = ?", uid).Count(&settingCount)
	if settingCount != 0 {
		t.Error("expected settings to be deleted")
	}

	var credCount int64
	db.Model(&models.WebAuthnCredential{}).Where("user_id = ?", uid).Count(&credCount)
	if credCount != 0 {
		t.Error("expected webauthn credentials to be deleted")
	}
}

func TestDeleteUser_EdgeCases(t *testing.T) {
	db := setupTestDB(t)
	adminID := createTestUser(t, db, "admin", "admin")

	t.Run("cannot delete self", func(t *testing.T) {
		c := app.NewContext(1)
		c.Params = param.Params{{Key: "id", Value: adminID.String()}}
		c.Request.SetRequestURI("/api/users/" + adminID.String())
		c.Request.Header.SetMethod("DELETE")
		c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
			UserID:   adminID,
			Username: "admin",
			Role:     "admin",
		})
		DeleteUser(db, nil)(context.Background(), c)
		if c.Response.StatusCode() != 400 {
			t.Errorf("expected 400, got %d", c.Response.StatusCode())
		}
	})

	t.Run("not found", func(t *testing.T) {
		missingID := "ffffffff-ffff-ffff-ffff-ffffffffffff"
		c := app.NewContext(1)
		c.Params = param.Params{{Key: "id", Value: missingID}}
		c.Request.SetRequestURI("/api/users/" + missingID)
		c.Request.Header.SetMethod("DELETE")
		c.Set(string(middleware.UserContextKey), &middleware.JWTClaims{
			UserID:   adminID,
			Username: "admin",
			Role:     "admin",
		})
		DeleteUser(db, nil)(context.Background(), c)
		if c.Response.StatusCode() != 404 {
			t.Errorf("expected 404, got %d", c.Response.StatusCode())
		}
	})
}
