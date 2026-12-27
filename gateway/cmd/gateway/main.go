package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/brawler2011/gate/gateway/internal/config"
	"github.com/brawler2011/gate/gateway/internal/gateclient"
	"github.com/brawler2011/gate/gateway/internal/httpapi"
	"github.com/brawler2011/gate/gateway/internal/oldgate"
	"github.com/brawler2011/gate/gateway/internal/reconciler"
	"github.com/brawler2011/gate/gateway/internal/resolver"
	"github.com/brawler2011/gate/gateway/internal/store"
	"github.com/brawler2011/gate/gateway/internal/telegram"
	"github.com/brawler2011/gate/gateway/internal/worker"
)

func main() {
	cfgPath := flag.String("config", "config.yaml", "path to gateway YAML config")
	flag.Parse()

	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))

	if err := run(*cfgPath); err != nil {
		slog.Error("gateway_exited_with_error", "err", err)
		os.Exit(1)
	}
}

func run(cfgPath string) error {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return fmt.Errorf("load config %q: %w", cfgPath, err)
	}

	st, err := store.Open(cfg.SQLitePath)
	if err != nil {
		return fmt.Errorf("open sqlite %q: %w", cfg.SQLitePath, err)
	}
	defer func() { _ = st.Close() }()

	gate := gateclient.New(cfg.Gate.BaseURL, cfg.Gate.APIKey, cfg.Gate.Timeout.Duration)
	oldClient := oldgate.NewClient(cfg.OldGate.Timeout.Duration, oldgate.AuthConfig{
		BaseURL:   cfg.OldGate.BaseURL,
		LoginPath: cfg.OldGate.LoginPath,
		Login:     cfg.OldGate.Login,
		Password:  cfg.OldGate.Password,
	})
	tg := telegram.New(cfg.Telegram.BotToken, cfg.Telegram.ChatID)
	res := resolver.New(cfg, st, gate)

	wakeCh := make(chan struct{}, 1)
	api := httpapi.New(cfg, st, wakeCh)
	w := worker.New(cfg, st, res, gate, oldClient, tg, wakeCh)
	rec := reconciler.New(cfg, st, gate, oldClient, tg)
	bot := telegram.NewBot(tg, st, wakeCh)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go w.Run(ctx)
	go rec.Run(ctx)
	go bot.Run(ctx)

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	slog.Info("gateway_started",
		"listen_addr", cfg.ListenAddr,
		"sqlite_path", cfg.SQLitePath,
		"gate_base_url", cfg.Gate.BaseURL,
		"telegram_enabled", tg.Enabled(),
		"reconciler_enabled", cfg.Reconciler.Enabled,
	)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("http server: %w", err)
	}
	return nil
}
