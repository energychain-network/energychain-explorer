package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"

	"energychain/explorer/api/internal/cache"
	"energychain/explorer/api/internal/config"
	"energychain/explorer/api/internal/rest"
	"energychain/explorer/api/internal/store"
	"energychain/explorer/api/internal/ws"
)

func main() {
	log := setupLog()
	cfg, err := config.Load()
	if err != nil {
		log.Fatal().Err(err).Msg("config")
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	st, err := store.New(ctx, cfg.DSN)
	if err != nil {
		log.Fatal().Err(err).Msg("postgres")
	}
	defer st.Close()

	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	defer rdb.Close()
	c := cache.New(cfg.RedisAddr, cfg.CacheTTL)

	hub := ws.New(rdb, log)
	go func() {
		if err := hub.Run(ctx); err != nil && err != context.Canceled {
			log.Warn().Err(err).Msg("ws hub stopped")
		}
	}()

	r := chi.NewRouter()
	srv := &rest.Server{Cfg: cfg, Store: st, Cache: c}
	srv.Mount(r)
	r.Get(cfg.WSPath, hub.HandleHTTP)

	httpSrv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go startMetrics(cfg.MetricsAddr, log)

	log.Info().Str("addr", cfg.HTTPAddr).Msg("api listening")
	go func() {
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("http")
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
}

func startMetrics(addr string, log zerolog.Logger) {
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Info().Str("addr", addr).Msg("metrics listening")
	_ = srv.ListenAndServe()
}

func setupLog() zerolog.Logger {
	level := zerolog.InfoLevel
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		if l, err := zerolog.ParseLevel(v); err == nil {
			level = l
		}
	}
	return zerolog.New(os.Stdout).Level(level).With().Timestamp().Str("svc", "api").Logger()
}
