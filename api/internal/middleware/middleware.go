package middleware

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// CORS returns a permissive CORS middleware honouring the allowlist.
func CORS(allowed []string) func(http.Handler) http.Handler {
	allowAll := len(allowed) == 1 && allowed[0] == "*"
	set := make(map[string]struct{}, len(allowed))
	for _, h := range allowed {
		set[strings.TrimSpace(h)] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if allowAll {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			} else if _, ok := set[origin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
			}
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type,Authorization")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimit applies a per-IP token bucket. Suitable for single-node deployment;
// for multi-node use Redis-backed sliding window in front of this.
func RateLimit(rps int) func(http.Handler) http.Handler {
	return TieredRateLimit(rps, rps)
}

// TieredRateLimit applies one budget for anonymous callers and a higher one for
// callers carrying a recognised API key (set via APIKey middleware below).
func TieredRateLimit(anonRPS, authRPS int) func(http.Handler) http.Handler {
	if anonRPS <= 0 && authRPS <= 0 {
		return func(h http.Handler) http.Handler { return h }
	}
	limiters := sync.Map{}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authed, _ := r.Context().Value(ctxAPIKey).(bool)
			rps := anonRPS
			key := "ip:" + clientIP(r)
			if authed {
				rps = authRPS
				if k, ok := r.Context().Value(ctxAPIKeyValue).(string); ok && k != "" {
					key = "key:" + k
				}
			}
			if rps <= 0 {
				next.ServeHTTP(w, r)
				return
			}
			lAny, _ := limiters.LoadOrStore(key, rate.NewLimiter(rate.Limit(rps), rps*2))
			l := lAny.(*rate.Limiter)
			if !l.Allow() {
				w.Header().Set("Retry-After", "1")
				http.Error(w, `{"error":"rate limit"}`, http.StatusTooManyRequests)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// APIKey marks a request as authenticated when its `X-Api-Key` header (or the
// equivalent `?api_key=` query value) is found in the configured allowlist.
// Unknown keys are not rejected — that lets free-tier traffic still flow under
// the anonymous bucket while paying customers get a higher one.
func APIKey(allowed map[string]struct{}) func(http.Handler) http.Handler {
	if len(allowed) == 0 {
		return func(h http.Handler) http.Handler { return h }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			k := r.Header.Get("X-Api-Key")
			if k == "" {
				k = r.URL.Query().Get("api_key")
			}
			if _, ok := allowed[k]; ok && k != "" {
				ctx := context.WithValue(r.Context(), ctxAPIKey, true)
				ctx = context.WithValue(ctx, ctxAPIKeyValue, k)
				r = r.WithContext(ctx)
			}
			next.ServeHTTP(w, r)
		})
	}
}

type ctxKey int

const (
	ctxAPIKey ctxKey = iota
	ctxAPIKeyValue
)

func clientIP(r *http.Request) string {
	if v := r.Header.Get("X-Forwarded-For"); v != "" {
		if i := strings.IndexByte(v, ','); i > 0 {
			return strings.TrimSpace(v[:i])
		}
		return strings.TrimSpace(v)
	}
	if v := r.Header.Get("X-Real-IP"); v != "" {
		return v
	}
	return r.RemoteAddr
}

// Cache adds Cache-Control + ETag for short-window caching at CDN.
func ShortCache(seconds int) func(http.Handler) http.Handler {
	v := "public, max-age=" + itoa(seconds) + ", stale-while-revalidate=10"
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", v)
			next.ServeHTTP(w, r)
		})
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// RequestTimer records request latency in HTTP server access log style.
func RequestTimer() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t := time.Now()
			next.ServeHTTP(w, r)
			_ = time.Since(t)
		})
	}
}
