package handlers

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"time"

	"portfolio-management/internal/backup"
	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/scheduler"
	"portfolio-management/middleware"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"gorm.io/gorm"
)

func ExportBackup(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		includeSecrets := c.Query("includeSecrets") == "true"
		archive, err := backup.ExportUserBackup(ctx, db, user.UserID, user.Username, includeSecrets)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		payload, err := json.Marshal(archive)
		if err != nil {
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		filename := fmt.Sprintf("portfolio-backup-%s.json", time.Now().Format("20060102"))
		c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		c.Data(consts.StatusOK, "application/json; charset=utf-8", payload)
	}
}

func RestoreBackup(db *gorm.DB, router *marketsource.Router, s *scheduler.PriceScheduler) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user := middleware.GetUser(c)
		if user == nil {
			c.JSON(consts.StatusUnauthorized, map[string]string{"error": "未登录"})
			return
		}

		raw := c.Request.Body()
		if len(raw) > backup.MaxBackupBytes {
			c.JSON(consts.StatusRequestEntityTooLarge, map[string]string{"error": "备份文件超过 10MB 大小限制"})
			return
		}

		var req struct {
			Mode   backup.RestoreMode `json:"mode"`
			DryRun bool               `json:"dryRun"`
			Backup *backup.BackupFile `json:"backup"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "备份 JSON 格式无效: " + err.Error()})
			return
		}

		res, err := backup.RestoreUserBackup(ctx, db, user.UserID, req.Backup, req.Mode, req.DryRun)
		if err != nil {
			var ve *backup.ValidationError
			if errors.As(err, &ve) {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": ve.Message})
				return
			}
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		if !req.DryRun {
			if router != nil {
				router.ClearUserCaches(user.UserID)
			}
			if s != nil {
				if req.Mode == backup.RestoreModeReplace {
					s.StopUser(user.UserID)
				}
				for _, pid := range res.RestoredPortfolioIDs {
					s.UpdateSchedule(user.UserID, pid)
					s.UpdateSnapshotSchedule(user.UserID, pid)
				}
			}
		}

		c.JSON(consts.StatusOK, res)
	}
}

func ExportPortfolioCSV(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		kind := c.Query("type")
		if kind == "" {
			kind = backup.CSVKindHoldings
		}

		filename, data, err := backup.ExportPortfolioCSV(ctx, db, user.UserID, portfolioID, kind)
		if err != nil {
			var ve *backup.ValidationError
			if errors.As(err, &ve) {
				c.JSON(consts.StatusBadRequest, map[string]string{"error": ve.Message})
				return
			}
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		c.Data(consts.StatusOK, "text/csv; charset=utf-8", data)
	}
}

func DownloadHoldingsCSVTemplate(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		_, _, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}
		c.Header("Content-Disposition", `attachment; filename="holdings-template.csv"`)
		c.Data(consts.StatusOK, "text/csv; charset=utf-8", backup.HoldingsCSVTemplate())
	}
}

func ImportHoldingsCSV(db *gorm.DB) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		raw := c.Request.Body()
		if len(raw) > backup.MaxCSVBytes {
			c.JSON(consts.StatusRequestEntityTooLarge, map[string]string{"error": "CSV 文件超过 5MB 大小限制"})
			return
		}

		var req struct {
			CSV                string `json:"csv"`
			DryRun             bool   `json:"dryRun"`
			AutoCreateAccounts *bool  `json:"autoCreateAccounts"`
		}
		if err := json.Unmarshal(raw, &req); err != nil {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "请求 JSON 格式无效: " + err.Error()})
			return
		}

		autoCreate := true
		if req.AutoCreateAccounts != nil {
			autoCreate = *req.AutoCreateAccounts
		}

		res, err := backup.ImportHoldingsCSV(ctx, db, user.UserID, portfolioID, req.CSV, req.DryRun, autoCreate)
		if err != nil {
			var ve *backup.ValidationError
			if errors.As(err, &ve) {
				if res != nil {
					c.JSON(consts.StatusBadRequest, map[string]any{
						"error":  ve.Message,
						"result": res,
					})
					return
				}
				c.JSON(consts.StatusBadRequest, map[string]string{"error": ve.Message})
				return
			}
			c.JSON(consts.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		c.JSON(consts.StatusOK, res)
	}
}
