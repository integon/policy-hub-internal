package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/integon/policy-hub-internal/internal/policy"
)

type Handler struct {
	repository     policy.Repository
	allowedOrigins map[string]struct{}
}

func NewHandler(repository policy.Repository, origins []string) *Handler {
	allowed := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		allowed[origin] = struct{}{}
	}
	return &Handler{repository: repository, allowedOrigins: allowed}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /policies", h.listPolicies)
	mux.HandleFunc("GET /policies/{name}/versions/{version}", h.getPolicy)
	mux.HandleFunc("GET /policies/{name}/versions/{version}/definition", h.getDefinition)
	return h.cors(mux)
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok\n"))
}

func (h *Handler) listPolicies(w http.ResponseWriter, r *http.Request) {
	offset, err := queryInt(r, "offset", 0)
	if err != nil || offset < 0 {
		writeError(w, http.StatusBadRequest, "offset must be a non-negative integer")
		return
	}
	limit, err := queryInt(r, "limit", 100)
	if err != nil || limit < 1 || limit > 1000 {
		writeError(w, http.StatusBadRequest, "limit must be between 1 and 1000")
		return
	}

	items, err := h.repository.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "unable to list policies")
		return
	}
	total := len(items)
	start := min(offset, total)
	end := min(start+limit, total)

	writeJSON(w, http.StatusOK, policy.ListResponse{
		Count:      total,
		Pagination: policy.Pagination{Offset: offset, Limit: limit, Total: total},
		Data:       items[start:end],
		Meta: policy.ResponseMeta{
			TraceID: randomID(), Timestamp: time.Now().UTC().Format(time.RFC3339Nano), RequestID: randomID(),
		},
	})
}

func (h *Handler) getPolicy(w http.ResponseWriter, r *http.Request) {
	name, version := r.PathValue("name"), r.PathValue("version")
	item, err := h.repository.Get(name, version)
	if err != nil {
		writeError(w, http.StatusNotFound, "policy not found")
		return
	}
	writeJSON(w, http.StatusOK, policy.DataResponse{Data: item})
}

func (h *Handler) getDefinition(w http.ResponseWriter, r *http.Request) {
	content, err := h.repository.GetDefinition(r.PathValue("name"), r.PathValue("version"))
	if err != nil {
		writeError(w, http.StatusNotFound, "policy definition not found")
		return
	}
	w.Header().Set("Content-Type", "text/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

func (h *Handler) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if _, ok := h.allowedOrigins[origin]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Add("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			}
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func queryInt(r *http.Request, key string, fallback int) (int, error) {
	value := r.URL.Query().Get(key)
	if value == "" {
		return fallback, nil
	}
	return strconv.Atoi(value)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{
		"code": status, "message": message, "description": message, "moreInfo": "", "error": []any{},
	})
}

func randomID() string {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return strings.ReplaceAll(time.Now().UTC().Format("20060102150405.000000000"), ".", "")
	}
	return hex.EncodeToString(bytes[:])
}
