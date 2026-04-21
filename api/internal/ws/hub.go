// Package ws is a tiny pub/sub WebSocket hub. The indexer pushes
// freshly-committed blocks/txs to Redis; this hub fans them out to subscribers.
//
// Channels:
//   "blocks"          — every new block summary
//   "cosmos_txs"      — every new cosmos tx summary
//   "evm_txs"         — every new evm tx summary
//   "address:<addr>"  — events touching a specific address
package ws

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"

	apimetrics "energychain/explorer/api/internal/metrics"
)

// Hub-wide tunables. Kept const so changes are explicit; if we ever need them
// to vary by deployment we'll lift to a config struct.
const (
	maxSubscribers   = 5000             // hard cap to bound memory
	maxChannelsPer   = 32               // bound per-conn fan-out target list
	readDeadline     = 90 * time.Second // pong/keepalive grace period
	writeWait        = 10 * time.Second
	pingPeriod       = 30 * time.Second
	maxIncomingFrame = 64 * 1024
)

type Hub struct {
	rdb     *redis.Client
	log     zerolog.Logger
	upgrade websocket.Upgrader

	mu          sync.RWMutex
	subscribers map[*subscription]struct{}
}

type subscription struct {
	conn     *websocket.Conn
	send     chan []byte
	channels map[string]struct{}
	mu       sync.Mutex
}

func New(rdb *redis.Client, log zerolog.Logger) *Hub {
	return &Hub{
		rdb:         rdb,
		log:         log,
		subscribers: make(map[*subscription]struct{}),
		upgrade: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin:     func(_ *http.Request) bool { return true },
		},
	}
}

// HandleHTTP upgrades an HTTP request to a websocket and starts the loops.
func (h *Hub) HandleHTTP(w http.ResponseWriter, r *http.Request) {
	h.mu.RLock()
	full := len(h.subscribers) >= maxSubscribers
	h.mu.RUnlock()
	if full {
		http.Error(w, "ws: too many connections", http.StatusServiceUnavailable)
		return
	}
	conn, err := h.upgrade.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	conn.SetReadLimit(maxIncomingFrame)
	_ = conn.SetReadDeadline(time.Now().Add(readDeadline))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(readDeadline))
	})
	sub := &subscription{
		conn:     conn,
		send:     make(chan []byte, 64),
		channels: map[string]struct{}{"blocks": {}}, // default sub
	}

	h.mu.Lock()
	h.subscribers[sub] = struct{}{}
	apimetrics.WSSubscribers.Set(float64(len(h.subscribers)))
	h.mu.Unlock()

	go h.writePump(sub)
	go h.readPump(sub)
}

// Run subscribes to redis pub/sub channels published by the indexer and fans
// messages out. Block until ctx is cancelled.
func (h *Hub) Run(ctx context.Context) error {
	if h.rdb == nil {
		return nil
	}
	pubsub := h.rdb.PSubscribe(ctx, "explorer.*")
	defer pubsub.Close()
	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m, ok := <-ch:
			if !ok {
				return nil
			}
			channel := chFromKey(m.Channel)
			h.broadcast(channel, []byte(m.Payload))
		}
	}
}

func (h *Hub) broadcast(channel string, payload []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	msg, _ := json.Marshal(map[string]any{"channel": channel, "payload": json.RawMessage(payload)})
	for sub := range h.subscribers {
		sub.mu.Lock()
		_, ok := sub.channels[channel]
		sub.mu.Unlock()
		if !ok {
			continue
		}
		select {
		case sub.send <- msg:
			apimetrics.WSMessages.Inc()
		default:
			apimetrics.WSDropped.Inc()
			// slow consumer; drop the message rather than block the hub
		}
	}
}

func (h *Hub) writePump(s *subscription) {
	tick := time.NewTicker(pingPeriod)
	defer func() {
		tick.Stop()
		s.conn.Close()
		h.mu.Lock()
		delete(h.subscribers, s)
		apimetrics.WSSubscribers.Set(float64(len(h.subscribers)))
		h.mu.Unlock()
	}()
	for {
		select {
		case msg, ok := <-s.send:
			if !ok {
				return
			}
			_ = s.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := s.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-tick.C:
			_ = s.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := s.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

type clientCmd struct {
	Action   string   `json:"action"` // subscribe | unsubscribe | ping
	Channels []string `json:"channels"`
}

func (h *Hub) readPump(s *subscription) {
	defer s.conn.Close()
	for {
		_, msg, err := s.conn.ReadMessage()
		if err != nil {
			return
		}
		var cmd clientCmd
		if err := json.Unmarshal(msg, &cmd); err != nil {
			continue
		}
		s.mu.Lock()
		switch cmd.Action {
		case "subscribe":
			for _, c := range cmd.Channels {
				if len(s.channels) >= maxChannelsPer {
					break
				}
				s.channels[c] = struct{}{}
			}
		case "unsubscribe":
			for _, c := range cmd.Channels {
				delete(s.channels, c)
			}
		case "ping":
			// echo a pong frame so the client can verify liveness without
			// relying on the server's 30s ping timer. Non-blocking.
			pong, _ := json.Marshal(map[string]any{"channel": "pong", "payload": time.Now().Unix()})
			select {
			case s.send <- pong:
			default:
			}
		}
		s.mu.Unlock()
	}
}

// chFromKey extracts "blocks" from "explorer.blocks".
func chFromKey(key string) string {
	if len(key) > len("explorer.") {
		return key[len("explorer."):]
	}
	return key
}
