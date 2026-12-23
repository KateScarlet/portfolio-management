package handlers

import (
	"context"

	"portfolio-management/internal/scheduler"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"gorm.io/gorm"
)

func TriggerSync(db *gorm.DB, s *scheduler.PriceScheduler) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		user, portfolioID, ok := requirePortfolioAccess(db, c)
		if !ok {
			return
		}

		status, ok := s.TriggerSyncForPortfolioSync(user.UserID, portfolioID)
		if !ok {
			c.JSON(consts.StatusConflict, status)
			return
		}
		c.JSON(consts.StatusOK, status)
	}
}
