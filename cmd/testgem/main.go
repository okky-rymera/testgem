// Command testgem runs the testgem server.
package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // the time zone names, for a server with no zone files

	"github.com/testgem/testgem/internal/ai"
	"github.com/testgem/testgem/internal/config"
	"github.com/testgem/testgem/internal/db"
	"github.com/testgem/testgem/internal/secret"
	"github.com/testgem/testgem/internal/server"
	"github.com/testgem/testgem/web"
)

func main() {
	if err := run(); err != nil {
		slog.Error("testgem stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := config.Load()
	if cfg.DatabaseDefault {
		_, file, _ := db.Parse(cfg.DatabaseURL)
		if err := db.CheckNewDefault(ctx, file, db.OldDefaultURL); err != nil {
			return err
		}
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	slog.Info("database", "at", db.Where(cfg.DatabaseURL), "vectors", pool.Vectors())

	box, err := secret.Open(cfg.SecretKey, cfg.DataDir)
	if err != nil {
		return err
	}
	app := server.New(cfg, pool, nil, box, ai.Anthropic{BaseURL: cfg.AnthropicBaseURL})
	go app.RunWorker(ctx)

	var screens fs.FS
	if !cfg.Dev {
		screens = web.Dist()
	}
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           app.WithScreens(screens).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
	}()
	slog.Info("testgem is running", "addr", cfg.Addr, "dev", cfg.Dev)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
