// migrate runs golang-migrate against the configured DATABASE_URL.
// Usage: go run ./cmd/migrate up | down N | version
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5"
	_ "github.com/golang-migrate/migrate/v4/source/file"

	"energychain/explorer/indexer/internal/config"
	"energychain/explorer/indexer/internal/logging"
)

func main() {
	log := logging.Setup("migrate")
	cfg, err := config.Load()
	if err != nil {
		log.Fatal().Err(err).Msg("config load")
	}

	src := "file://" + cfg.MigrationsDir
	dbURL := cfg.DatabaseURL
	// golang-migrate's pgx/v5 driver registers itself under the `pgx5` scheme,
	// so rewrite a `postgres://` DSN if needed (the rest of the codebase uses
	// the standard scheme via pgxpool, which accepts both).
	if strings.HasPrefix(dbURL, "postgres://") {
		dbURL = "pgx5://" + strings.TrimPrefix(dbURL, "postgres://")
	} else if strings.HasPrefix(dbURL, "postgresql://") {
		dbURL = "pgx5://" + strings.TrimPrefix(dbURL, "postgresql://")
	}
	m, err := migrate.New(src, dbURL)
	if err != nil {
		log.Fatal().Err(err).Msg("migrate init")
	}

	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"up"}
	}

	switch args[0] {
	case "up":
		err = m.Up()
	case "down":
		n := 1
		if len(args) > 1 {
			n, _ = strconv.Atoi(args[1])
		}
		err = m.Steps(-n)
	case "force":
		if len(args) < 2 {
			log.Fatal().Msg("usage: migrate force <version>")
		}
		v, _ := strconv.Atoi(args[1])
		err = m.Force(v)
	case "version":
		v, dirty, verr := m.Version()
		if verr != nil {
			log.Fatal().Err(verr).Msg("version")
		}
		fmt.Printf("version=%d dirty=%v\n", v, dirty)
		return
	default:
		log.Fatal().Str("cmd", args[0]).Msg("unknown command")
	}

	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		log.Fatal().Err(err).Msg("migrate failed")
	}
	log.Info().Str("cmd", args[0]).Msg("migrate ok")
}
