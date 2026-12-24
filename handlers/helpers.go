package handlers

import (
	"errors"
	"log/slog"
	"strconv"
	"uuid"

	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	maxPageLimit           = 500
	internalServerErrorMsg = "服务器内部错误"
)

type httpError struct {
	status int
	msg    string
}

func (e *httpError) Error() string { return e.msg }

func writeError(c *app.RequestContext, status int, msg string) {
	c.JSON(status, map[string]string{"error": msg})
}

func writeInternalError(c *app.RequestContext, err error) {
	slog.Error("internal server error", "method", string(c.Method()), "path", string(c.Path()), "error", err)
	writeError(c, consts.StatusInternalServerError, internalServerErrorMsg)
}

func writeHTTPError(c *app.RequestContext, err error) {
	if he, ok := errors.AsType[*httpError](err); ok {
		if he.status >= consts.StatusInternalServerError {
			slog.Error("internal http error", "method", string(c.Method()), "path", string(c.Path()), "status", he.status, "error", he.msg)
		}
		writeError(c, he.status, he.msg)
		return
	}
	writeInternalError(c, err)
}

func userOwnsPortfolio(db *gorm.DB, userID, portfolioID uuid.UUID) (bool, error) {
	var count int64
	if err := db.Model(&models.Portfolio{}).Where("id = ? AND user_id = ?", portfolioID, userID).Count(&count).Error; err != nil {
		return false, err
	}
	return count > 0, nil
}

const apiAccountReadOnlyMsg = "该账户由 API 自动同步管理，不支持手工修改"

func validateAccountOwnership(tx *gorm.DB, userID, accountID uuid.UUID) error {
	if accountID == uuid.Nil() {
		return &httpError{status: consts.StatusBadRequest, msg: "账户ID不能为空"}
	}

	var account models.Account
	err := tx.Clauses(clause.Locking{Strength: "SHARE"}).First(&account, "id = ?", accountID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &httpError{status: consts.StatusBadRequest, msg: "账户不存在"}
	}
	if err != nil {
		return err
	}
	if account.UserID != userID {
		return &httpError{status: consts.StatusForbidden, msg: "无权使用此账户"}
	}
	return nil
}

func loadOwnedAccount(tx *gorm.DB, userID, accountID uuid.UUID) (*models.Account, error) {
	if accountID == uuid.Nil() {
		return nil, &httpError{status: consts.StatusBadRequest, msg: "账户ID不能为空"}
	}

	var account models.Account
	err := tx.Clauses(clause.Locking{Strength: "SHARE"}).First(&account, "id = ?", accountID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, &httpError{status: consts.StatusBadRequest, msg: "账户不存在"}
	}
	if err != nil {
		return nil, err
	}
	if account.UserID != userID {
		return nil, &httpError{status: consts.StatusForbidden, msg: "无权使用此账户"}
	}
	return &account, nil
}

func ensureManualAccount(tx *gorm.DB, userID, accountID uuid.UUID) error {
	account, err := loadOwnedAccount(tx, userID, accountID)
	if err != nil {
		return err
	}
	if account.IsAPIManaged() {
		return &httpError{status: consts.StatusForbidden, msg: apiAccountReadOnlyMsg}
	}
	return nil
}

// requirePortfolioAccess returns the authenticated user and verified portfolio ID.
// When middleware.PortfolioOwned has already run, it reuses the context value with no DB query.
// Otherwise (e.g., direct handler calls in unit tests), it parses :pid and verifies ownership.
func requirePortfolioAccess(db *gorm.DB, c *app.RequestContext) (*middleware.JWTClaims, uuid.UUID, bool) {
	user := middleware.GetUser(c)
	if user == nil {
		c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
		return nil, uuid.Nil(), false
	}

	if pid, ok := middleware.GetPortfolioID(c); ok {
		return user, pid, true
	}

	portfolioID, err := uuid.Parse(c.Param("pid"))
	if err != nil {
		c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的组合ID"})
		return nil, uuid.Nil(), false
	}
	owns, err := userOwnsPortfolio(db, user.UserID, portfolioID)
	if err != nil {
		slog.Error("failed to check portfolio ownership", "error", err)
		c.JSON(consts.StatusInternalServerError, map[string]string{"error": "数据库错误"})
		return nil, uuid.Nil(), false
	}
	if !owns {
		c.JSON(consts.StatusForbidden, map[string]string{"error": "无权访问此组合"})
		return nil, uuid.Nil(), false
	}
	return user, portfolioID, true
}

// parsePagination parses optional limit and offset query parameters.
// Empty limit returns 0 (unbounded) for backwards compatibility; limit is clamped to maxPageLimit.
func parsePagination(c *app.RequestContext) (limit, offset int, ok bool) {
	if rawLimit := c.Query("limit"); rawLimit != "" {
		v, err := strconv.Atoi(rawLimit)
		if err != nil || v <= 0 {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的 limit 参数"})
			return 0, 0, false
		}
		if v > maxPageLimit {
			v = maxPageLimit
		}
		limit = v
	}
	if rawOffset := c.Query("offset"); rawOffset != "" {
		v, err := strconv.Atoi(rawOffset)
		if err != nil || v < 0 {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "无效的 offset 参数"})
			return 0, 0, false
		}
		offset = v
	}
	return limit, offset, true
}
