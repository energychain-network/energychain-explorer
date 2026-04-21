package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"

	"energychain/explorer/indexer/internal/config"
	"energychain/explorer/indexer/internal/logging"
	"energychain/explorer/indexer/internal/pubsub"
	"energychain/explorer/indexer/internal/runner"
	"energychain/explorer/indexer/internal/storage"
)

func main() {
	log := logging.Setup("indexer")
	cfg, err := config.Load()
	if err != nil {
		log.Fatal().Err(err).Msg("config load")
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	store, err := storage.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal().Err(err).Msg("postgres connect")
	}
	defer store.Close()

	// Single-writer enforcement: any second indexer pointed at the same DB
	// will block here forever (or fail-fast in CI). The lock is released when
	// the connection is closed at process exit, so a kill -9 + restart is
	// safe — Postgres drops the lock when the backend disappears.
	lockConn, err := store.Pool().Acquire(ctx)
	if err != nil {
		log.Fatal().Err(err).Msg("acquire lock conn")
	}
	defer lockConn.Release()
	const indexerLockKey int64 = 0x4543595f49445857 // "ECY_IDXW"
	var locked bool
	if err := lockConn.QueryRow(ctx,
		`SELECT pg_try_advisory_lock($1)`, indexerLockKey).Scan(&locked); err != nil {
		log.Fatal().Err(err).Msg("advisory lock check")
	}
	if !locked {
		log.Fatal().Msg("another indexer instance is already writing to this database; refusing to start")
	}
	log.Info().Msg("acquired indexer write lock")

	var pub *pubsub.Publisher
	if cfg.RedisURL != "" {
		opt, err := redis.ParseURL(cfg.RedisURL)
		if err != nil {
			log.Warn().Err(err).Msg("invalid REDIS_URL, live push disabled")
		} else {
			rdb := redis.NewClient(opt)
			if err := rdb.Ping(ctx).Err(); err != nil {
				log.Warn().Err(err).Msg("redis ping failed, live push disabled")
				_ = rdb.Close()
			} else {
				pub = pubsub.New(rdb, log)
				defer rdb.Close()
				log.Info().Str("url", cfg.RedisURL).Msg("redis connected, live push enabled")
			}
		}
	}

	go startMetrics(cfg.MetricsAddr, log)

	r := runner.New(cfg, store, pub, log)
	if err := r.Run(ctx); err != nil && err != context.Canceled {
		log.Error().Err(err).Msg("indexer exited")
		os.Exit(1)
	}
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
