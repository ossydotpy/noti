package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/ossydotpy/noti/server/internal/lifecycle"
	"github.com/ossydotpy/noti/server/internal/problem"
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

func isAdminSendPath(method string, path string) bool {
	if method != http.MethodPost {
		return false
	}
	if !strings.HasPrefix(path, "/api/v1/admin/projects/") {
		return false
	}
	if strings.HasSuffix(path, "/notifications/send") || strings.HasSuffix(path, "/broadcasts") {
		return true
	}
	return strings.Contains(path, "/topics/") && strings.HasSuffix(path, "/send")
}

func computeRequestHash(method string, path string, body []byte) string {
	sum := sha256.Sum256([]byte(method + path + string(body)))
	return hex.EncodeToString(sum[:])
}

func loadClaimOutcome(ctx context.Context, queries *store.Queries, projectID pgtype.UUID, request idempotencyRequest) (lifecycle.IdempotencyClaimState, string, int, error) {
	claim, err := queries.GetIdempotencyClaim(ctx, store.GetIdempotencyClaimParams{ProjectID: projectID, Key: request.Key})
	if errors.Is(err, pgx.ErrNoRows) {
		return lifecycle.IdempotencyAbsent, "", 0, nil
	}
	if err != nil {
		return lifecycle.IdempotencyAbsent, "", 0, err
	}
	var expiresAt *time.Time
	if claim.ExpiresAt.Valid {
		expiresAt = &claim.ExpiresAt.Time
	}
	state := lifecycle.IdempotencyClaimStateFor(true, claim.RequestHash, request.Hash, claim.ResponseStatus.Valid, expiresAt, time.Now().UTC())
	if state == lifecycle.IdempotencyExpired {
		if err := queries.DeleteIdempotencyClaim(ctx, store.DeleteIdempotencyClaimParams{ProjectID: projectID, Key: request.Key}); err != nil {
			return lifecycle.IdempotencyAbsent, "", 0, err
		}
		return lifecycle.IdempotencyAbsent, "", 0, nil
	}
	return state, claim.ResponseBody.String, int(claim.ResponseStatus.Int32), nil
}

func claimProblem(state lifecycle.IdempotencyClaimState) *problem.Problem {
	if state == lifecycle.IdempotencyConflict {
		return problem.NewWithCode(http.StatusConflict, "idempotency_key_conflict", "idempotency key already used with a different request")
	}
	return problem.NewWithCode(http.StatusConflict, "idempotency_in_progress", "idempotent request already in progress")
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

func runIdempotentCreate(ctx context.Context, deps RouterDeps, projectID pgtype.UUID, request idempotencyRequest, hasRequest bool, createProblem string, commitProblem string, create idempotentCreateFunc) (int, []byte, *problem.Problem) {
	for attempt := 0; attempt < 3; attempt++ {
		tx, err := deps.Pool.Begin(ctx)
		if err != nil {
			return 0, nil, problem.New(http.StatusInternalServerError, "failed to begin transaction")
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
				state, storedBody, storedStatus, outcomeErr := loadClaimOutcome(ctx, deps.Queries, projectID, request)
				if outcomeErr != nil {
					return 0, nil, problem.New(http.StatusInternalServerError, "failed to read idempotency claim")
				}
				if state == lifecycle.IdempotencyAbsent {
					continue
				}
				if state != lifecycle.IdempotencyCompleted {
					return 0, nil, claimProblem(state)
				}
				return storedStatus, []byte(storedBody), nil
			}
			if claimErr != nil {
				_ = tx.Rollback(ctx)
				return 0, nil, problem.New(http.StatusInternalServerError, "failed to claim idempotency key")
			}
		}
		status, responseBytes, err := create(ctx, txQueries, tx)
		if err != nil {
			_ = tx.Rollback(ctx)
			return 0, nil, problem.New(http.StatusInternalServerError, createProblem)
		}
		if hasRequest && request.Key != "" {
			if err := completeIdempotencyClaim(ctx, txQueries, projectID, request, status, responseBytes); err != nil {
				_ = tx.Rollback(ctx)
				return 0, nil, problem.New(http.StatusInternalServerError, "failed to complete idempotency claim")
			}
		}
		if err := tx.Commit(ctx); err != nil {
			_ = tx.Rollback(ctx)
			return 0, nil, problem.New(http.StatusInternalServerError, commitProblem)
		}
		return status, responseBytes, nil
	}
	return 0, nil, problem.NewWithCode(http.StatusConflict, "idempotency_in_progress", "idempotent request already in progress")
}

func adminProjectSlugFromPath(path string) (string, bool) {
	const prefix = "/api/v1/admin/projects/"
	if !strings.HasPrefix(path, prefix) {
		return "", false
	}
	rest := strings.TrimPrefix(path, prefix)
	slug, _, found := strings.Cut(rest, "/")
	if !found || slug == "" {
		return "", false
	}
	decoded, err := url.PathUnescape(slug)
	if err != nil {
		return "", false
	}
	return decoded, true
}

func respondIdempotentClaim(w http.ResponseWriter, r *http.Request, queries *store.Queries, projectID pgtype.UUID, request idempotencyRequest, next http.Handler) {
	state, storedBody, storedStatus, err := loadClaimOutcome(r.Context(), queries, projectID, request)
	if err != nil {
		problem.Write(w, http.StatusServiceUnavailable, "database is not ready")
		return
	}
	switch state {
	case lifecycle.IdempotencyAbsent:
		next.ServeHTTP(w, r)
	case lifecycle.IdempotencyCompleted:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(storedStatus)
		_, _ = w.Write([]byte(storedBody))
	default:
		problem.Respond(w, claimProblem(state))
	}
}

func adminIdempotencyMiddleware(queries *store.Queries) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isAdminSendPath(r.Method, r.URL.Path) {
				next.ServeHTTP(w, r)
				return
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				problem.Write(w, http.StatusBadRequest, "failed to read request body")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
			hash := computeRequestHash(r.Method, r.URL.Path, body)
			request := idempotencyRequest{Key: key, Hash: hash, RawBody: body}
			ctx := context.WithValue(r.Context(), idempotencyKeyContextKey, request)
			r = r.WithContext(ctx)
			if key == "" {
				next.ServeHTTP(w, r)
				return
			}
			slug, ok := adminProjectSlugFromPath(r.URL.Path)
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			project, err := queries.GetProjectBySlug(r.Context(), slug)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			respondIdempotentClaim(w, r, queries, project.ID, request, next)
		})
	}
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
				problem.Write(w, http.StatusBadRequest, "failed to read request body")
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
				problem.Write(w, http.StatusInternalServerError, "project context missing")
				return
			}
			request := idempotencyRequest{Key: key, Hash: hash, RawBody: body}
			respondIdempotentClaim(w, r.WithContext(ctx), queries, projectID, request, next)
		})
	}
}
