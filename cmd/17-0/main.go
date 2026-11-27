package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gioperalto/17-0/internal/catalog"
)

type application struct {
	catalog         *catalog.Index
	catalogRequired bool
}

func startupHandler() http.Handler {
	mount := os.Getenv("RAILWAY_VOLUME_MOUNT_PATH")
	seed := os.Getenv("CATALOG_SEED_PATH")
	pin := os.Getenv("CATALOG_SEED_SHA256")
	idx, err := catalog.Load(mount, seed, pin)
	if err != nil {
		slog.Error("catalog unavailable; restart after correcting configuration or storage", "error", err)
	} else if idx == nil {
		slog.Info("serving in catalog-free development mode")
	}
	return (&application{catalog: idx, catalogRequired: mount != "" || seed != "" || pin != ""}).handler()
}

func (app *application) handler() http.Handler {
	mux := http.NewServeMux()
	var game *gameAPI
	if app.catalog != nil {
		var err error
		game, err = newGameAPI(app.catalog)
		if err != nil {
			slog.Error("draft unavailable", "error", err)
		}
	}
	registerGame(mux, game)
	registerUI(mux)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		body := "ok\n"
		if app.catalogRequired && game == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			body = "catalog unavailable\n"
		}
		if r.Method != http.MethodHead {
			_, _ = io.WriteString(w, body)
		}
	})
	return mux
}

func listenAddr(port string) (string, error) {
	if port == "" {
		port = "8080"
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 {
		return "", fmt.Errorf("PORT must be a decimal integer between 1 and 65535")
	}
	return ":" + strconv.FormatUint(n, 10), nil
}

func run(ctx context.Context, port string) error {
	addr, err := listenAddr(port)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           startupHandler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.ListenAndServe() }()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve %s: %w", addr, err)
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("serve %s: %w", addr, err)
		}
		return nil
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Getenv("PORT")); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
