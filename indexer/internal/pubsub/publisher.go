// Package pubsub publishes freshly-committed indexer events to Redis pub/sub.
// The API's WebSocket hub subscribes to the matching channels and fans them
// out to connected browsers. Publishes are best-effort: a Redis outage MUST
// NOT block the indexer's hot path.
package pubsub

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
)

// Channel names — kept in sync with explorer/api/internal/ws/hub.go.
const (
	ChBlocks   = "explorer.blocks"
	ChCosmosTx = "explorer.cosmos_txs"
	ChEVMTx    = "explorer.evm_txs"
	ChEnergy   = "explorer.energy"
	ChOracle   = "explorer.oracle"
	ChIdentity = "explorer.identity"
	ChAudit    = "explorer.audit"
	ChModule   = "explorer.module"   // native-module activity live feed
	ChAddrTpl  = "explorer.address:" // append <addr-lower>
)

// Publisher is a thin wrapper around a redis client. nil-safe: a nil Publisher
// no-ops every Publish call so the indexer can be started without Redis (eg
// during local migrations or smoke tests).
type Publisher struct {
	rdb *redis.Client
	log zerolog.Logger
}

func New(rdb *redis.Client, log zerolog.Logger) *Publisher {
	return &Publisher{rdb: rdb, log: log}
}

// Publish marshals payload and pushes it on `channel`. Failures are logged at
// warn-level only; we never propagate.
func (p *Publisher) Publish(ctx context.Context, channel string, payload any) {
	if p == nil || p.rdb == nil {
		return
	}
	body, err := json.Marshal(payload)
	if err != nil {
		p.log.Warn().Err(err).Str("channel", channel).Msg("pubsub marshal failed")
		return
	}
	c, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	if err := p.rdb.Publish(c, channel, body).Err(); err != nil {
		p.log.Warn().Err(err).Str("channel", channel).Msg("pubsub publish failed")
	}
}
