package state

import (
	"context"
	"encoding/json"

	"portfolio-management/client/internal/api"

	"github.com/egoist/mygo/ui"
)

// Phase3State holds reactive signals for analytics, history snapshots, accounts view, and cross-portfolio summary.
type Phase3State struct {
	Records            *ui.Signal[[]api.PortfolioRecord]
	RecordsLoading     *ui.Signal[bool]
	Analytics          *ui.Signal[*api.PortfolioAnalytics]
	AnalyticsLoading   *ui.Signal[bool]
	AnalyticsRange     *ui.Signal[string] // "1M","3M","6M","YTD","1Y","ALL"
	AnalyticsBenchmark *ui.Signal[string] // "","CSI300","CSIA500","SP500","NDX","HSI"
	ChartMode          *ui.Signal[string] // "nav","value","drawdown"

	AccountHoldings        *ui.Signal[[]api.HoldingWithAccount]
	AccountHoldingsLoading *ui.Signal[bool]
	ShowAccountManager     *ui.Signal[bool]

	Summary          *ui.Signal[*api.PortfolioSummary]
	SummaryAnalytics *ui.Signal[*api.PortfolioAnalytics]
	SummaryLoading   *ui.Signal[bool]
	ShowSummaryModal *ui.Signal[bool]

	ShowSettingsModal    *ui.Signal[bool]
	ShowUserManagerModal *ui.Signal[bool]
	Users                *ui.Signal[[]api.UserInfo]
}

func newPhase3State() Phase3State {
	return Phase3State{
		Records:                ui.NewSignalFunc[[]api.PortfolioRecord](nil, nil),
		RecordsLoading:         ui.NewSignal(false),
		Analytics:              ui.NewSignal[*api.PortfolioAnalytics](nil),
		AnalyticsLoading:       ui.NewSignal(false),
		AnalyticsRange:         ui.NewSignal("ALL"),
		AnalyticsBenchmark:     ui.NewSignal(""),
		ChartMode:              ui.NewSignal("nav"),
		AccountHoldings:        ui.NewSignalFunc[[]api.HoldingWithAccount](nil, nil),
		AccountHoldingsLoading: ui.NewSignal(false),
		ShowAccountManager:     ui.NewSignal(false),
		Summary:                ui.NewSignal[*api.PortfolioSummary](nil),
		SummaryAnalytics:       ui.NewSignal[*api.PortfolioAnalytics](nil),
		SummaryLoading:         ui.NewSignal(false),
		ShowSummaryModal:       ui.NewSignal(false),
		ShowSettingsModal:      ui.NewSignal(false),
		ShowUserManagerModal:   ui.NewSignal(false),
		Users:                  ui.NewSignalFunc[[]api.UserInfo](nil, nil),
	}
}

func (s *AppState) LoadPortfolioAnalytics(uiCtx *ui.Context, portfolioID string) {
	if portfolioID == "" {
		return
	}
	rangeKey := s.Phase3.AnalyticsRange.Get()
	benchmark := s.Phase3.AnalyticsBenchmark.Get()
	currency := s.Settings.Get().DisplayCurrency

	PostUI(uiCtx, func() { s.Phase3.AnalyticsLoading.Set(true) })
	go func() {
		a, err := s.Client.FetchPortfolioAnalytics(context.Background(), portfolioID, rangeKey, currency, benchmark)
		PostUI(uiCtx, func() {
			s.Phase3.AnalyticsLoading.Set(false)
			if err == nil {
				copyA := a
				s.Phase3.Analytics.Set(&copyA)
			}
		})
	}()
}

func (s *AppState) LoadRecords(uiCtx *ui.Context, portfolioID string) {
	if portfolioID == "" {
		return
	}
	PostUI(uiCtx, func() { s.Phase3.RecordsLoading.Set(true) })
	go func() {
		recs, err := s.Client.FetchRecords(context.Background(), portfolioID, 60)
		PostUI(uiCtx, func() {
			s.Phase3.RecordsLoading.Set(false)
			if err == nil {
				s.Phase3.Records.Set(recs)
			}
		})
	}()
}

func (s *AppState) CreateSnapshot(uiCtx *ui.Context) {
	p := s.CurrentPortfolio.Get()
	if p == nil {
		return
	}
	pid := p.ID
	cur := s.Settings.Get().DisplayCurrency
	go func() {
		rec, err := s.Client.CreateRecord(context.Background(), pid, cur)
		if err != nil {
			return
		}
		PostUI(uiCtx, func() {
			prev := s.Phase3.Records.Get()
			next := make([]api.PortfolioRecord, 0, len(prev)+1)
			next = append(next, rec)
			next = append(next, prev...)
			s.Phase3.Records.Set(next)
		})
		s.LoadPortfolioAnalytics(uiCtx, pid)
	}()
}

func (s *AppState) DeleteSnapshot(uiCtx *ui.Context, recordID string) {
	p := s.CurrentPortfolio.Get()
	if p == nil {
		return
	}
	pid := p.ID
	go func() {
		if err := s.Client.DeleteRecord(context.Background(), pid, recordID); err != nil {
			return
		}
		PostUI(uiCtx, func() {
			prev := s.Phase3.Records.Get()
			next := make([]api.PortfolioRecord, 0, len(prev))
			for _, r := range prev {
				if r.ID != recordID {
					next = append(next, r)
				}
			}
			s.Phase3.Records.Set(next)
		})
		s.LoadPortfolioAnalytics(uiCtx, pid)
	}()
}

func (s *AppState) LoadAccountHoldings(uiCtx *ui.Context) {
	accountID := ""
	if acc := s.CurrentAccount.Get(); acc != nil {
		accountID = acc.ID
	}
	currency := s.Settings.Get().DisplayCurrency
	PostUI(uiCtx, func() { s.Phase3.AccountHoldingsLoading.Set(true) })
	go func() {
		list, err := s.Client.FetchAccountViewHoldings(context.Background(), currency, accountID)
		PostUI(uiCtx, func() {
			s.Phase3.AccountHoldingsLoading.Set(false)
			if err == nil {
				s.Phase3.AccountHoldings.Set(list)
			}
		})
	}()
}

func (s *AppState) OpenSummaryModal(uiCtx *ui.Context) {
	s.Phase3.ShowSummaryModal.Set(true)
	s.Phase3.SummaryLoading.Set(true)
	cur := s.Settings.Get().DisplayCurrency
	go func() {
		ctx := context.Background()
		sum, errSum := s.Client.FetchSummary(ctx, cur)
		ana, errAna := s.Client.FetchSummaryAnalytics(ctx, "ALL", cur, "")
		PostUI(uiCtx, func() {
			s.Phase3.SummaryLoading.Set(false)
			if errSum == nil {
				copySum := sum
				s.Phase3.Summary.Set(&copySum)
			}
			if errAna == nil {
				copyAna := ana
				s.Phase3.SummaryAnalytics.Set(&copyAna)
			}
		})
	}()
}

func (s *AppState) applyPhase3SSE(ev api.SSEEvent) {
	if ev.Type == "snapshot.created" || ev.Type == "snapshot_created" {
		var payload api.SnapshotCreatedPayload
		if json.Unmarshal(ev.Data, &payload) == nil && payload.Record.ID != "" {
			prev := s.Phase3.Records.Get()
			next := make([]api.PortfolioRecord, 0, len(prev)+1)
			next = append(next, payload.Record)
			next = append(next, prev...)
			s.Phase3.Records.Set(next)
		}
	}
}
