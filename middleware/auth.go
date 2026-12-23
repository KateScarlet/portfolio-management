package middleware

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"uuid"

	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

type contextKey string

const (
	UserContextKey        contextKey = "user"
	PortfolioIDContextKey contextKey = "portfolioID"
)

type JWTClaims struct {
	UserID   uuid.UUID `json:"userId"`
	Username string    `json:"username"`
	Role     string    `json:"role"`
	jwt.RegisteredClaims
}

var JWTSecret []byte

func SetJWTSecret(secret string) {
	JWTSecret = []byte(secret)
}

func AuthRequired(dbs ...*gorm.DB) app.HandlerFunc {
	var db *gorm.DB
	if len(dbs) > 0 {
		db = dbs[0]
	}
	return func(ctx context.Context, c *app.RequestContext) {
		tokenStr := extractToken(c)
		if tokenStr == "" {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			c.Abort()
			return
		}

		claims := &JWTClaims{}
		token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
			return JWTSecret, nil
		}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
		if err != nil || !token.Valid {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "登录已过期"})
			c.Abort()
			return
		}

		if db != nil {
			var user models.User
			if err := db.WithContext(ctx).Select("id", "username", "role").Where("id = ?", claims.UserID).First(&user).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					c.JSON(consts.StatusUnauthorized, map[string]string{"error": "用户不存在或已失效"})
					c.Abort()
					return
				}
				c.JSON(consts.StatusInternalServerError, map[string]string{"error": "验证用户失败"})
				c.Abort()
				return
			}
			claims.Username = user.Username
			claims.Role = user.Role
		}

		c.Set(string(UserContextKey), claims)
		c.Next(ctx)
	}
}

func AdminRequired() app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		claims, ok := c.Get(string(UserContextKey))
		if !ok {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			c.Abort()
			return
		}
		userClaims, ok := claims.(*JWTClaims)
		if !ok || userClaims.Role != "admin" {
			c.JSON(consts.StatusForbidden, map[string]string{"error": "需要管理员权限"})
			c.Abort()
			return
		}
		c.Next(ctx)
	}
}

// PortfolioOwned verifies that the authenticated user owns the portfolio referenced by :pid
// and stores the parsed UUID on the request context.
func PortfolioOwned(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			c.Abort()
			return
		}

		portfolioID, err := uuid.Parse(c.Param("pid"))
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的组合ID"})
			c.Abort()
			return
		}

		var count int64
		if err := db.WithContext(ctx).Model(&models.Portfolio{}).Where("id = ? AND user_id = ?", portfolioID, user.UserID).Count(&count).Error; err != nil {
			slog.Error("failed to check portfolio ownership", "error", err)
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "数据库错误"})
			c.Abort()
			return
		}
		if count == 0 {
			c.JSON(consts.StatusForbidden, map[string]string{"error": "无权访问此组合"})
			c.Abort()
			return
		}

		c.Set(string(PortfolioIDContextKey), portfolioID)
		c.Next(ctx)
	}
}

func GetUser(c *app.RequestContext) *JWTClaims {
	claims, ok := c.Get(string(UserContextKey))
	if !ok {
		return nil
	}
	userClaims, ok := claims.(*JWTClaims)
	if !ok {
		return nil
	}
	return userClaims
}

func GetPortfolioID(c *app.RequestContext) (uuid.UUID, bool) {
	val, ok := c.Get(string(PortfolioIDContextKey))
	if !ok {
		return uuid.Nil(), false
	}
	pid, ok := val.(uuid.UUID)
	if !ok || pid == uuid.Nil() {
		return uuid.Nil(), false
	}
	return pid, true
}

func extractToken(c *app.RequestContext) string {
	auth := string(c.GetHeader("Authorization"))
	if after, ok := strings.CutPrefix(auth, "Bearer "); ok {
		return after
	}
	return string(c.Cookie("auth_token"))
}
