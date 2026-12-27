package state

import (
	"context"

	"portfolio-management/client/internal/api"

	"github.com/egoist/mygo/ui"
)

// ConfirmRequest describes a destructive action requiring explicit confirmation.
type ConfirmRequest struct {
	Title       string
	Message     string
	ConfirmText string
	Danger      bool
	OnConfirm   func()
}

// P0State holds reactive state for PortfolioManager, Tags, Holdings advanced actions, sorting, ConfirmDialog, and API providers.
type P0State struct {
	// Portfolio manager
	ShowPortfolioManager *ui.Signal[bool]

	// Tag system
	Tags              *ui.Signal[[]api.Tag]
	TagTargets        *ui.Signal[[]api.PortfolioTagTarget]
	DashboardTab      *ui.Signal[string] // "assets" | "tags"
	HoldingsTagFilter      *ui.Signal[string] // "all" | "untagged" | tagID
	HoldingsAccountFilter  *ui.Signal[string] // "all" | accountID
	HoldingsCurrencyFilter *ui.Signal[string] // "all" | currency
	HoldingsPnlFilter      *ui.Signal[string] // "all" | "profit" | "loss"
	HoldingsSort           *ui.Signal[string] // "default" | "value" | "pnl" | "pnl_pct" | "cost" | "name" | "asset"
	HoldingsSortDir        *ui.Signal[string] // "desc" | "asc"
	ShowTagManager         *ui.Signal[bool]
	TagManagerTab          *ui.Signal[int] // 0: 标签管理, 1: 目标权重
	TagTargetHolding       *ui.Signal[*api.MergedHolding]

	// Holdings advanced modals
	BuyTarget       *ui.Signal[*api.MergedHolding]
	EditCostTarget  *ui.Signal[*api.MergedHolding]
	MoveTarget      *ui.Signal[*api.MergedHolding]
	ValuationTarget *ui.Signal[*api.MergedHolding]

	// API account providers
	AccountProviders *ui.Signal[[]api.AccountProvider]

	// Fund transactions & holding dividends
	ShowFundTxModal  *ui.Signal[bool]
	FundTransactions *ui.Signal[[]api.FundTransaction]
	HoldingDividends *ui.Signal[map[string][]api.Dividend]

	// Global confirmation dialog
	Confirm *ui.Signal[*ConfirmRequest]
}

func newP0State() P0State {
	return P0State{
		ShowPortfolioManager:   ui.NewSignal(false),
		Tags:                   ui.NewSignalFunc[[]api.Tag](nil, nil),
		TagTargets:             ui.NewSignalFunc[[]api.PortfolioTagTarget](nil, nil),
		DashboardTab:           ui.NewSignal("assets"),
		HoldingsTagFilter:      ui.NewSignal("all"),
		HoldingsAccountFilter:  ui.NewSignal("all"),
		HoldingsCurrencyFilter: ui.NewSignal("all"),
		HoldingsPnlFilter:      ui.NewSignal("all"),
		HoldingsSort:           ui.NewSignal("default"),
		HoldingsSortDir:        ui.NewSignal("desc"),
		ShowTagManager:         ui.NewSignal(false),
		TagManagerTab:        ui.NewSignal(0),
		TagTargetHolding:     ui.NewSignal[*api.MergedHolding](nil),
		BuyTarget:            ui.NewSignal[*api.MergedHolding](nil),
		EditCostTarget:       ui.NewSignal[*api.MergedHolding](nil),
		MoveTarget:           ui.NewSignal[*api.MergedHolding](nil),
		ValuationTarget:      ui.NewSignal[*api.MergedHolding](nil),
		AccountProviders:     ui.NewSignalFunc[[]api.AccountProvider](nil, nil),
		ShowFundTxModal:      ui.NewSignal(false),
		FundTransactions:     ui.NewSignalFunc[[]api.FundTransaction](nil, nil),
		HoldingDividends:     ui.NewSignalFunc(map[string][]api.Dividend{}, nil),
		Confirm:              ui.NewSignal[*ConfirmRequest](nil),
	}
}

func (s *AppState) AskConfirm(title, message, confirmText string, danger bool, onConfirm func()) {
	if confirmText == "" {
		confirmText = "确认"
	}
	s.P0.Confirm.Set(&ConfirmRequest{
		Title:       title,
		Message:     message,
		ConfirmText: confirmText,
		Danger:      danger,
		OnConfirm:   onConfirm,
	})
}

func (s *AppState) LoadTagsAndProviders(uiCtx *ui.Context) {
	go func() {
		ctx := context.Background()
		tags, errTags := s.Client.FetchTags(ctx)
		providers, errProv := s.Client.FetchAccountProviders(ctx)
		PostUI(uiCtx, func() {
			if errTags == nil {
				s.P0.Tags.Set(tags)
			}
			if errProv == nil {
				s.P0.AccountProviders.Set(providers)
			}
		})
	}()
}

func (s *AppState) LoadPortfolioTagTargets(uiCtx *ui.Context, portfolioID string) {
	if portfolioID == "" {
		return
	}
	go func() {
		targets, err := s.Client.FetchPortfolioTagTargets(context.Background(), portfolioID)
		if err == nil {
			PostUI(uiCtx, func() {
				s.P0.TagTargets.Set(targets)
			})
		}
	}()
}
