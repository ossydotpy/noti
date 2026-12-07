package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ossydotpy/noti/server/internal/store"
)

type idempotencyContextKey string

const (
	idempotencyKeyContextKey     idempotencyContextKey = "idempotency_key"
	idempotencyHashContextKey    idempotencyContextKey = "idempotency_hash"
	idempotencyRawBodyContextKey idempotencyContextKey = "idempotency_raw_body"
)

type idempotencyRequest struct {
	Key     string
	Hash    string
	RawBody []byte
}

func idempotencyFromContext(ctx context.Context) (idempotencyRequest, bool) {
	value, ok := ctx.Value(idempotencyKeyContextKey).(idempotencyRequest)
	return value, ok
}

func isSendPath(method string, path string) bool {
	if method != http.MethodPost {
		return false
	}
	if path == "/api/v1/notifications/send" {
		return true
	}
	return strings.HasPrefix(path, "/api/v1/topics/") && strings.HasSuffix(path, "/send")
}

func computeRequestHash(method string, path string, body []byte) string {
	sum := sha256.Sum256([]byte(method + path + string(body)))
	return hex.EncodeToString(sum[:])
}

func writeCodedProblem(w http.ResponseWriter, status int, code string, detail string) {
	problem := newProblemWithCode(status, code, detail)
	encoded, err := json.Marshal(problem)
	if err != nil {
		return
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_, _ = w.Write(encoded)
}

func idempotencyMiddleware(queries *store.Queries) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isSendPath(r.Method, r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				writeProblem(w, http.StatusBadRequest, "failed to read request body")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
			hash := computeRequestHash(r.Method, r.URL.Path, body)
			ctx := context.WithValue(r.Context(), idempotencyKeyContextKey, idempotencyRequest{Key: key, Hash: hash, RawBody: body})
			if key == "" {
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			projectID, ok := ProjectIDFromContext(ctx)
			if !ok {
				writeProblem(w, http.StatusInternalServerError, "project context missing")
				return
			}
			claim, err := queries.GetIdempotencyClaim(r.Context(), store.GetIdempotencyClaimParams{ProjectID: projectID, Key: key})
			if errors.Is(err, pgx.ErrNoRows) {
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			if err != nil {
				writeProblem(w, http.StatusServiceUnavailable, "database is not ready")
				return
			}
			now := time.Now().UTC()
			if claim.ExpiresAt.Valid && !claim.ExpiresAt.Time.After(now) {
				if err := queries.DeleteIdempotencyClaim(r.Context(), store.DeleteIdempotencyClaimParams{ProjectID: projectID, Key: key}); err != nil {
					writeProblem(w, http.StatusInternalServerError, "failed to reclaim idempotency key")
					return
				}
				next.ServeHTTP(w, r.WithContext(ctx))
				return
			}
			if claim.RequestHash != hash {
				writeCodedProblem(w, http.StatusConflict, "idempotency_key_conflict", "idempotency key already used with a different request")
				return
			}
			if !claim.ResponseStatus.Valid {
				writeCodedProblem(w, http.StatusConflict, "idempotency_in_progress", "idempotent request already in progress")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(int(claim.ResponseStatus.Int32))
			if claim.ResponseBody.Valid {
				_, _ = w.Write([]byte(claim.ResponseBody.String))
			}
		})
	}
}
