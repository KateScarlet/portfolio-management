package middleware

import (
	"context"
	"errors"
	"strings"
	"uuid"

	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/golang-jwt/jwt/v5"
	"gorm.io/gorm"
)

type contextKey string

const UserContextKey contextKey = "user"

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
			if err := db.Select("id", "username", "role").Where("id = ?", claims.UserID).First(&user).Error; err != nil {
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

func extractToken(c *app.RequestContext) string {
	auth := string(c.GetHeader("Authorization"))
	if after, ok := strings.CutPrefix(auth, "Bearer "); ok {
		return after
	}
	return string(c.Cookie("auth_token"))
}
