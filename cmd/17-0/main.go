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
	"github.com/gioperalto/17-0/internal/draft"
	"github.com/gioperalto/17-0/internal/simulation"
)

type application struct {
	catalog         *catalog.Index
	catalogRequired bool
	seasonContext   *catalog.SeasonContextIndex
	runSeason       seasonRunner
}

type seasonRunner func(draft.State, [32]byte) (simulation.Season, error)
type seasonRunnerFactory func(*catalog.Index, *catalog.SeasonContextIndex) seasonRunner

func startupHandler() http.Handler {
	if os.Getenv("SEASON_RESULTS_ENABLED") == "true" {
		return startupHandlerWithSeason(playableSeasonRunner)
	}
	return startupHandlerWithSeason(nil)
}

// Historical leadership and ratings can be displayed without a season model.
func startupHandlerWithSeason(factory seasonRunnerFactory) http.Handler {
	mount := os.Getenv("RAILWAY_VOLUME_MOUNT_PATH")
	seed := os.Getenv("CATALOG_SEED_PATH")
	pin := os.Getenv("CATALOG_SEED_SHA256")
	idx, err := catalog.Load(mount, seed, pin)
	if err != nil {
		slog.Error("catalog unavailable; restart after correcting configuration or storage", "error", err)
	} else if idx == nil {
		slog.Info("serving in catalog-free development mode")
	}
	app := &application{catalog: idx, catalogRequired: mount != "" || seed != "" || pin != ""}
	if idx != nil {
		path, contextPin := os.Getenv("SEASON_CONTEXT_PATH"), os.Getenv("SEASON_CONTEXT_SHA256")
		if path != "" || contextPin != "" {
			var keys []catalog.TeamKey
			for _, key := range idx.Keys() {
				if key.Season >= draft.FirstSeason {
					keys = append(keys, key)
				}
			}
			contexts, err := catalog.LoadSeasonContext(path, contextPin, keys)
			if err != nil {
				slog.Error("historical season context disabled", "error", err)
			} else {
				app.seasonContext = contexts
				if factory != nil {
					app.runSeason = factory(idx, contexts)
				}
			}
		}
	}
	return app.handler()
}

func (app *application) handler() http.Handler {
	mux := http.NewServeMux()
	origin := shareOrigin()
	mount := os.Getenv("RAILWAY_VOLUME_MOUNT_PATH")
	railway := os.Getenv("RAILWAY_ENVIRONMENT_ID") != "" || os.Getenv("RAILWAY_PUBLIC_DOMAIN") != ""
	var key shareKey
	if app.catalog != nil {
		var err error
		key, err = loadShareKey(mount, railway)
		if err != nil {
			slog.Warn("verified sharing unavailable: signing key unavailable")
		}
	}
	var game *gameAPI
	if app.catalog != nil {
		var err error
		game, err = newGameAPI(app.catalog)
		if err != nil {
			slog.Error("draft unavailable", "error", err)
		} else {
			game.seasonContext = app.seasonContext
			game.shareOrigin = origin
			game.shareKey = key
			if app.seasonContext != nil {
				for _, key := range app.catalog.Keys() {
					if key.Season < draft.FirstSeason {
						continue
					}
					row, ok := app.seasonContext.Lookup(key)
					if !ok || row.RatingInputs == nil {
						continue
					}
					if game.franchiseRatingInputs == nil {
						game.franchiseRatingInputs = make(map[catalog.TeamKey]franchiseRatingInputs)
					}
					input := row.RatingInputs
					game.franchiseRatingInputs[key] = franchiseRatingInputs{
						ownership: input.Ownership, coaching: input.Coaching,
						ownershipEstimated: input.OwnershipEstimated, coachingEstimated: input.CoachingEstimated,
					}
				}
			}
			game.runSeason = app.runSeason
			if game.runSeason != nil {
				game.configureSeasonQueue(os.Getenv("REDIS_URL"), mount, railway)
			}
		}
	}
	registerGame(mux, game)
	registerUI(mux, origin)
	registerShare(mux, origin, key)
	registerAchievements(mux, origin, key)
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
