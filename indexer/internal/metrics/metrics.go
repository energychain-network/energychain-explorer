// Package metrics centralises Prometheus instruments used by the indexer.
// Keeping them in one place avoids accidental duplicate registrations and
// makes the names that show up in Grafana queryable from a single grep.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	// LastHeight is the highest height the indexer has fully committed.
	LastHeight = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "indexer_last_height",
		Help: "Highest block height fully ingested.",
	})

	// ChainTip is what the upstream chain RPC reports right now — the diff
	// between this and LastHeight is the lag.
	ChainTip = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "cosmos_chain_tip_height",
		Help: "Latest height seen on the upstream chain RPC.",
	})

	BlocksTotal = promauto.NewCounter(prometheus.CounterOpts{
		Name: "indexer_blocks_total",
		Help: "Total number of blocks ingested since process start.",
	})

	CosmosTxs = promauto.NewCounter(prometheus.CounterOpts{
		Name: "indexer_cosmos_txs_total",
		Help: "Total Cosmos SDK transactions ingested.",
	})
	EVMTxs = promauto.NewCounter(prometheus.CounterOpts{
		Name: "indexer_evm_txs_total",
		Help: "Total EVM transactions ingested.",
	})

	Reorgs = promauto.NewCounter(prometheus.CounterOpts{
		Name: "indexer_reorgs_total",
		Help: "Number of reorg unwinds the indexer has performed.",
	})

	// ReorgDepth is the size of the most recent unwind. We expose it as a
	// Gauge (not a Histogram) so alerts can match the latest value cheaply.
	ReorgDepth = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "indexer_reorg_depth",
		Help: "Depth (in blocks) of the most recent reorg unwind. 0 when stable.",
	})

	Validators = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "indexer_validators_total",
		Help: "Validators currently tracked.",
	})

	// ValidatorJailed is a per-operator 0/1 gauge tracking jail status. We
	// emit it from the validator sync loop so alert rules can fire on the
	// transition without polling the chain themselves.
	ValidatorJailed = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "validator_jailed",
		Help: "1 if the validator is jailed, 0 otherwise.",
	}, []string{"operator", "moniker"})

	// ValidatorUptimeRatio is the fraction of the last 1000 blocks the
	// validator signed (0..1). The recompute job updates this every minute.
	ValidatorUptimeRatio = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "validator_uptime_ratio",
		Help: "Fraction of the last 1000 blocks signed by the validator.",
	}, []string{"operator", "moniker", "status"})

	TickDuration = promauto.NewHistogram(prometheus.HistogramOpts{
		Name:    "indexer_tick_duration_seconds",
		Help:    "Duration of one ingest_one(height) tick.",
		Buckets: prometheus.ExponentialBuckets(0.001, 2, 14),
	})
)
