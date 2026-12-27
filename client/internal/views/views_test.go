package views

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"portfolio-management/client/internal/api"
	"portfolio-management/client/internal/domain"
	"portfolio-management/client/internal/state"

	"github.com/egoist/mygo/ui"
)

func TestSetupWizardFlow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/setup/complete":
			_ = json.NewEncoder(w).Encode(api.SuccessResponse{Success: true})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	app := state.NewAppState(api.NewClient(srv.URL))
	app.SetupChecked.Set(true)
	app.AuthChecked.Set(true)
	app.SetupMode.Set(true)

	tester := ui.NewTester(func() { SetupWizardView(app) }, 1024, 768)
	if !tester.HasText("初始配置") || !tester.HasText("PostgreSQL") {
		t.Fatalf("expected setup wizard step 0, texts: %v", tester.Texts())
	}
	if err := tester.Click("下一步"); err != nil {
		t.Fatalf("click next step 0: %v", err)
	}
	if !tester.HasText("数据库连接") {
		t.Fatalf("expected step 1, texts: %v", tester.Texts())
	}
	if err := tester.Click("下一步"); err != nil {
		t.Fatalf("click next step 1: %v", err)
	}
	if !tester.HasText("创建管理员账户") {
		t.Fatalf("expected step 2, texts: %v", tester.Texts())
	}
}

func TestLoginPageRendersAndValidates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/oidc/status", "/api/webauthn/status":
			_ = json.NewEncoder(w).Encode(api.FeatureStatusResponse{Enabled: false})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	app := state.NewAppState(api.NewClient(srv.URL))
	app.SetupChecked.Set(true)
	app.AuthChecked.Set(true)

	tester := ui.NewTester(func() { LoginPageView(app) }, 1024, 768)
	if !tester.HasText("投资组合管理") || !tester.HasText("登录") {
		t.Fatalf("expected login page content, texts: %v", tester.Texts())
	}
	if err := tester.Click("登录"); err != nil {
		t.Fatalf("click login: %v", err)
	}
	if !tester.HasText("请输入用户名和密码") {
		t.Fatalf("expected validation error, texts: %v", tester.Texts())
	}
}

func TestAppShellPhase2PortfolioGridAndInteractions(t *testing.T) {
	app := state.NewAppState(api.NewClient("http://127.0.0.1:0"))
	app.SetupChecked.Set(true)
	app.AuthChecked.Set(true)
	app.User.Set(&api.UserInfo{ID: "u1", Username: "kate", Role: "admin"})
	p := api.Portfolio{ID: "p1", Name: "永久组合", IsDefault: true}
	app.Portfolios.Set([]api.Portfolio{p})
	app.SelectPortfolio(p)
	app.Holdings.Set([]api.MergedHolding{
		{
			Holding: api.Holding{
				ID:       "h1",
				AssetID:  api.AssetStocks,
				Symbol:   "510300",
				Name:     "沪深300ETF",
				Currency: "CNY",
				Shares:   "10000",
				Price:    "4.00",
				Value:    "40000",
				Cost:     "35000",
			},
		},
		{
			Holding: api.Holding{
				ID:       "h2",
				AssetID:  api.AssetBonds,
				Symbol:   "511010",
				Name:     "国债ETF",
				Currency: "CNY",
				Shares:   "200",
				Price:    "100",
				Value:    "20000",
				Cost:     "19500",
			},
		},
	})
	app.AvailableFunds.Set([]api.AvailableFund{{Currency: "CNY", Amount: "10000"}})
	app.FundPrincipal.Set([]api.AvailableFund{{Currency: "CNY", Amount: "60000"}})

	tester := ui.NewTester(func() { AppShellView(app) }, 1280, 960)
	if !tester.HasText("总资产净值") || !tester.HasText("再平衡建议") || !tester.HasText("资产明细") {
		t.Fatalf("expected Phase 2 cards, texts: %v", tester.Texts())
	}
	if !tester.HasText("沪深300ETF") || !tester.HasText("¥70,000.00") {
		t.Fatalf("expected total asset ¥70,000.00 and holding 沪深300ETF, texts: %v", tester.Texts())
	}

	// Switch rebalance mode to buy-only
	if err := tester.Click("只买不卖"); err != nil {
		t.Fatalf("click buy-only mode: %v", err)
	}
	if app.RebalanceMode.Get() != domain.RebalanceBuyOnly {
		t.Fatalf("expected buy-only mode, got %s", app.RebalanceMode.Get())
	}

	// Toggle layout editing mode
	app.EditingLayout.Set(true)
	if !app.EditingLayout.Get() || !tester.HasText("恢复默认") {
		t.Fatalf("expected layout edit mode active, texts: %v", tester.Texts())
	}

	// Toggle privacy mode
	app.TogglePrivacyMode()
	if !app.PrivacyMode.Get() {
		t.Fatal("expected privacy mode enabled")
	}

	// Switch to account view
	if err := tester.Click("账户视图"); err != nil {
		t.Fatalf("click account view: %v", err)
	}
	if app.ViewMode.Get() != state.ViewModeAccount {
		t.Fatalf("expected account view mode, got %s", app.ViewMode.Get())
	}
}

func TestPhase3PerformanceHistoryAndAccountView(t *testing.T) {
	app := state.NewAppState(api.NewClient("http://127.0.0.1:0"))
	twr := 0.125
	mdd := -0.042
	sharpe := 1.45
	app.Phase3.Analytics.Set(&api.PortfolioAnalytics{
		Currency: "CNY",
		Range:    "ALL",
		Series: []api.AnalyticsSeriesPoint{
			{Date: "2026-01-01", Total: "100000", Principal: "100000", NAV: 1.0, Drawdown: 0},
			{Date: "2026-06-01", Total: "112500", Principal: "100000", NAV: 1.125, Drawdown: -0.02},
		},
		Metrics: api.AnalyticsMetrics{
			TWR:         &twr,
			MaxDrawdown: &mdd,
			SharpeRatio: &sharpe,
		},
	})
	app.Phase3.Records.Set([]api.PortfolioRecord{
		{ID: "r1", Timestamp: json.RawMessage(`"2026-06-01"`), Total: "112500", Principal: "100000", Currency: "CNY", Source: "auto"},
	})
	app.Accounts.Set([]api.Account{{ID: "a1", Name: "招商证券", ManagementType: "manual", IsDefault: true}})
	app.Phase3.AccountHoldings.Set([]api.HoldingWithAccount{
		{
			Holding:     api.Holding{ID: "h1", Symbol: "510300", Name: "沪深300ETF", Currency: "CNY", Shares: "100", Price: "4", Value: "400", Cost: "350"},
			AccountName: "招商证券",
		},
	})

	perfTester := ui.NewTester(func() { PerformanceCardView(app) }, 1200, 600)
	if !perfTester.HasText("收益走势") || !perfTester.HasText("+12.50%") || !perfTester.HasText("1.45") {
		t.Fatalf("expected performance metrics, texts: %v", perfTester.Texts())
	}
	if err := perfTester.Click("回撤"); err != nil {
		t.Fatalf("click drawdown mode: %v", err)
	}
	if app.Phase3.ChartMode.Get() != "drawdown" {
		t.Fatalf("expected drawdown chart mode, got %s", app.Phase3.ChartMode.Get())
	}

	histTester := ui.NewTester(func() { HistoryCardView(app) }, 1200, 500)
	if !histTester.HasText("历史快照") || !histTester.HasText("2026-06-01") || !histTester.HasText("自动") {
		t.Fatalf("expected history snapshot row, texts: %v", histTester.Texts())
	}

	accTester := ui.NewTester(func() { AccountViewPanel(app) }, 1200, 600)
	if !accTester.HasText("账户视图") || !accTester.HasText("招商证券") || !accTester.HasText("沪深300ETF") {
		t.Fatalf("expected account view content, texts: %v", accTester.Texts())
	}
}

func TestPhase4SettingsAndUserManagerModals(t *testing.T) {
	app := state.NewAppState(api.NewClient("http://127.0.0.1:0"))
	app.SetupChecked.Set(true)
	app.AuthChecked.Set(true)
	app.User.Set(&api.UserInfo{ID: "u1", Username: "kate", Role: "admin"})
	app.Phase3.Users.Set([]api.UserInfo{
		{ID: "u1", Username: "kate", Role: "admin"},
		{ID: "u2", Username: "bob", Role: "user"},
	})

	app.Phase3.ShowSettingsModal.Set(true)
	tester := ui.NewTester(func() { MountSettingsModal(app) }, 1280, 900)
	if !tester.HasText("系统与组合设置") || !tester.HasText("数据与备份") {
		t.Fatalf("expected settings modal content, texts: %v", tester.Texts())
	}
	if err := tester.Click("数据与备份"); err != nil {
		t.Fatalf("click backup tab: %v", err)
	}
	if !tester.HasText("导出全局备份 (JSON)") {
		t.Fatalf("expected backup export button, texts: %v", tester.Texts())
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("close settings modal: %v", err)
	}

	app.Phase3.ShowUserManagerModal.Set(true)
	userTester := ui.NewTester(func() { MountUserManagerModal(app) }, 1280, 900)
	if !userTester.HasText("bob") {
		t.Fatalf("expected user list in UserManagerModal, texts: %v", userTester.Texts())
	}
}

func TestBatch1P0PortfolioTagsAndModals(t *testing.T) {
	app := state.NewAppState(api.NewClient("http://127.0.0.1:0"))
	app.SetViewMode(state.ViewModePortfolio)
	app.SetupChecked.Set(true)
	app.AuthChecked.Set(true)
	app.User.Set(&api.UserInfo{ID: "u1", Username: "kate", Role: "admin"})
	p1 := api.Portfolio{ID: "p1", Name: "永久组合", IsDefault: true}
	p2 := api.Portfolio{ID: "p2", Name: "美股账户"}
	app.Portfolios.Set([]api.Portfolio{p1, p2})
	app.SelectPortfolio(p1)

	tag := api.Tag{ID: "t1", Name: "核心宽基", Color: "#4F46E5"}
	app.P0.Tags.Set([]api.Tag{tag})
	app.P0.TagTargets.Set([]api.PortfolioTagTarget{{TagID: "t1", TargetPct: 50}})
	app.Holdings.Set([]api.MergedHolding{
		{Holding: api.Holding{ID: "h1", AssetID: api.AssetStocks, Symbol: "510300", Name: "沪深300ETF", Currency: "CNY", Shares: "100", Price: "4", Value: "400", Cost: "350", Tags: []api.Tag{tag}}},
	})
	app.P0.AccountProviders.Set([]api.AccountProvider{
		{ID: "binance", DisplayName: "Binance", CredentialFields: []api.CredentialFieldSpec{{Key: "apiKey", Label: "API Key"}}},
	})

	tester := ui.NewTester(func() { AppShellView(app) }, 1280, 2000)
	if err := tester.Click("管理"); err != nil {
		t.Fatalf("click portfolio manager: %v", err)
	}
	if !tester.HasText("投资组合管理") || !tester.HasText("美股账户") {
		t.Fatalf("expected portfolio manager modal, texts: %v", tester.Texts())
	}
	if err := tester.Click("关闭"); err != nil {
		t.Fatalf("close portfolio manager: %v", err)
	}

	if err := tester.Click("标签透视"); err != nil {
		t.Fatalf("click tag dimension: %v", err)
	}
	if !tester.HasText("核心宽基") || !tester.HasText("目标 50%") {
		t.Fatalf("expected tag breakdown in dashboard, texts: %v", tester.Texts())
	}

	// Verify BuyModal and ConfirmDialog open properly
	if err := tester.Click("买入"); err != nil {
		t.Fatalf("click buy action: %v", err)
	}
	if !tester.HasText("加仓买入 · 沪深300ETF") {
		t.Fatalf("expected buy modal, texts: %v", tester.Texts())
	}
	if err := tester.Click("取消"); err != nil {
		t.Fatalf("close buy modal: %v", err)
	}

	if err := tester.Click("删除"); err != nil {
		t.Fatalf("click delete holding: %v", err)
	}
	if !tester.HasText("删除持仓") {
		t.Fatalf("expected confirm dialog on delete, texts: %v", tester.Texts())
	}
}

func TestBatch2P1SettingsAndSummaryAnalytics(t *testing.T) {
	app := state.NewAppState(api.NewClient("http://127.0.0.1:0"))
	app.SetViewMode(state.ViewModePortfolio)
	app.SetupChecked.Set(true)
	app.AuthChecked.Set(true)
	app.User.Set(&api.UserInfo{ID: "u1", Username: "kate", Role: "admin"})
	app.Phase3.Summary.Set(&api.PortfolioSummary{
		Total:      "150000",
		Principal:  "120000",
		Assets:     map[api.AssetID]string{api.AssetStocks: "150000"},
		Portfolios: []api.PortfolioSummaryItem{{ID: "p1", Name: "永久组合", Total: "150000", Principal: "120000"}},
	})
	twr := 0.25
	app.Phase3.SummaryAnalytics.Set(&api.PortfolioAnalytics{
		Currency: "CNY",
		Series: []api.AnalyticsSeriesPoint{
			{Date: "2026-01-01", NAV: 1.0},
			{Date: "2026-06-01", NAV: 1.25},
		},
		Metrics: api.AnalyticsMetrics{TWR: &twr},
	})
	app.Phase3.ShowSummaryModal.Set(true)

	sumTester := ui.NewTester(func() { MountSummaryModal(app) }, 1280, 900)
	if !sumTester.HasText("跨组合绩效走势") || !sumTester.HasText("+25.00%") {
		t.Fatalf("expected summary analytics chart and TWR, texts: %v", sumTester.Texts())
	}

	app.Phase3.ShowSummaryModal.Set(false)
	app.Phase3.ShowSettingsModal.Set(true)
	setTester := ui.NewTester(func() { MountSettingsModal(app) }, 1280, 900)
	if !setTester.HasText("自动快照") || !setTester.HasText("行情数据源") || !setTester.HasText("安全与 Passkey") {
		t.Fatalf("expected all 6 settings tabs, texts: %v", setTester.Texts())
	}
	if err := setTester.Click("安全与 Passkey"); err != nil {
		t.Fatalf("click security tab: %v", err)
	}
	if !setTester.HasText("管理员系统安全配置 (OIDC / WebAuthn)") {
		t.Fatalf("expected admin OIDC/WebAuthn config section, texts: %v", setTester.Texts())
	}
}

func TestBatch4FinalParityFeatures(t *testing.T) {
	app := state.NewAppState(api.NewClient("http://127.0.0.1:0"))
	app.SetViewMode(state.ViewModePortfolio)
	app.SetupChecked.Set(true)
	app.AuthChecked.Set(true)
	app.User.Set(&api.UserInfo{ID: "u1", Username: "kate", Role: "admin"})
	p1 := api.Portfolio{ID: "p1", Name: "永久组合", IsDefault: true}
	app.Portfolios.Set([]api.Portfolio{p1})
	app.SelectPortfolio(p1)

	// 1. FundTransactionsModal
	app.P0.FundTransactions.Set([]api.FundTransaction{
		{ID: "ft1", Type: "deposit", Amount: "10000", Note: "定投转入", CreatedAt: "2026-06-01T08:00:00Z"},
	})
	app.P0.ShowFundTxModal.Set(true)
	ftTester := ui.NewTester(func() { MountFundTransactionsModal(app) }, 1024, 768)
	if !ftTester.HasText("资金流水明细") || !ftTester.HasText("定投转入") {
		t.Fatalf("expected fund transactions modal content, texts: %v", ftTester.Texts())
	}
	app.P0.ShowFundTxModal.Set(false)

	// 2. SummaryModal tag breakdown
	app.Phase3.Summary.Set(&api.PortfolioSummary{
		Total:     "100000",
		Principal: "80000",
		Assets:    map[api.AssetID]string{api.AssetStocks: "100000"},
		Tags:      []api.TagSummaryItem{{TagID: "t1", Name: "核心宽基", Color: "#4F46E5", Value: "60000", Pct: 60}},
	})
	app.Phase3.ShowSummaryModal.Set(true)
	sumTester := ui.NewTester(func() { MountSummaryModal(app) }, 1280, 1200)
	if !sumTester.HasText("跨组合标签分布") || !sumTester.HasText("核心宽基") {
		t.Fatalf("expected cross-portfolio tag summary, texts: %v", sumTester.Texts())
	}
	app.Phase3.ShowSummaryModal.Set(false)

	// 3. HoldingsCardView expanded lot inline edit & dividend history
	app.Holdings.Set([]api.MergedHolding{
		{
			Holding: api.Holding{
				ID: "h1", AssetID: api.AssetStocks, Symbol: "510300", Name: "沪深300ETF", Currency: "CNY",
				Shares: "100", Price: "4", Value: "400", Cost: "350",
				Lots: []api.HoldingLot{{ID: "lot1", Date: "2026-01-10", Shares: "100", CostPrice: "3.5", Cost: "350"}},
			},
		},
	})
	app.P0.HoldingDividends.Set(map[string][]api.Dividend{
		"h1": {{ID: "d1", HoldingID: "h1", GrossAmount: "15.00", TaxAmount: "2.50", NetAmount: "12.50", Type: "cash", PaymentDate: "2026-05-15", Note: "年度分红"}},
	})
	hTester := ui.NewTester(func() { HoldingsCardView(app) }, 1280, 1000)
	if err := hTester.Click("批次"); err != nil {
		t.Fatalf("expand holding lots: %v", err)
	}
	if !hTester.HasText("历史分红记录（共 1 条）") || !hTester.HasText("删除分红") || !hTester.HasText("编辑") {
		t.Fatalf("expected dividend history and lot edit button, texts: %v", hTester.Texts())
	}
	if err := hTester.Click("编辑"); err != nil {
		t.Fatalf("click lot edit: %v", err)
	}
	if !hTester.HasText("保存") {
		t.Fatalf("expected inline lot edit save button, texts: %v", hTester.Texts())
	}

	// 4. TagsModal inline edit
	app.P0.Tags.Set([]api.Tag{{ID: "t1", Name: "核心宽基", Color: "#4F46E5"}})
	app.P0.ShowTagManager.Set(true)
	tagTester := ui.NewTester(func() { MountTagsModals(app) }, 1024, 768)
	if err := tagTester.Click("编辑"); err != nil {
		t.Fatalf("click tag edit: %v", err)
	}
	if !tagTester.HasText("保存") {
		t.Fatalf("expected inline tag edit save button, texts: %v", tagTester.Texts())
	}
	app.P0.ShowTagManager.Set(false)

	// 5. AccountManagerModal inline edit
	app.Accounts.Set([]api.Account{{ID: "acc1", Name: "主账户", Broker: "Binance"}})
	app.Phase3.ShowAccountManager.Set(true)
	accTester := ui.NewTester(func() { AccountViewPanel(app) }, 1280, 1200)
	if err := accTester.Click("编辑"); err != nil {
		t.Fatalf("click account edit: %v", err)
	}
	if !accTester.HasText("保存") {
		t.Fatalf("expected inline account edit save button, texts: %v", accTester.Texts())
	}
}

func TestBatch5StrictAuditFixes(t *testing.T) {
	app := state.NewAppState(api.NewClient("http://127.0.0.1:0"))
	app.SetViewMode(state.ViewModePortfolio)
	app.SetupChecked.Set(true)
	app.AuthChecked.Set(true)
	app.User.Set(&api.UserInfo{ID: "u1", Username: "kate", Role: "admin"})
	p1 := api.Portfolio{ID: "p1", Name: "永久组合", IsDefault: true}
	app.Portfolios.Set([]api.Portfolio{p1})
	app.SelectPortfolio(p1)

	// 1. Clean Web-aligned AppShell header + healthy rebalance banner (25/50/0/25)
	app.Settings.Set(api.ParsePortfolioSettings(map[string]string{
		"driftThreshold": "5", "colorScheme": "red-up", "displayCurrency": "CNY",
		"targetStocks": "25", "targetBonds": "50", "targetCash": "0", "targetCommodities": "25",
	}))
	app.Holdings.Set([]api.MergedHolding{
		{Holding: api.Holding{ID: "s1", AssetID: api.AssetStocks, Symbol: "SPY", Name: "标普500", Currency: "CNY", Shares: "100", Price: "250", Value: "25000", Cost: "25000"}},
		{Holding: api.Holding{ID: "b1", AssetID: api.AssetBonds, Symbol: "TLT", Name: "国债", Currency: "CNY", Shares: "100", Price: "500", Value: "50000", Cost: "50000"}},
		{Holding: api.Holding{ID: "c1", AssetID: api.AssetCommodities, Symbol: "AU", Name: "黄金", Currency: "CNY", Shares: "100", Price: "250", Value: "25000", Cost: "25000"}},
	})
	shellTester := ui.NewTester(func() { AppShellView(app) }, 1280, 900)
	if !shellTester.HasText("总资产净值") || !shellTester.HasText("✓ 资产比例健康，无需调整") || !shellTester.HasText("+ 录入资产") {
		t.Fatalf("expected web-aligned dashboard, healthy rebalance banner, and holdings header, texts: %v", shellTester.Texts())
	}

	// 2. HoldingsCardView advanced filters (PnL, currency, sort dir, filtered summary, reset)
	app.Holdings.Set([]api.MergedHolding{
		{Holding: api.Holding{ID: "h1", AssetID: api.AssetStocks, Symbol: "510300", Name: "沪深300ETF", Currency: "CNY", Shares: "100", Price: "4", Value: "400", Cost: "300"}},
		{Holding: api.Holding{ID: "h2", AssetID: api.AssetBonds, Symbol: "TLT", Name: "美债ETF", Currency: "USD", Shares: "10", Price: "90", Value: "900", Cost: "1000"}},
	})
	hTester := ui.NewTester(func() { HoldingsCardView(app) }, 1280, 1000)
	if err := hTester.Click("仅盈利"); err != nil {
		t.Fatalf("click profit filter: %v", err)
	}
	if !hTester.HasText("沪深300ETF") || hTester.HasText("美债ETF") || !hTester.HasText("重置筛选") {
		t.Fatalf("expected only profitable holding and reset button, texts: %v", hTester.Texts())
	}
	if err := hTester.Click("重置筛选"); err != nil {
		t.Fatalf("click reset filters: %v", err)
	}
	if !hTester.HasText("美债ETF") {
		t.Fatalf("expected all holdings restored after reset, texts: %v", hTester.Texts())
	}

	// 3. API Account edit form with sync config + test connection
	app.Accounts.Set([]api.Account{{
		ID:             "acc-api",
		Name:           "币安现货",
		Broker:         "Binance",
		ManagementType: "api",
		SyncConfig:     &api.AccountSyncSummary{Provider: "binance", SyncMode: "snapshot", SyncIntervalMinutes: 30, Enabled: true},
	}})
	app.Phase3.ShowAccountManager.Set(true)
	accTester := ui.NewTester(func() { AccountViewPanel(app) }, 1280, 1200)
	if err := accTester.Click("编辑"); err != nil {
		t.Fatalf("click api account edit: %v", err)
	}
	if !accTester.HasText("启用自动同步") || !accTester.HasText("测试连接") {
		t.Fatalf("expected API account sync edit controls, texts: %v", accTester.Texts())
	}

	// 4. Desktop server URL switcher on LoginPage
	app.User.Set(nil)
	loginTester := ui.NewTester(func() { LoginPageView(app) }, 800, 700)
	if !loginTester.HasText("后端服务器地址") || !loginTester.HasText("切换") {
		t.Fatalf("expected desktop server URL switcher on LoginPage, texts: %v", loginTester.Texts())
	}
}


