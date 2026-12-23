package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/sakid00/enmasse-be/internal/config"
	"github.com/sakid00/enmasse-be/internal/service"
	"github.com/sakid00/enmasse-be/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "err", err)
		os.Exit(1)
	}
	email := strings.TrimSpace(os.Getenv("GOD_ADMIN_EMAIL"))

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	db, err := store.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		slog.Error("db connect", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	portalSvc := service.NewPortalService(db, cfg, nil, nil)

	created, err := portalSvc.SeedGodAdmin(ctx, email)
	if err != nil {
		slog.Error("seedinternal", "err", err)
		os.Exit(1)
	}
	if created {
		slog.Info("god_admin created; set password on /set-password then sign in", "email", email)
		return
	}
	slog.Info("live god_admin already exists; no-op")
}
