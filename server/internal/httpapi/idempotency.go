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
	"github.com/jackc/pgx/v5/pgtype"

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
	if path == "/api/v1/broadcasts" {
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

func completeIdempotencyClaim(ctx context.Context, txQueries *store.Queries, projectID pgtype.UUID, request idempotencyRequest, status int, responseBytes []byte) error {
	stored := append(append([]byte{}, responseBytes...), '\n')
	_, err := txQueries.CompleteIdempotencyClaim(ctx, store.CompleteIdempotencyClaimParams{
		ProjectID:      projectID,
		Key:            request.Key,
		ResponseStatus: pgtype.Int4{Int32: int32(status), Valid: true},
		ResponseBody:   pgtype.Text{String: string(stored), Valid: true},
	})
	return err
}

type idempotentCreateFunc func(ctx context.Context, txQueries *store.Queries, tx pgx.Tx) (int, []byte, error)

func runIdempotentCreate(ctx context.Context, deps RouterDeps, projectID pgtype.UUID, request idempotencyRequest, hasRequest bool, createProblem string, commitProblem string, create idempotentCreateFunc) (int, []byte, *Problem) {
	for attempt := 0; attempt < 3; attempt++ {
		tx, err := deps.Pool.Begin(ctx)
		if err != nil {
			return 0, nil, newProblem(http.StatusInternalServerError, "failed to begin transaction")
		}
		txQueries := deps.Queries.WithTx(tx)
		if hasRequest && request.Key != "" {
			_, claimErr := txQueries.InsertIdempotencyClaim(ctx, store.InsertIdempotencyClaimParams{
				ProjectID:   projectID,
				Key:         request.Key,
				RequestHash: request.Hash,
				ExpiresAt:   pgtype.Timestamptz{Time: time.Now().UTC().Add(24 * time.Hour), Valid: true},
			})
			if errors.Is(claimErr, pgx.ErrNoRows) {
				_ = tx.Rollback(ctx)
				storedBody, storedStatus, outcome, outcomeErr := claimOutcome(ctx, deps, projectID, request)
				if outcomeErr != nil {
					return 0, nil, newProblem(http.StatusInternalServerError, "failed to read idempotency claim")
				}
				if outcome == "retry" {
					continue
				}
				if outcome != "replay" {
					return 0, nil, claimProblem(outcome)
				}
				return storedStatus, []byte(storedBody), nil
			}
			if claimErr != nil {
				_ = tx.Rollback(ctx)
				return 0, nil, newProblem(http.StatusInternalServerError, "failed to claim idempotency key")
			}
		}
		status, responseBytes, err := create(ctx, txQueries, tx)
		if err != nil {
			_ = tx.Rollback(ctx)
			return 0, nil, newProblem(http.StatusInternalServerError, createProblem)
		}
		if hasRequest && request.Key != "" {
			if err := completeIdempotencyClaim(ctx, txQueries, projectID, request, status, responseBytes); err != nil {
				_ = tx.Rollback(ctx)
				return 0, nil, newProblem(http.StatusInternalServerError, "failed to complete idempotency claim")
			}
		}
		if err := tx.Commit(ctx); err != nil {
			_ = tx.Rollback(ctx)
			return 0, nil, newProblem(http.StatusInternalServerError, commitProblem)
		}
		return status, responseBytes, nil
	}
	return 0, nil, newProblemWithCode(http.StatusConflict, "idempotency_in_progress", "idempotent request already in progress")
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
