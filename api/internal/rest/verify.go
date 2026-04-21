// verify.go pushes contract verification jobs into `verification_queue`,
// where the verifier worker picks them up. The API only writes the request —
// compilation happens out-of-band so the API stays read-mostly.
package rest

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
)

type verifyReq struct {
	Address          string          `json:"address"`
	ContractName     string          `json:"contract_name"`
	CompilerVersion  string          `json:"compiler_version"`
	OptimizerEnabled bool            `json:"optimizer_enabled"`
	OptimizerRuns    int             `json:"optimizer_runs"`
	EVMVersion       string          `json:"evm_version"`
	License          string          `json:"license"`
	Source           json.RawMessage `json:"source"`
	File             string          `json:"file"`
}

func (s *Server) handleVerifySubmit(w http.ResponseWriter, r *http.Request) {
	var req verifyReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, 400, "invalid json")
		return
	}
	addr := strings.TrimPrefix(strings.TrimPrefix(req.Address, "0x"), "0X")
	if len(addr) != 40 {
		writeErr(w, 400, "address must be 20 bytes")
		return
	}
	b, err := hexBytes(addr)
	if err != nil {
		writeErr(w, 400, "invalid address hex")
		return
	}
	if len(req.Source) == 0 {
		writeErr(w, 400, "source required")
		return
	}
	// Wrap a single-source body in solc standard-json shape if it isn't one
	// already — friendlier for users posting from the web form.
	src := req.Source
	if !looksLikeStandardJSON(src) {
		std, _ := json.Marshal(map[string]any{
			"language": "Solidity",
			"sources":  json.RawMessage(src),
			"settings": map[string]any{
				"optimizer": map[string]any{
					"enabled": req.OptimizerEnabled,
					"runs":    req.OptimizerRuns,
				},
				"evmVersion": req.EVMVersion,
				"outputSelection": map[string]any{
					"*": map[string]any{"*": []string{"abi", "evm.deployedBytecode"}},
				},
			},
		})
		src = std
	}
	var id int64
	if err := s.Store.Pool.QueryRow(r.Context(), `
		INSERT INTO verification_queue (address, source, compiler, optimizer, runs, contract, file)
		VALUES ($1, $2::jsonb, $3, $4, NULLIF($5,0), NULLIF($6,''), NULLIF($7,''))
		RETURNING id`,
		b, string(src), req.CompilerVersion, req.OptimizerEnabled, req.OptimizerRuns,
		req.ContractName, req.File).Scan(&id); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeData(w, map[string]any{"id": id, "status": "pending"})
}

func (s *Server) handleVerifyStatus(w http.ResponseWriter, r *http.Request) {
	addr := strings.TrimPrefix(strings.TrimPrefix(chi.URLParam(r, "address"), "0x"), "0X")
	if len(addr) != 40 {
		writeErr(w, 400, "address must be 20 bytes")
		return
	}
	b, err := hexBytes(addr)
	if err != nil {
		writeErr(w, 400, "invalid hex")
		return
	}
	row := s.Store.Pool.QueryRow(r.Context(), `
		SELECT id, status, COALESCE(match_kind,''), COALESCE(error,''), updated_at
		  FROM verification_queue WHERE address=$1
		 ORDER BY id DESC LIMIT 1`, b)
	var (
		id            int64
		status, kind  string
		errStr        string
		updated       interface{}
	)
	if err := row.Scan(&id, &status, &kind, &errStr, &updated); err != nil {
		writeErr(w, 404, "no verification job for this address")
		return
	}
	out := map[string]any{
		"id":         id,
		"status":     status,
		"updated_at": updated,
	}
	if kind != "" {
		out["match_kind"] = kind
	}
	if errStr != "" {
		out["error"] = errStr
	}
	writeData(w, out)
}

// looksLikeStandardJSON returns true for a JSON object containing the keys
// solc expects ("language" + "sources" or "settings"). When false, the API
// wraps the body in standard JSON automatically.
func looksLikeStandardJSON(raw []byte) bool {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return false
	}
	_, hasLang := m["language"]
	_, hasSettings := m["settings"]
	return hasLang || hasSettings
}
