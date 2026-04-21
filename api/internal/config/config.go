package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr        string
	WSPath          string
	MetricsAddr     string
	DSN             string
	RedisAddr       string
	CacheTTL        time.Duration
	RateLimitRPS    int
	RateLimitAuthRPS int
	APIKeys         map[string]struct{}
	CORSAllowedHost []string

	ChainID       string
	Bech32Prefix  string
	NativeDenom   string
	NativeDecimal int
	EVMChainID    uint64
}

func Load() (*Config, error) {
	c := &Config{
		HTTPAddr:        env("API_HTTP_ADDR", ":8080"),
		WSPath:          env("API_WS_PATH", "/ws"),
		MetricsAddr:     env("API_METRICS_ADDR", ":7071"),
		DSN:             env("DATABASE_URL_READONLY", env("DATABASE_URL", "")),
		RedisAddr:       env("REDIS_ADDR", "localhost:6379"),
		CacheTTL:        envDuration("API_CACHE_TTL_SECONDS", 2*time.Second, true),
		RateLimitRPS:    envInt("API_RATE_LIMIT_RPS", 10),
		RateLimitAuthRPS: envInt("API_RATE_LIMIT_AUTH_RPS", 100),
		APIKeys:         parseKeys(env("API_KEYS", "")),
		CORSAllowedHost: strings.Split(env("API_CORS_ALLOWED_ORIGINS", "*"), ","),
		ChainID:         env("CHAIN_ID", "energychain-1"),
		Bech32Prefix:    env("BECH32_PREFIX", "energychain"),
		NativeDenom:     env("NATIVE_DENOM", "aecy"),
		NativeDecimal:   envInt("NATIVE_DECIMALS", 18),
		EVMChainID:      uint64(envInt("EVM_CHAIN_ID", 262144)),
	}
	if c.DSN == "" {
		return nil, fmt.Errorf("DATABASE_URL_READONLY (or DATABASE_URL) must be set")
	}
	return c, nil
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
func envInt(k string, def int) int {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}
// parseKeys turns a comma-separated env value into a set; whitespace tolerated.
func parseKeys(raw string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out[p] = struct{}{}
		}
	}
	return out
}

func envDuration(k string, def time.Duration, secondsScalar bool) time.Duration {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	if secondsScalar {
		if n, err := strconv.Atoi(v); err == nil {
			return time.Duration(n) * time.Second
		}
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}
