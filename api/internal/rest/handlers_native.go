package rest

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// handleNativeList returns a handler for a whitelisted native-module list query.
func (s *Server) handleNativeList(key string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		out, err := s.Store.NativeList(r.Context(), key, atoiDefault(r.URL.Query().Get("limit"), 100))
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeData(w, out)
	}
}

// handleNativeEntity returns a handler for a native-module entity detail
// (state row + event timeline). The {id} URL param is the entity key.
func (s *Server) handleNativeEntity(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		out, err := s.Store.NativeEntity(r.Context(), kind, id)
		if err != nil {
			writeErr(w, 404, err.Error())
			return
		}
		writeData(w, out)
	}
}
