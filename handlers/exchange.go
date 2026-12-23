package handlers

import (
	"context"
	"uuid"

	"portfolio-management/internal/marketsource"
	"portfolio-management/middleware"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
)

func GetExchange(router *marketsource.Router) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		pair := c.Param("pair")
		if pair == "" {
			c.JSON(consts.StatusBadRequest, map[string]string{"error": "货币对不能为空"})
			return
		}

		var userID uuid.UUID
		if user := middleware.GetUser(c); user != nil {
			userID = user.UserID
		}

		rate, err := router.ExchangeRate(userID, pair)
		if err != nil {
			writeInternalError(c, err)
			return
		}

		c.JSON(consts.StatusOK, map[string]any{"rate": rate})
	}
}
