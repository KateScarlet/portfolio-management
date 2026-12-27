package handlers

import (
	"context"
	"errors"
	"time"
	"uuid"

	appdb "portfolio-management/db"
	"portfolio-management/internal/scheduler"
	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const cookieMaxAge = 7 * 24 * 3600

var (
	ErrUserNotFound  = errors.New("user not found")
	passwordHashCost = bcrypt.DefaultCost
)

func setAuthCookie(c *app.RequestContext, name, value string, maxAge int, cfg *appdb.Config) {
	c.SetCookie(name, value, maxAge, "/", "", 2, cfg.IsCookieSecure(), true)
}

func isDuplicateKeyError(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
		return true
	}
	return false
}

func Login(db *gorm.DB, cfg *appdb.Config) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"` //nolint:gosec // Request body field
		}
		if err := c.BindAndValidate(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		if body.Username == "" || body.Password == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "用户名和密码不能为空"})
			return
		}

		user, err := gorm.G[models.User](db).Where("username = ?", body.Username).First(ctx)
		if err != nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "用户名或密码错误"})
			return
		}

		if err := bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(body.Password)); err != nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "用户名或密码错误"})
			return
		}

		token, err := generateToken(&user)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "生成token失败"})
			return
		}

		if err := ensureDefaultAccount(db, user.ID); err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "创建默认账户失败"})
			return
		}

		setAuthCookie(c, "auth_token", token, cookieMaxAge, cfg)
		c.JSON(consts.StatusOK, map[string]any{
			"user": map[string]any{
				"id":       user.ID,
				"username": user.Username,
				"role":     user.Role,
			},
		})
	}
}

func Logout(cfg *appdb.Config) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		setAuthCookie(c, "auth_token", "", -1, cfg)
		c.JSON(consts.StatusOK, map[string]bool{"success": true})
	}
}

func Me(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		claims := middleware.GetUser(c)
		if claims == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		user, err := gorm.G[models.User](db).Where("id = ?", claims.UserID).First(ctx)
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "用户不存在"})
			return
		}

		c.JSON(consts.StatusOK, map[string]any{
			"id":       user.ID,
			"username": user.Username,
			"role":     user.Role,
		})
	}
}

func Register(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		var body struct {
			Username string `json:"username"`
			Password string `json:"password"` //nolint:gosec // Request body field
			Role     string `json:"role"`
		}
		if err := c.BindAndValidate(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		if body.Username == "" || body.Password == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "用户名和密码不能为空"})
			return
		}

		if len(body.Password) < 6 {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "密码至少6位"})
			return
		}

		if body.Role != "user" && body.Role != "admin" {
			body.Role = "user"
		}

		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(body.Password), passwordHashCost)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": "加密密码失败"})
			return
		}

		user := models.User{
			ID:       uuid.New(),
			Username: body.Username,
			Password: string(hashedPassword),
			Role:     body.Role,
		}

		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := gorm.G[models.User](tx).Create(ctx, &user); err != nil {
				if isDuplicateKeyError(err) {
					return &httpError{status: consts.StatusConflict, msg: "用户名已存在"}
				}
				return err
			}
			if err := ensureDefaultPortfolioTx(tx, user.ID); err != nil {
				return &httpError{status: consts.StatusInternalServerError, msg: "创建默认组合失败"}
			}
			if err := ensureDefaultAccountTx(tx, user.ID); err != nil {
				return &httpError{status: consts.StatusInternalServerError, msg: "创建默认账户失败"}
			}
			return nil
		})
		if err != nil {
			if he, ok := errors.AsType[*httpError](err); ok {
				c.JSON(he.status, map[string]string{"error": he.msg})
			} else {
				c.JSON(consts.StatusInternalServerError, map[string]string{"error": "创建用户失败"})
			}
			return
		}

		c.JSON(consts.StatusOK, map[string]any{
			"id":       user.ID,
			"username": user.Username,
			"role":     user.Role,
		})
	}
}

func ListUsers(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		users, err := gorm.G[models.User](db).Find(ctx)
		if err != nil {
			writeInternalError(c, err)
			return
		}

		result := make([]map[string]any, len(users))
		for i, u := range users {
			result[i] = map[string]any{
				"id":       u.ID,
				"username": u.Username,
				"role":     u.Role,
			}
		}
		c.JSON(consts.StatusOK, result)
	}
}

func DeleteUser(db *gorm.DB, priceScheduler *scheduler.PriceScheduler, syncSchedulers ...*scheduler.AccountSyncScheduler) app.HandlerFunc {
	syncSched := firstSyncScheduler(syncSchedulers)
	return func(ctx context.Context, c *app.RequestContext) {
		idStr := c.Param("id")
		id, err := uuid.Parse(idStr)
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的用户ID"})
			return
		}

		claims := middleware.GetUser(c)
		if claims != nil && claims.UserID == id {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "不能删除自己"})
			return
		}

		var removedSyncAccountIDs []uuid.UUID
		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if _, err := gorm.G[models.HoldingTag](tx).Where("holding_id IN (SELECT id FROM holdings WHERE user_id = ?) OR tag_id IN (SELECT id FROM tags WHERE user_id = ?)", id, id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.PortfolioTagTarget](tx).Where("user_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.Tag](tx).Where("user_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.HoldingLot](tx).Where("holding_id IN (SELECT id FROM holdings WHERE user_id = ?)", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.Dividend](tx).Where("user_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.Holding](tx).Where("user_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.PortfolioRecord](tx).Where("user_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.Setting](tx).Where("user_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.AvailableFund](tx).Where("user_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.FundTransaction](tx).Where("user_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			var syncCfgs []models.AccountSyncConfig
			if err := tx.Select("account_id").Where("user_id = ?", id).Find(&syncCfgs).Error; err != nil {
				return err
			}
			for _, cfg := range syncCfgs {
				removedSyncAccountIDs = append(removedSyncAccountIDs, cfg.AccountID)
			}
			if _, err := gorm.G[models.AccountSyncConfig](tx).Where("user_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.Portfolio](tx).Where("user_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.WebAuthnCredential](tx).Where("user_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			if _, err := gorm.G[models.Account](tx).Where("user_id = ?", id).Delete(ctx); err != nil {
				return err
			}
			rows, err := gorm.G[models.User](tx).Where("id = ?", id).Delete(ctx)
			if err != nil {
				return err
			}
			if rows == 0 {
				return ErrUserNotFound
			}
			return nil
		})
		if err != nil {
			if errors.Is(err, ErrUserNotFound) {
				c.JSON(consts.StatusNotFound, map[string]string{"error": "用户不存在"})
			} else {
				writeInternalError(c, err)
			}
			return
		}

		if priceScheduler != nil {
			priceScheduler.StopUser(id)
		}
		if syncSched != nil {
			for _, aid := range removedSyncAccountIDs {
				syncSched.UnscheduleAccount(aid)
			}
		}

		c.JSON(consts.StatusOK, map[string]bool{"success": true})
	}
}

func CreateUserForSetup(db *gorm.DB, username, password, role string) error {
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(password), passwordHashCost)
	if err != nil {
		return err
	}

	user := models.User{
		ID:       uuid.New(),
		Username: username,
		Password: string(hashedPassword),
		Role:     role,
	}

	return db.Transaction(func(tx *gorm.DB) error {
		if err := gorm.G[models.User](tx).Create(context.Background(), &user); err != nil {
			return err
		}
		if err := ensureDefaultPortfolioTx(tx, user.ID); err != nil {
			return err
		}
		return ensureDefaultAccountTx(tx, user.ID)
	})
}

func lockUserForDefaults(tx *gorm.DB, userID uuid.UUID) error {
	var user models.User
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = ?", userID).First(&user).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return nil
}

func ensureDefaultAccount(db *gorm.DB, userID uuid.UUID) error {
	return db.Transaction(func(tx *gorm.DB) error {
		return ensureDefaultAccountTx(tx, userID)
	})
}

func ensureDefaultAccountTx(tx *gorm.DB, userID uuid.UUID) error {
	if err := lockUserForDefaults(tx, userID); err != nil {
		return err
	}
	var count int64
	if err := tx.Model(&models.Account{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	account := models.Account{
		ID:        uuid.New(),
		UserID:    userID,
		Name:      "默认账户",
		IsDefault: true,
	}
	ctx := context.Background()
	if err := gorm.G[models.Account](tx).Create(ctx, &account); err != nil {
		return err
	}
	if _, err := gorm.G[models.Holding](tx).Where("user_id = ? AND account_id IS NULL", userID).Update(ctx, "account_id", account.ID); err != nil {
		return err
	}
	return nil
}

func ensureDefaultPortfolioTx(tx *gorm.DB, userID uuid.UUID) error {
	if err := lockUserForDefaults(tx, userID); err != nil {
		return err
	}
	var count int64
	if err := tx.Model(&models.Portfolio{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	portfolio := models.Portfolio{
		ID:        uuid.New(),
		UserID:    userID,
		Name:      "默认组合",
		IsDefault: true,
	}
	ctx := context.Background()
	if err := gorm.G[models.Portfolio](tx).Create(ctx, &portfolio); err != nil {
		return err
	}
	if _, err := gorm.G[models.Holding](tx).Where("user_id = ? AND portfolio_id IS NULL", userID).Update(ctx, "portfolio_id", portfolio.ID); err != nil {
		return err
	}
	if _, err := gorm.G[models.PortfolioRecord](tx).Where("user_id = ? AND portfolio_id IS NULL", userID).Update(ctx, "portfolio_id", portfolio.ID); err != nil {
		return err
	}
	if _, err := gorm.G[models.Setting](tx).Where("user_id = ? AND portfolio_id IS NULL", userID).Update(ctx, "portfolio_id", portfolio.ID); err != nil {
		return err
	}
	return nil
}

func generateToken(user *models.User) (string, error) {
	claims := &middleware.JWTClaims{
		UserID:    user.ID,
		Username:  user.Username,
		Role:      user.Role,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(7 * 24 * time.Hour)),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(middleware.JWTSecret)
}
