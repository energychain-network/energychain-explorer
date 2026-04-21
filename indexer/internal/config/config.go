package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	DatabaseURL string
	RedisURL    string

	CosmosRPC  string
	CosmosREST string
	CosmosGRPC string
	EVMHTTP    string
	EVMWS      string

	ChainID       string
	EVMChainID    uint64
	Bech32Prefix  string
	NativeDenom   string
	NativeDecimal int

	StartHeight    int64
	BatchSize      int
	ReorgDepth     int
	TraceEnabled   bool
	PollInterval   time.Duration
	MetricsAddr    string
	MigrationsDir  string

	StatsRefresh   time.Duration
	// SignatureRetentionBlocks: keep N most recent rows in validator_signatures.
	// Older rows get summarised into validator_signatures_daily and dropped.
	// 0 disables the archive job entirely.
	SignatureRetentionBlocks int64
}

func Load() (*Config, error) {
	c := &Config{
		DatabaseURL:   getenv("DATABASE_URL", ""),
		RedisURL:      getenv("REDIS_URL", "redis://127.0.0.1:6379/0"),
		CosmosRPC:     getenv("COSMOS_RPC_URL", "http://127.0.0.1:26657"),
		CosmosREST:    getenv("COSMOS_REST_URL", "http://127.0.0.1:1317"),
		CosmosGRPC:    getenv("COSMOS_GRPC_URL", "127.0.0.1:9090"),
		EVMHTTP:       getenv("EVM_HTTP_URL", "http://127.0.0.1:8545"),
		EVMWS:         getenv("EVM_WS_URL", "ws://127.0.0.1:8546"),
		ChainID:       getenv("CHAIN_ID", "energychain-1"),
		Bech32Prefix:  getenv("BECH32_PREFIX", "energychain"),
		NativeDenom:   getenv("NATIVE_DENOM", "aecy"),
		StartHeight:   getenvInt("INDEXER_START_HEIGHT", 0),
		BatchSize:     int(getenvInt("INDEXER_BATCH_SIZE", 10)),
		ReorgDepth:    int(getenvInt("INDEXER_REORG_DEPTH", 100)),
		TraceEnabled:  getenvBool("INDEXER_TRACE_ENABLED", true),
		PollInterval:  getenvDuration("INDEXER_POLL_INTERVAL", 1*time.Second),
		MetricsAddr:   getenv("INDEXER_METRICS_ADDR", ":7070"),
		MigrationsDir: getenv("INDEXER_MIGRATIONS_DIR", "./migrations"),
		StatsRefresh:  getenvDuration("INDEXER_STATS_REFRESH", 60*time.Second),
		SignatureRetentionBlocks: getenvInt("INDEXER_SIG_RETAIN_BLOCKS", 200000),
	}

	c.EVMChainID = uint64(getenvInt("EVM_CHAIN_ID", 262144))
	c.NativeDecimal = int(getenvInt("NATIVE_DECIMALS", 18))

	if c.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	return c, nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
func getenvInt(k string, def int64) int64 {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return def
	}
	return n
}
func getenvBool(k string, def bool) bool {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}
func getenvDuration(k string, def time.Duration) time.Duration {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}
