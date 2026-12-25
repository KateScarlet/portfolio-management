package handlers

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"portfolio-management/middleware"
	"portfolio-management/models"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// TagWithCount enriches a Tag with the number of holdings currently assigned to it.
type TagWithCount struct {
	models.Tag
	HoldingCount int64 `json:"holdingCount"`
}

func isPgUniqueViolation(err error) bool {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && pgErr.Code == "23505"
}

func parseTagIDList(raw []string) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(raw))
	seen := make(map[uuid.UUID]bool, len(raw))
	for _, s := range raw {
		parsed, err := uuid.Parse(s)
		if err != nil || parsed == uuid.Nil() {
			return nil, fmt.Errorf("无效的标签ID: %s", s)
		}
		if !seen[parsed] {
			seen[parsed] = true
			ids = append(ids, parsed)
		}
	}
	return ids, nil
}

// ListTags returns all tags owned by the current user along with holding counts.
func ListTags(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		tags, err := gorm.G[models.Tag](db).Where("user_id = ?", user.UserID).Find(ctx)
		if err != nil {
			writeInternalError(c, err)
			return
		}
		models.SortTags(tags)

		counts := make(map[uuid.UUID]int64, len(tags))
		if len(tags) > 0 {
			tagIDs := make([]uuid.UUID, len(tags))
			for i := range tags {
				tagIDs[i] = tags[i].ID
			}
			type countRow struct {
				TagID uuid.UUID `gorm:"column:tag_id"`
				Cnt   int64     `gorm:"column:cnt"`
			}
			var rows []countRow
			if err := db.WithContext(ctx).Table("holding_tags AS ht").
				Select("ht.tag_id, COUNT(*) AS cnt").
				Joins("INNER JOIN holdings h ON h.id = ht.holding_id").
				Where("ht.tag_id IN ? AND h.hidden = FALSE", tagIDs).
				Group("ht.tag_id").
				Scan(&rows).Error; err != nil {
				writeInternalError(c, err)
				return
			}
			for _, r := range rows {
				counts[r.TagID] = r.Cnt
			}
		}

		resp := make([]TagWithCount, len(tags))
		for i := range tags {
			resp[i] = TagWithCount{
				Tag:          tags[i],
				HoldingCount: counts[tags[i].ID],
			}
		}
		c.JSON(consts.StatusOK, resp)
	}
}

// CreateTag creates a new custom tag for the authenticated user.
func CreateTag(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		var body struct {
			Name      string `json:"name"`
			GroupName string `json:"groupName"`
			Color     string `json:"color"`
			SortOrder int    `json:"sortOrder"`
		}
		if err := c.BindJSON(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		name, err := models.ValidateTagName(body.Name)
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		groupName, err := models.ValidateTagGroupName(body.GroupName)
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		color, err := models.NormalizeTagColor(body.Color)
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		var dupCount int64
		if err := db.WithContext(ctx).Model(&models.Tag{}).
			Where("user_id = ? AND LOWER(group_name) = LOWER(?) AND LOWER(name) = LOWER(?)", user.UserID, groupName, name).
			Count(&dupCount).Error; err != nil {
			writeInternalError(c, err)
			return
		}
		if dupCount > 0 {
			c.JSON(consts.StatusConflict, map[string]string{"error": "该分组下已存在同名标签"})
			return
		}

		tag := models.Tag{
			ID:        uuid.New(),
			UserID:    user.UserID,
			Name:      name,
			GroupName: groupName,
			Color:     color,
			SortOrder: body.SortOrder,
		}
		if err := db.WithContext(ctx).Create(&tag).Error; err != nil {
			if isPgUniqueViolation(err) {
				c.JSON(consts.StatusConflict, map[string]string{"error": "该分组下已存在同名标签"})
				return
			}
			writeInternalError(c, err)
			return
		}

		c.JSON(consts.StatusCreated, TagWithCount{Tag: tag, HoldingCount: 0})
	}
}

// UpdateTag updates fields on a user-owned tag.
func UpdateTag(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		tagID, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "标签不存在"})
			return
		}

		var body map[string]any
		if err := c.BindJSON(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		var updated models.Tag
		var holdingCount int64
		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("id = ? AND user_id = ?", tagID, user.UserID).
				First(&updated).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &httpError{status: consts.StatusNotFound, msg: "标签不存在"}
				}
				return err
			}

			nextName := updated.Name
			nextGroup := updated.GroupName
			nextColor := updated.Color
			nextSort := updated.SortOrder
			changed := false

			if raw, ok := body["name"]; ok {
				s, ok := raw.(string)
				if !ok {
					return &httpError{status: consts.StatusBadRequest, msg: "无效的标签名称"}
				}
				val, err := models.ValidateTagName(s)
				if err != nil {
					return &httpError{status: consts.StatusBadRequest, msg: err.Error()}
				}
				nextName = val
				changed = true
			}
			if raw, ok := body["groupName"]; ok {
				s, ok := raw.(string)
				if !ok {
					return &httpError{status: consts.StatusBadRequest, msg: "无效的分组名称"}
				}
				val, err := models.ValidateTagGroupName(s)
				if err != nil {
					return &httpError{status: consts.StatusBadRequest, msg: err.Error()}
				}
				nextGroup = val
				changed = true
			}
			if raw, ok := body["color"]; ok {
				s, ok := raw.(string)
				if !ok {
					return &httpError{status: consts.StatusBadRequest, msg: "无效的颜色格式"}
				}
				val, err := models.NormalizeTagColor(s)
				if err != nil {
					return &httpError{status: consts.StatusBadRequest, msg: err.Error()}
				}
				nextColor = val
				changed = true
			}
			if raw, ok := body["sortOrder"]; ok {
				dec, err := parseDecimalAny(raw)
				if err != nil || !dec.IsInteger() {
					return &httpError{status: consts.StatusBadRequest, msg: "无效的排序权重"}
				}
				nextSort = int(dec.IntPart())
				changed = true
			}
			if !changed {
				return &httpError{status: consts.StatusBadRequest, msg: "没有可更新的字段"}
			}

			var dupCount int64
			if err := tx.Model(&models.Tag{}).
				Where("user_id = ? AND id != ? AND LOWER(group_name) = LOWER(?) AND LOWER(name) = LOWER(?)", user.UserID, tagID, nextGroup, nextName).
				Count(&dupCount).Error; err != nil {
				return err
			}
			if dupCount > 0 {
				return &httpError{status: consts.StatusConflict, msg: "该分组下已存在同名标签"}
			}

			updated.Name = nextName
			updated.GroupName = nextGroup
			updated.Color = nextColor
			updated.SortOrder = nextSort
			if err := tx.Model(&updated).Updates(map[string]any{
				"name":       nextName,
				"group_name": nextGroup,
				"color":      nextColor,
				"sort_order": nextSort,
			}).Error; err != nil {
				if isPgUniqueViolation(err) {
					return &httpError{status: consts.StatusConflict, msg: "该分组下已存在同名标签"}
				}
				return err
			}

			if err := tx.Table("holding_tags AS ht").
				Joins("INNER JOIN holdings h ON h.id = ht.holding_id").
				Where("ht.tag_id = ? AND h.hidden = FALSE", tagID).
				Count(&holdingCount).Error; err != nil {
				return err
			}
			return nil
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		c.JSON(consts.StatusOK, TagWithCount{Tag: updated, HoldingCount: holdingCount})
	}
}

// DeleteTag removes a tag and cleans up its holding associations and portfolio targets.
func DeleteTag(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		tagID, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "标签不存在"})
			return
		}

		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var tag models.Tag
			if err := tx.Where("id = ? AND user_id = ?", tagID, user.UserID).First(&tag).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &httpError{status: consts.StatusNotFound, msg: "标签不存在"}
				}
				return err
			}
			if err := tx.Where("tag_id = ?", tagID).Delete(&models.HoldingTag{}).Error; err != nil {
				return err
			}
			if err := tx.Where("tag_id = ? AND user_id = ?", tagID, user.UserID).Delete(&models.PortfolioTagTarget{}).Error; err != nil {
				return err
			}
			return tx.Delete(&tag).Error
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		c.JSON(consts.StatusOK, map[string]bool{"success": true})
	}
}

// SetHoldingTags replaces the tag list on a holding (allowed for both manual and API-managed holdings).
func SetHoldingTags(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		holdingID, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.JSON(consts.StatusNotFound, map[string]string{"error": "持仓不存在"})
			return
		}

		var body struct {
			TagIDs []string `json:"tagIds"`
		}
		if err := c.BindJSON(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		parsedIDs, err := parseTagIDList(body.TagIDs)
		if err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		var tags []models.Tag
		err = db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var holding models.Holding
			if err := tx.Where("id = ? AND portfolio_id = ? AND user_id = ?", holdingID, portfolioID, user.UserID).
				First(&holding).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return &httpError{status: consts.StatusNotFound, msg: "持仓不存在"}
				}
				return err
			}
			resolved, err := models.ReplaceHoldingTags(tx, user.UserID, holding.ID, parsedIDs)
			if err != nil {
				return &httpError{status: consts.StatusBadRequest, msg: err.Error()}
			}
			tags = resolved
			return nil
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}
		if tags == nil {
			tags = []models.Tag{}
		}

		c.JSON(consts.StatusOK, map[string]any{
			"holdingId": holdingID.String(),
			"tags":      tags,
		})
	}
}

// GetPortfolioTagTargets returns configured target percentages for tags in a portfolio.
func GetPortfolioTagTargets(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		targets, err := gorm.G[models.PortfolioTagTarget](db).
			Where("user_id = ? AND portfolio_id = ?", user.UserID, portfolioID).
			Find(ctx)
		if err != nil {
			writeInternalError(c, err)
			return
		}
		if targets == nil {
			targets = []models.PortfolioTagTarget{}
		}
		c.JSON(consts.StatusOK, targets)
	}
}

// SavePortfolioTagTargets replaces target percentages for tags inside a portfolio.
func SavePortfolioTagTargets(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		var body struct {
			Targets []struct {
				TagID     string `json:"tagId"`
				TargetPct any    `json:"targetPct"`
			} `json:"targets"`
		}
		if err := c.BindJSON(&body); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}

		seen := make(map[uuid.UUID]bool, len(body.Targets))
		hundred := decimal.NewFromInt(100)
		toSave := make([]models.PortfolioTagTarget, 0, len(body.Targets))
		nonZeroTagIDs := make([]uuid.UUID, 0, len(body.Targets))

		for _, entry := range body.Targets {
			tid, err := uuid.Parse(entry.TagID)
			if err != nil || tid == uuid.Nil() {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": fmt.Sprintf("无效的标签ID: %s", entry.TagID)})
				return
			}
			if seen[tid] {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": "存在重复的标签目标配置"})
				return
			}
			seen[tid] = true

			pct, err := parseDecimalAny(entry.TargetPct)
			if err != nil {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": "目标占比格式无效"})
				return
			}
			if pct.IsNegative() || pct.GreaterThan(hundred) {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": "目标占比必须在 0 到 100 之间"})
				return
			}
			if pct.IsZero() {
				continue
			}
			nonZeroTagIDs = append(nonZeroTagIDs, tid)
			toSave = append(toSave, models.PortfolioTagTarget{
				PortfolioID: portfolioID,
				TagID:       tid,
				UserID:      user.UserID,
				TargetPct:   pct,
			})
		}

		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			if len(nonZeroTagIDs) > 0 {
				var count int64
				if err := tx.Model(&models.Tag{}).
					Where("user_id = ? AND id IN ?", user.UserID, nonZeroTagIDs).
					Count(&count).Error; err != nil {
					return err
				}
				if int(count) != len(nonZeroTagIDs) {
					return &httpError{status: consts.StatusBadRequest, msg: "包含不存在或无权限的标签"}
				}
			}

			if err := tx.Where("user_id = ? AND portfolio_id = ?", user.UserID, portfolioID).
				Delete(&models.PortfolioTagTarget{}).Error; err != nil {
				return err
			}
			if len(toSave) > 0 {
				if err := tx.Create(&toSave).Error; err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			writeHTTPError(c, err)
			return
		}

		c.JSON(consts.StatusOK, toSave)
	}
}
