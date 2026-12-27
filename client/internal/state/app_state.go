package state

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/platform"

	"github.com/egoist/mygo/ui"
	"github.com/shopspring/decimal"
)

const (
	StorageKeyPortfolioID   = "selectedPortfolioId"
	StorageKeyAccountID     = "selectedAccountId"
	StorageKeyViewMode      = "viewMode"
	StorageKeyPrivacyMode   = "privacyMode"
	StorageKeyServerURL     = "serverUrl"
	DefaultDesktopServerURL = "http://localhost:8080"
)

type ViewMode string

const (
	ViewModePortfolio ViewMode = "portfolio"
	ViewModeAccount   ViewMode = "account"
)

// AppState holds the reactive signals for the MyGo client.
type AppState struct {
	Client    *api.Client
	ServerURL *ui.Signal[string]

	// Bootstrapping & auth state
	SetupChecked *ui.Signal[bool]
	SetupMode    *ui.Signal[bool]
	AuthChecked  *ui.Signal[bool]
	User         *ui.Signal[*api.UserInfo]
	BootError    *ui.Signal[string]

	// Workspace navigation & preferences
	ViewMode         *ui.Signal[ViewMode]
	PrivacyMode      *ui.Signal[bool]
	Portfolios       *ui.Signal[[]api.Portfolio]
	CurrentPortfolio *ui.Signal[*api.Portfolio]
	Accounts         *ui.Signal[[]api.Account]
	CurrentAccount   *ui.Signal[*api.Account]
	LastSSEEvent     *ui.Signal[string]
	SSEConnected     *ui.Signal[bool]

	// Phase 2 Portfolio Data Signals
	PortfolioLoading    *ui.Signal[bool]
	Holdings            *ui.Signal[[]api.MergedHolding]
	AvailableFunds      *ui.Signal[[]api.AvailableFund]
	FundPrincipal       *ui.Signal[[]api.AvailableFund]
	ExchangeRates       *ui.Signal[map[string]string]
	Settings            *ui.Signal[api.PortfolioSettings]
	SyncStatus          *ui.Signal[api.SyncStatus]
	CardLayout          *ui.Signal[[]api.CardLayoutItem]
	EditingLayout       *ui.Signal[bool]
	LayoutSaving        *ui.Signal[bool]
	HoldingsAssetFilter *ui.Signal[string] // "all" or AssetID
	HoldingsSearch      *ui.Signal[string]
	ExpandedHoldingID   *ui.Signal[string]
	RebalanceMode       *ui.Signal[domain.RebalanceMode]
	RebalanceCashInput  *ui.Signal[string]

	// Modal triggers
	ShowAddHoldingModal *ui.Signal[bool]
	FundModalOp         *ui.Signal[string] // "", "transfer_in", "transfer_out", "transfer", "convert"
	SellTarget          *ui.Signal[*api.MergedHolding]
	DividendTarget      *ui.Signal[*api.MergedHolding]

	Phase3 Phase3State
	P0     P0State

	sseMu     sync.Mutex
	sseCancel context.CancelFunc
}

func NewAppState(client *api.Client) *AppState {
	initialViewMode := ViewModePortfolio
	if platform.GetStorage(StorageKeyViewMode) == string(ViewModeAccount) {
		initialViewMode = ViewModeAccount
	}
	initialPrivacy := platform.GetStorage(StorageKeyPrivacyMode) == "true"

	return &AppState{
		Client:              client,
		ServerURL:           ui.NewSignal(client.BaseURL()),
		SetupChecked:        ui.NewSignal(false),
		SetupMode:           ui.NewSignal(false),
		AuthChecked:         ui.NewSignal(false),
		User:                ui.NewSignal[*api.UserInfo](nil),
		BootError:           ui.NewSignal(""),
		ViewMode:            ui.NewSignal(initialViewMode),
		PrivacyMode:         ui.NewSignal(initialPrivacy),
		Portfolios:          ui.NewSignalFunc[[]api.Portfolio](nil, nil),
		CurrentPortfolio:    ui.NewSignal[*api.Portfolio](nil),
		Accounts:            ui.NewSignalFunc[[]api.Account](nil, nil),
		CurrentAccount:      ui.NewSignal[*api.Account](nil),
		LastSSEEvent:        ui.NewSignal(""),
		SSEConnected:        ui.NewSignal(false),
		PortfolioLoading:    ui.NewSignal(false),
		Holdings:            ui.NewSignalFunc[[]api.MergedHolding](nil, nil),
		AvailableFunds:      ui.NewSignalFunc[[]api.AvailableFund](nil, nil),
		FundPrincipal:       ui.NewSignalFunc[[]api.AvailableFund](nil, nil),
		ExchangeRates:       ui.NewSignalFunc(map[string]string{}, nil),
		Settings:            ui.NewSignalFunc(api.DefaultPortfolioSettings(), nil),
		SyncStatus:          ui.NewSignal(api.SyncStatus{}),
		CardLayout:          ui.NewSignalFunc(domain.DefaultCardLayout(), nil),
		EditingLayout:       ui.NewSignal(false),
		LayoutSaving:        ui.NewSignal(false),
		HoldingsAssetFilter: ui.NewSignal("all"),
		HoldingsSearch:      ui.NewSignal(""),
		ExpandedHoldingID:   ui.NewSignal(""),
		RebalanceMode:       ui.NewSignal(domain.RebalanceStandard),
		RebalanceCashInput:  ui.NewSignal(""),
		ShowAddHoldingModal: ui.NewSignal(false),
		FundModalOp:         ui.NewSignal(""),
		SellTarget:          ui.NewSignal[*api.MergedHolding](nil),
		DividendTarget:      ui.NewSignal[*api.MergedHolding](nil),
		Phase3:              newPhase3State(),
		P0:                  newP0State(),
	}
}

// PostUI safely schedules fn onto the UI thread when a window context exists.
func PostUI(ctx *ui.Context, fn func()) {
	if ctx != nil {
		ctx.Post(fn)
		return
	}
	fn()
}

// Bootstrap checks /api/setup/status and /api/auth/me in a background goroutine.
func (s *AppState) Bootstrap(uiCtx *ui.Context) {
	go func() {
		ctx := context.Background()
		status, err := s.Client.FetchSetupStatus(ctx)
		if err != nil {
			PostUI(uiCtx, func() {
				s.BootError.Set("无法连接后端服务：" + err.Error())
				s.SetupChecked.Set(true)
				s.AuthChecked.Set(true)
			})
			return
		}
		if !status.Configured {
			PostUI(uiCtx, func() {
				s.BootError.Set("")
				s.SetupMode.Set(true)
				s.SetupChecked.Set(true)
				s.AuthChecked.Set(true)
			})
			return
		}

		me, err := s.Client.FetchMe(ctx)
		if err != nil {
			PostUI(uiCtx, func() {
				s.BootError.Set("")
				s.SetupMode.Set(false)
				s.SetupChecked.Set(true)
				s.User.Set(nil)
				s.AuthChecked.Set(true)
			})
			return
		}

		userCopy := me
		PostUI(uiCtx, func() {
			s.BootError.Set("")
			s.SetupMode.Set(false)
			s.SetupChecked.Set(true)
			s.User.Set(&userCopy)
			s.AuthChecked.Set(true)
		})
		s.LoadWorkspace(uiCtx)
		s.StartSSE(uiCtx)
	}()
}

func (s *AppState) OnSetupComplete(uiCtx *ui.Context) {
	s.SetupMode.Set(false)
	s.User.Set(nil)
	s.AuthChecked.Set(true)
}

func (s *AppState) OnLoginSuccess(uiCtx *ui.Context) {
	go func() {
		me, err := s.Client.FetchMe(context.Background())
		if err != nil {
			PostUI(uiCtx, func() { s.User.Set(nil) })
			return
		}
		userCopy := me
		PostUI(uiCtx, func() {
			s.User.Set(&userCopy)
			s.AuthChecked.Set(true)
		})
		s.LoadWorkspace(uiCtx)
		s.StartSSE(uiCtx)
	}()
}

// LoadWorkspace fetches portfolios, accounts, card layout, and active portfolio data.
func (s *AppState) LoadWorkspace(uiCtx *ui.Context) {
	go func() {
		ctx := context.Background()
		portfolios, _ := s.Client.ListPortfolios(ctx)
		accounts, _ := s.Client.ListAccounts(ctx)
		layoutResp, layoutErr := s.Client.FetchCardLayout(ctx)

		savedPID := platform.GetStorage(StorageKeyPortfolioID)
		savedAID := platform.GetStorage(StorageKeyAccountID)

		var selectedPortfolio *api.Portfolio
		for i := range portfolios {
			if portfolios[i].ID == savedPID {
				p := portfolios[i]
				selectedPortfolio = &p
				break
			}
		}
		if selectedPortfolio == nil && len(portfolios) > 0 {
			for i := range portfolios {
				if portfolios[i].IsDefault {
					p := portfolios[i]
					selectedPortfolio = &p
					break
				}
			}
			if selectedPortfolio == nil {
				p := portfolios[0]
				selectedPortfolio = &p
			}
		}

		var selectedAccount *api.Account
		for i := range accounts {
			if accounts[i].ID == savedAID {
				a := accounts[i]
				selectedAccount = &a
				break
			}
		}

		normalizedLayout := domain.DefaultCardLayout()
		if layoutErr == nil && len(layoutResp.Layout) > 0 {
			normalizedLayout = domain.NormalizeCardLayout(layoutResp.Layout)
		}

		PostUI(uiCtx, func() {
			s.Portfolios.Set(portfolios)
			s.CurrentPortfolio.Set(selectedPortfolio)
			s.Accounts.Set(accounts)
			s.CurrentAccount.Set(selectedAccount)
			s.CardLayout.Set(normalizedLayout)
		})

		if selectedPortfolio != nil {
			s.LoadPortfolioData(uiCtx, selectedPortfolio.ID)
		}
		s.LoadTagsAndProviders(uiCtx)
	}()
}

// LoadPortfolioData loads settings, holdings, available funds, principal, and exchange rates for pid.
func (s *AppState) LoadPortfolioData(uiCtx *ui.Context, portfolioID string) {
	if portfolioID == "" {
		return
	}
	PostUI(uiCtx, func() { s.PortfolioLoading.Set(true) })

	go func() {
		ctx := context.Background()
		settings, err := s.Client.FetchPortfolioSettings(ctx, portfolioID)
		if err != nil {
			settings = api.DefaultPortfolioSettings()
		}
		holdings, _ := s.Client.FetchHoldings(ctx, portfolioID, settings.DisplayCurrency)
		funds, _ := s.Client.FetchAvailableFunds(ctx, portfolioID)
		principal, _ := s.Client.FetchFundPrincipal(ctx, portfolioID)

		rates := s.fetchRequiredRates(ctx, settings.DisplayCurrency, holdings, funds, principal)

		PostUI(uiCtx, func() {
			s.Settings.Set(settings)
			s.Holdings.Set(holdings)
			s.AvailableFunds.Set(funds)
			s.FundPrincipal.Set(principal)
			s.ExchangeRates.Set(rates)
			s.PortfolioLoading.Set(false)
		})
		s.LoadPortfolioAnalytics(uiCtx, portfolioID)
		s.LoadRecords(uiCtx, portfolioID)
		s.LoadPortfolioTagTargets(uiCtx, portfolioID)
	}()
}

func (s *AppState) fetchRequiredRates(
	ctx context.Context,
	displayCurrency string,
	holdings []api.MergedHolding,
	funds []api.AvailableFund,
	principal []api.AvailableFund,
) map[string]string {
	rates := map[string]string{displayCurrency: "1"}
	currencies := map[string]bool{}
	for _, h := range holdings {
		if h.Currency != "" && h.Currency != displayCurrency {
			currencies[h.Currency] = true
		}
	}
	for _, f := range funds {
		if f.Currency != "" && f.Currency != displayCurrency {
			currencies[f.Currency] = true
		}
	}
	for _, p := range principal {
		if p.Currency != "" && p.Currency != displayCurrency {
			currencies[p.Currency] = true
		}
	}
	for cur := range currencies {
		if rate, err := s.Client.FetchExchangeRate(ctx, cur+displayCurrency); err == nil && rate != "" {
			rates[cur] = rate
		}
	}
	return rates
}

// RefreshPortfolio reloads the currently selected portfolio.
func (s *AppState) RefreshPortfolio(uiCtx *ui.Context) {
	if p := s.CurrentPortfolio.Get(); p != nil {
		s.LoadPortfolioData(uiCtx, p.ID)
	}
}

func (s *AppState) TriggerSync(uiCtx *ui.Context) {
	p := s.CurrentPortfolio.Get()
	if p == nil {
		return
	}
	cur := s.SyncStatus.Get()
	cur.Syncing = true
	cur.LastSyncErr = ""
	s.SyncStatus.Set(cur)

	go func() {
		err := s.Client.TriggerSync(context.Background(), p.ID)
		if err != nil {
			PostUI(uiCtx, func() {
				st := s.SyncStatus.Get()
				st.Syncing = false
				st.LastSyncErr = err.Error()
				s.SyncStatus.Set(st)
			})
		}
	}()
}

func (s *AppState) UpdateCardLayout(uiCtx *ui.Context, next []api.CardLayoutItem) {
	normalized := domain.NormalizeCardLayout(next)
	s.CardLayout.Set(normalized)
	s.LayoutSaving.Set(true)
	go func() {
		_, _ = s.Client.UpdateCardLayout(context.Background(), normalized)
		PostUI(uiCtx, func() { s.LayoutSaving.Set(false) })
	}()
}

func (s *AppState) ResetCardLayout(uiCtx *ui.Context) {
	s.UpdateCardLayout(uiCtx, domain.DefaultCardLayout())
}

// Derived financial aggregations (pure Go shopspring/decimal, reactive when read in views).
func (s *AppState) AssetsByCategory() map[api.AssetID]decimal.Decimal {
	res := make(map[api.AssetID]decimal.Decimal, len(api.AssetOrder))
	for _, id := range api.AssetOrder {
		res[id] = decimal.Zero
	}
	displayCur := s.Settings.Get().DisplayCurrency
	rates := s.ExchangeRates.Get()
	for _, h := range s.Holdings.Get() {
		if h.Hidden {
			continue
		}
		rate := decimal.NewFromInt(1)
		if h.Currency != "" && h.Currency != displayCur {
			rawRate, ok := rates[h.Currency]
			if !ok {
				continue
			}
			rate = domain.ParseDecimal(rawRate)
			if !rate.IsPositive() {
				continue
			}
		}
		val := domain.SafeNonNegativeDecimal(h.Value).Mul(rate)
		res[h.AssetID] = res[h.AssetID].Add(val)
	}
	return res
}

func (s *AppState) TotalHoldingsDisplay() decimal.Decimal {
	total := decimal.Zero
	for _, v := range s.AssetsByCategory() {
		total = total.Add(v)
	}
	return total
}

func (s *AppState) TotalFundsDisplay() decimal.Decimal {
	displayCur := s.Settings.Get().DisplayCurrency
	rates := s.ExchangeRates.Get()
	total := decimal.Zero
	for _, f := range s.AvailableFunds.Get() {
		rate := decimal.NewFromInt(1)
		if f.Currency != "" && f.Currency != displayCur {
			rawRate, ok := rates[f.Currency]
			if !ok {
				continue
			}
			rate = domain.ParseDecimal(rawRate)
		}
		total = total.Add(domain.ParseDecimal(f.Amount).Mul(rate))
	}
	return total
}

func (s *AppState) TotalPrincipalDisplay() decimal.Decimal {
	displayCur := s.Settings.Get().DisplayCurrency
	rates := s.ExchangeRates.Get()
	total := decimal.Zero
	for _, p := range s.FundPrincipal.Get() {
		rate := decimal.NewFromInt(1)
		if p.Currency != "" && p.Currency != displayCur {
			rawRate, ok := rates[p.Currency]
			if !ok {
				continue
			}
			rate = domain.ParseDecimal(rawRate)
		}
		total = total.Add(domain.ParseDecimal(p.Amount).Mul(rate))
	}
	return total
}

func (s *AppState) SetViewMode(mode ViewMode) {
	s.ViewMode.Set(mode)
	platform.SetStorage(StorageKeyViewMode, string(mode))
}

func (s *AppState) TogglePrivacyMode() {
	next := !s.PrivacyMode.Get()
	s.PrivacyMode.Set(next)
	if next {
		platform.SetStorage(StorageKeyPrivacyMode, "true")
	} else {
		platform.SetStorage(StorageKeyPrivacyMode, "")
	}
}

func (s *AppState) SelectPortfolio(p api.Portfolio, uiCtx ...*ui.Context) {
	copyP := p
	s.CurrentPortfolio.Set(&copyP)
	s.HoldingsAssetFilter.Set("all")
	s.ExpandedHoldingID.Set("")
	platform.SetStorage(StorageKeyPortfolioID, p.ID)
	if len(uiCtx) > 0 {
		s.LoadPortfolioData(uiCtx[0], p.ID)
	}
}

func (s *AppState) Logout(uiCtx *ui.Context) {
	s.StopSSE()
	go func() {
		_ = s.Client.Logout(context.Background())
		PostUI(uiCtx, func() {
			s.User.Set(nil)
			s.Portfolios.Set(nil)
			s.CurrentPortfolio.Set(nil)
			s.Holdings.Set(nil)
			s.AvailableFunds.Set(nil)
			s.FundPrincipal.Set(nil)
			s.Accounts.Set(nil)
			s.CurrentAccount.Set(nil)
		})
	}()
}

func (s *AppState) StartSSE(uiCtx *ui.Context) {
	s.StopSSE()
	ctx, cancel := context.WithCancel(context.Background())
	s.sseMu.Lock()
	s.sseCancel = cancel
	s.sseMu.Unlock()

	s.Client.SubscribeEvents(ctx, func(ev api.SSEEvent) {
		PostUI(uiCtx, func() {
			s.applySSEEvent(uiCtx, ev)
		})
	})
}

func (s *AppState) applySSEEvent(uiCtx *ui.Context, ev api.SSEEvent) {
	if ev.Type == "connected" {
		s.SSEConnected.Set(true)
		return
	}
	if ev.Type == "disconnected" {
		s.SSEConnected.Set(false)
		return
	}

	s.LastSSEEvent.Set(ev.Type)

	if ev.Type == "account.sync.updated" || ev.Type == "account_sync_updated" {
		go func() {
			if accs, err := s.Client.ListAccounts(context.Background()); err == nil {
				PostUI(uiCtx, func() { s.Accounts.Set(accs) })
			}
			if s.ViewMode.Peek() == ViewModeAccount {
				s.LoadAccountHoldings(uiCtx)
			}
			if cur := s.CurrentPortfolio.Peek(); cur != nil {
				s.LoadPortfolioData(uiCtx, cur.ID)
			}
		}()
		return
	}

	curP := s.CurrentPortfolio.Get()
	if curP == nil || (ev.PortfolioID != "" && ev.PortfolioID != curP.ID) {
		return
	}

	switch ev.Type {
	case "sync.started", "sync_started":
		st := s.SyncStatus.Get()
		st.Syncing = true
		st.LastSyncErr = ""
		s.SyncStatus.Set(st)
	case "sync.completed", "sync_completed":
		var payload api.SyncCompletedPayload
		if json.Unmarshal(ev.Data, &payload) == nil {
			s.SyncStatus.Set(api.SyncStatus{
				Syncing:    false,
				LastSyncAt: payload.LastSyncAt,
			})
		}
	case "sync.failed", "sync_failed":
		var payload api.SyncFailedPayload
		if json.Unmarshal(ev.Data, &payload) == nil {
			st := s.SyncStatus.Get()
			st.Syncing = false
			st.LastSyncErr = payload.Error
			s.SyncStatus.Set(st)
		}
	case "price.updated", "price_updated":
		var payload api.PriceUpdatedPayload
		if json.Unmarshal(ev.Data, &payload) == nil && len(payload.Holdings) > 0 {
			s.applyPriceUpdates(payload.Holdings)
		}
	case "snapshot.failed", "snapshot_failed":
		var payload api.SyncFailedPayload
		if json.Unmarshal(ev.Data, &payload) == nil && payload.Error != "" {
			st := s.SyncStatus.Get()
			st.LastSyncErr = payload.Error
			s.SyncStatus.Set(st)
		}
	default:
		s.applyPhase3SSE(ev)
	}
}

func (s *AppState) applyPriceUpdates(updates []api.HoldingPriceUpdate) {
	cur := s.Holdings.Get()
	if len(cur) == 0 {
		return
	}
	byID := make(map[string]api.HoldingPriceUpdate, len(updates))
	bySym := make(map[string]api.HoldingPriceUpdate, len(updates))
	for _, u := range updates {
		if u.HoldingID != "" {
			byID[u.HoldingID] = u
		}
		if u.Symbol != "" {
			bySym[strings.ToUpper(u.Symbol)] = u
		}
	}

	changed := false
	next := make([]api.MergedHolding, len(cur))
	copy(next, cur)
	for i := range next {
		u, ok := byID[next[i].ID]
		if !ok && next[i].Symbol != "" {
			u, ok = bySym[strings.ToUpper(next[i].Symbol)]
		}
		if !ok {
			continue
		}
		if u.Price != "" {
			next[i].Price = u.Price
			changed = true
		}
		if u.Value != "" {
			next[i].Value = u.Value
			changed = true
		}
	}
	if changed {
		s.Holdings.Set(next)
	}
}

func (s *AppState) StopSSE() {
	s.sseMu.Lock()
	cancel := s.sseCancel
	s.sseCancel = nil
	s.sseMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// UpdateServerURL normalizes, persists, and applies a new backend server URL (used on desktop).
func (s *AppState) UpdateServerURL(uiCtx *ui.Context, raw string) {
	u := strings.TrimSpace(raw)
	if u == "" {
		u = DefaultDesktopServerURL
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "http://" + u
	}
	u = strings.TrimRight(u, "/")
	s.StopSSE()
	s.Client.SetBaseURL(u)
	s.ServerURL.Set(u)
	platform.SetStorage(StorageKeyServerURL, u)
	s.User.Set(nil)
	s.BootError.Set("")
	s.SetupChecked.Set(false)
	s.AuthChecked.Set(false)
	s.Bootstrap(uiCtx)
}

