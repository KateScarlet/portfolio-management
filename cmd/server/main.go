package main

import (
	"context"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"strings"

	frontend "portfolio-management"
	"portfolio-management/db"
	"portfolio-management/handlers"
	"portfolio-management/internal/accountsync"
	"portfolio-management/internal/accountsync/binance"
	"portfolio-management/internal/accountsync/schwab"
	"portfolio-management/internal/accountsync/thsfund"
	"portfolio-management/internal/marketsource"
	"portfolio-management/internal/marketsource/coingecko"
	"portfolio-management/internal/marketsource/eastmoney"
	"portfolio-management/internal/marketsource/sina"
	"portfolio-management/internal/marketsource/tencent"
	"portfolio-management/internal/marketsource/yahoo"
	"portfolio-management/internal/scheduler"
	"portfolio-management/middleware"

	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/adaptor"
)

func main() {
	healthCheck := flag.Bool("healthcheck", false, "run local HTTP health check and exit")
	healthCheckURL := flag.String("healthcheck-url", defaultHealthCheckURL, "health check endpoint URL")
	healthCheckTimeout := flag.Duration("healthcheck-timeout", defaultHealthCheckTimeout, "health check request timeout")
	flag.Parse()

	if *healthCheck {
		if err := runHealthCheck(context.Background(), *healthCheckURL, *healthCheckTimeout); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "healthcheck failed: %v\n", err)
			os.Exit(1)
		}
		return
	}

	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	})))

	cfg := db.LoadConfig()
	middleware.SetJWTSecret(cfg.JWTSecret)

	h := server.Default(
		server.WithHostPorts(":3000"),
		server.WithMaxRequestBodySize(16<<20),
	)

	pprofMux := http.NewServeMux()
	pprofMux.HandleFunc("/debug/pprof/", pprof.Index)
	pprofMux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	pprofMux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	pprofMux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	pprofMux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	h.GET("/debug/pprof/*filepath", adaptor.HertzHandler(pprofMux))

	h.GET("/api/setup/status", handlers.SetupStatus())

	if db.IsSetupMode() {
		healthChecker := handlers.NewHealthChecker(nil, true)
		h.OnShutdown = append(h.OnShutdown, func(context.Context) {
			healthChecker.MarkShuttingDown()
		})
		handlers.RegisterHealthRoutes(h, healthChecker)
		h.POST("/api/setup/complete", handlers.SetupComplete(h))
		serveFrontend(h)
		h.Spin()
		return
	}

	database, err := db.Init(cfg)
	if err != nil {
		slog.Error("failed to init database", "error", err)
		panic("Failed to init database: " + err.Error())
	}
	sqlDB, err := database.DB()
	if err != nil {
		slog.Error("failed to get sqlDB", "error", err)
		panic("Failed to get sqlDB: " + err.Error())
	}
	defer func() {
		if err := sqlDB.Close(); err != nil {
			slog.Error("failed to close database", "error", err)
		}
	}()

	healthChecker := handlers.NewHealthChecker(sqlDB, false)
	h.OnShutdown = append(h.OnShutdown, func(context.Context) {
		healthChecker.MarkShuttingDown()
	})
	handlers.RegisterHealthRoutes(h, healthChecker)

	yahoo.Init()
	eastmoney.Init()
	tencent.Init()
	sina.Init()
	coingecko.Init()

	router := marketsource.NewRouter(database, map[string]marketsource.MarketSource{
		"yahoo":     &yahoo.Client{},
		"eastmoney": &eastmoney.Client{},
		"tencent":   &tencent.Client{},
		"sina":      &sina.Client{},
		"coingecko": &coingecko.Client{},
	})
	defer router.Close()

	notifier := scheduler.NewNotifier(database, router)
	eventBus := scheduler.NewEventBus()
	defer eventBus.Close()
	h.OnShutdown = append(h.OnShutdown, func(context.Context) {
		eventBus.Close()
	})
	priceScheduler := scheduler.New(
		database,
		router,
		scheduler.WithNotifier(notifier),
		scheduler.WithEventBus(eventBus),
	)
	defer priceScheduler.Stop()

	syncCipher, err := accountsync.NewCipher(cfg.EncryptionKey)
	if err != nil {
		slog.Error("failed to initialize account sync cipher", "error", err)
		panic("Failed to initialize account sync cipher: " + err.Error())
	}
	accountSyncRegistry := accountsync.NewRegistry(
		binance.New(),
		schwab.New(),
		thsfund.New(),
	)
	accountSyncScheduler := scheduler.NewAccountSyncScheduler(
		database,
		accountSyncRegistry,
		syncCipher,
		eventBus,
		scheduler.WithAccountSyncRouter(router),
	)
	defer accountSyncScheduler.Stop()

	sseHandler := handlers.NewSSEHandler(eventBus)

	h.POST("/api/auth/login", handlers.Login(database, cfg))
	h.POST("/api/auth/logout", handlers.Logout(cfg))
	h.GET("/api/auth/me", middleware.AuthRequired(database), handlers.Me(database))

	h.GET("/api/auth/oidc", handlers.OIDCLogin(cfg))
	h.GET("/api/auth/oidc/callback", handlers.OIDCCallback(database, cfg))
	h.GET("/api/auth/oidc/status", handlers.OIDCStatus(cfg))

	h.GET("/api/webauthn/status", handlers.WebAuthnStatus(cfg))
	h.POST("/api/webauthn/login/start", handlers.WebAuthnLoginStart(database, cfg))
	h.POST("/api/webauthn/login/finish", handlers.WebAuthnLoginFinish(database, cfg))

	oidcAdmin := h.Group("/api/oidc")
	oidcAdmin.Use(middleware.AuthRequired(database), middleware.AdminRequired())
	oidcAdmin.GET("/config", handlers.GetOIDCConfig(cfg))
	oidcAdmin.PUT("/config", handlers.UpdateOIDCConfig(cfg))
	oidcAdmin.GET("/webauthn-config", handlers.GetWebAuthnConfig(cfg))
	oidcAdmin.PUT("/webauthn-config", handlers.UpdateWebAuthnConfig(cfg))

	api := h.Group("/api")
	api.Use(middleware.AuthRequired(database))

	api.GET("/events", sseHandler.Handle)
	api.GET("/price/:symbol", handlers.GetPrice(router))
	api.GET("/exchange/:pair", handlers.GetExchange(router))

	api.GET("/settings/market-sources", handlers.GetMarketSources(router))
	api.PUT("/settings/market-sources", handlers.UpdateMarketSources(router))
	api.POST("/settings/market-sources/test", handlers.TestMarketSources(router))
	api.GET("/settings/card-layout", handlers.GetCardLayout(database))
	api.PUT("/settings/card-layout", handlers.UpdateCardLayout(database))
	api.GET("/backup/export", handlers.ExportBackup(database))
	api.POST("/backup/restore", handlers.RestoreBackup(database, router, priceScheduler, accountSyncScheduler))

	api.GET("/portfolios", handlers.ListPortfolios(database))
	api.POST("/portfolios", handlers.CreatePortfolio(database))
	api.PATCH("/portfolios/:id", handlers.UpdatePortfolio(database))
	api.DELETE("/portfolios/:id", handlers.DeletePortfolio(database, priceScheduler))

	api.GET("/account-providers", handlers.ListAccountProviders(accountSyncRegistry))
	api.POST("/account-providers/test", handlers.TestProviderCredentials(accountSyncRegistry))
	api.POST("/account-providers/oauth/url", handlers.BuildProviderOAuthURL(database, accountSyncScheduler))
	api.POST("/account-providers/oauth/exchange", handlers.ExchangeProviderOAuthCode(database, accountSyncScheduler))
	api.GET("/accounts", handlers.ListAccounts(database, accountSyncScheduler))
	api.POST("/accounts", handlers.CreateAccount(database, accountSyncScheduler))
	api.PATCH("/accounts/:id", handlers.UpdateAccount(database, accountSyncScheduler))
	api.DELETE("/accounts/:id", handlers.DeleteAccount(database, accountSyncScheduler))
	api.POST("/accounts/:id/sync/test", handlers.TestAccountSync(database, accountSyncScheduler))
	api.POST("/accounts/:id/sync", handlers.TriggerAccountSync(database, accountSyncScheduler))
	api.POST("/accounts/:id/convert-to-manual", handlers.ConvertAccountToManual(database, accountSyncScheduler))
	api.GET("/accounts/all-holdings", handlers.ListAllAccountHoldings(database, router))
	api.GET("/accounts/:id/holdings", handlers.ListAccountHoldings(database, router))

	api.GET("/summary", handlers.GetSummary(database, router))
	api.GET("/summary/analytics", handlers.GetSummaryAnalytics(database, router))

	api.GET("/tags", handlers.ListTags(database))
	api.POST("/tags", handlers.CreateTag(database))
	api.PATCH("/tags/:id", handlers.UpdateTag(database))
	api.DELETE("/tags/:id", handlers.DeleteTag(database))

	api.POST("/telegram/test", handlers.TestTelegramMessage(database, router))
	api.POST("/bark/test", handlers.TestBarkNotification(database, router))

	api.POST("/webauthn/register/start", handlers.WebAuthnRegisterStart(database, cfg))
	api.POST("/webauthn/register/finish", handlers.WebAuthnRegisterFinish(database, cfg))
	api.GET("/webauthn/credentials", handlers.WebAuthnListCredentials(database))
	api.DELETE("/webauthn/credentials/:id", handlers.WebAuthnDeleteCredential(database))

	pf := api.Group("/portfolios/:pid")
	pf.Use(middleware.PortfolioOwned(database))
	pf.POST("/sync/trigger", handlers.TriggerSync(database, priceScheduler))
	pf.GET("/export/csv", handlers.ExportPortfolioCSV(database))
	pf.GET("/import/holdings/template", handlers.DownloadHoldingsCSVTemplate(database))
	pf.POST("/import/holdings/csv", handlers.ImportHoldingsCSV(database))

	pf.GET("/holdings", handlers.ListHoldings(database, router))
	pf.POST("/holdings", handlers.CreateHolding(database))
	pf.PATCH("/holdings/:id", handlers.UpdateHolding(database))
	pf.DELETE("/holdings/:id", handlers.DeleteHolding(database))
	pf.PUT("/holdings/:id/tags", handlers.SetHoldingTags(database))
	pf.POST("/holdings/:id/sell", handlers.SellHolding(database))
	pf.PATCH("/holdings/:hid/lots/:lid", handlers.UpdateLot(database))
	pf.DELETE("/holdings/:hid/lots/:lid", handlers.DeleteLot(database))
	pf.GET("/tag-targets", handlers.GetPortfolioTagTargets(database))
	pf.PUT("/tag-targets", handlers.SavePortfolioTagTargets(database))

	pf.GET("/records", handlers.ListRecords(database))
	pf.POST("/records", handlers.CreateRecord(database, router))
	pf.DELETE("/records/:id", handlers.DeleteRecord(database))
	pf.GET("/analytics", handlers.GetPortfolioAnalytics(database, router))
	pf.GET("/snapshot/status", handlers.GetSnapshotStatus(database, priceScheduler))

	pf.GET("/settings", handlers.ListSettings(database))
	pf.PUT("/settings", handlers.BatchUpdateSettings(database, priceScheduler))
	pf.PUT("/settings/:key", handlers.UpdateSetting(database, priceScheduler))
	pf.GET("/funds", handlers.GetAvailableFunds(database))
	pf.GET("/funds/principal", handlers.GetFundPrincipal(database))
	pf.POST("/funds/transfer-in", handlers.TransferIn(database))
	pf.POST("/funds/transfer-out", handlers.TransferOut(database))
	pf.POST("/funds/transfer", handlers.TransferBetween(database))
	pf.POST("/funds/convert", handlers.ConvertCurrency(database))
	pf.GET("/fund-transactions", handlers.ListFundTransactions(database))

	pf.POST("/dividends", handlers.RecordDividend(database))
	pf.GET("/dividends", handlers.ListDividends(database))
	pf.PATCH("/dividends/:id", handlers.UpdateDividend(database))
	pf.DELETE("/dividends/:id", handlers.DeleteDividend(database))

	admin := api.Group("")
	admin.Use(middleware.AdminRequired())
	admin.GET("/users", handlers.ListUsers(database))
	admin.POST("/users", handlers.Register(database))
	admin.DELETE("/users/:id", handlers.DeleteUser(database, priceScheduler, accountSyncScheduler))

	serveFrontend(h)

	h.Spin()
}

func serveFrontend(h *server.Hertz) {
	if mygoDir := strings.TrimSpace(os.Getenv("MYGO_WEB_DIR")); mygoDir != "" {
		mygoFS := os.DirFS(mygoDir)
		mygoServer := http.StripPrefix("/mygo", http.FileServer(http.FS(mygoFS)))
		h.GET("/mygo/*filepath", adaptor.HertzHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			trimmed := strings.TrimPrefix(r.URL.Path, "/mygo")
			if strings.HasSuffix(trimmed, ".wasm") {
				w.Header().Set("Content-Type", "application/wasm")
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else if trimmed == "" || trimmed == "/" || trimmed == "/index.html" {
				w.Header().Set("Cache-Control", "no-cache")
			}
			mygoServer.ServeHTTP(w, r)
		})))
		slog.Info("serving MyGo web client", "dir", mygoDir, "path", "/mygo/")
	}

	subFS, err := fs.Sub(frontend.FS, "web/dist")
	if err != nil {
		slog.Error("failed to create sub filesystem", "error", err)
		panic("Failed to create sub filesystem: " + err.Error())
	}
	fileServer := http.FileServer(http.FS(subFS))
	h.GET("/*filepath", adaptor.HertzHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if path == "/" || path == "" {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, subFS, "index.html")
			return
		}
		if strings.HasPrefix(path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		if _, err := fs.Stat(subFS, strings.TrimPrefix(path, "/")); err == nil {
			fileServer.ServeHTTP(w, r)
			return
		}
		if !strings.HasPrefix(path, "/api/") {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFileFS(w, r, subFS, "index.html")
			return
		}
		http.NotFound(w, r)
	})))
}
