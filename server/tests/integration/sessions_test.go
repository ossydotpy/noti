// mint SAT happy path returns 201 Bearer pair with valid SAT claims and hashed SRT row
// mint for unknown subscriber returns 404 not_found
// mint for inactive subscriber returns 404 not_found
// mint expiry requests over server maxima are capped in response JWT and stored SRT
// refresh rotates to a new pair and reuse of the old SRT returns 401 invalid_token
// refresh with garbage expired or revoked SRT returns 401 invalid_token
// revoke returns count of live refresh tokens and blocks their refresh while unknown subscriber returns 404
// outstanding SAT remains valid for feed reads after revoke-all
// SAT middleware rejects missing header with 401 invalid_token
// SAT middleware rejects non-Bearer scheme with 401 invalid_token
// SAT middleware rejects an ns_live_ API key with 401 invalid_token
// SAT middleware rejects a bad-signature token with 401 invalid_token
// SAT middleware rejects an expired token with 401 token_expired
// SAT middleware rejects wrong audience with 401 invalid_token
// SAT middleware rejects wrong issuer with 401 invalid_token
// SAT middleware rejects a token missing the in_app scope with 401 invalid_token
// SAT middleware rejects a token whose subscriber was deactivated after mint with 401 invalid_token
// inactive_subscriber_matrix
// refresh_for_inactive_subscriber_returns_401_and_does_not_rotate
// sat_jti_present_and_same_second_mints_differ

package integration_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func runSessions(t *testing.T, client *http.Client, server *httptest.Server, pool *pgxpool.Pool, keys seededKeys) {
	var sessionUserID, firstSAT, firstSRT string
	t.Run("mint SAT happy path returns 201 Bearer pair with valid SAT claims and hashed SRT row", func(t *testing.T) {
		sessionUserID = createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"session-user"}`)
		status, _, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"session-user"}`)
		if status != http.StatusCreated {
			t.Fatalf("mint session: got status %d, want 201 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		wantKeys := []string{"access_token", "refresh_token", "token_type", "expires_in", "subscriber_id", "external_id"}
		for _, key := range wantKeys {
			if _, present := decoded[key]; !present {
				t.Fatalf("mint session body %s missing key %q", body, key)
			}
		}
		firstSAT = stringField(t, decoded, "access_token")
		firstSRT = stringField(t, decoded, "refresh_token")
		if !strings.HasPrefix(firstSAT, "ns_sat_") {
			t.Fatalf("access token %q missing ns_sat_ prefix", firstSAT)
		}
		if !strings.HasPrefix(firstSRT, "ns_srt_") {
			t.Fatalf("refresh token %q missing ns_srt_ prefix", firstSRT)
		}
		if decoded["token_type"] != "Bearer" || decoded["expires_in"] != float64(900) || decoded["subscriber_id"] != sessionUserID || decoded["external_id"] != "session-user" {
			t.Fatalf("mint session fields mismatch: %s", body)
		}
		claims := parseSATClaims(t, firstSAT, testSATSecret)
		if claims["sub"] != sessionUserID || claims["ext_id"] != "session-user" || claims["pid"] != keys.projectID.String() || claims["aud"] != "in_app" || claims["iss"] != "noti" || claims["type"] != "sat" {
			t.Fatalf("SAT claims mismatch: %v", claims)
		}
		scope, ok := claims["scope"].([]any)
		if !ok || len(scope) != 1 || scope[0] != "in_app" {
			t.Fatalf("SAT scope mismatch: %v", claims["scope"])
		}
		exp, _ := claims["exp"].(float64)
		iat, _ := claims["iat"].(float64)
		if exp-iat != 900 {
			t.Fatalf("SAT lifetime: got exp-iat %v, want 900", exp-iat)
		}
		var hashedRows int
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM subscriber_refresh_tokens WHERE token_hash = $1", hashRefreshToken(firstSRT)).Scan(&hashedRows); err != nil {
			t.Fatalf("count hashed SRT rows: %v", err)
		}
		if hashedRows != 1 {
			t.Fatalf("hashed SRT rows: got %d, want 1", hashedRows)
		}
		var rawRows int
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM subscriber_refresh_tokens WHERE token_hash = $1", firstSRT).Scan(&rawRows); err != nil {
			t.Fatalf("count raw SRT rows: %v", err)
		}
		if rawRows != 0 {
			t.Fatalf("raw SRT rows: got %d, want 0 (SRT must be stored hashed)", rawRows)
		}
	})

	t.Run("mint for unknown subscriber returns 404 not_found", func(t *testing.T) {
		status, header, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"ghost-user"}`)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
	})

	t.Run("mint for inactive subscriber returns 404 not_found", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"inactive-user","is_active":false}`)
		status, header, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"inactive-user"}`)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
	})

	t.Run("mint expiry requests over server maxima are capped in response JWT and stored SRT", func(t *testing.T) {
		before := time.Now().UTC()
		status, _, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"session-user","expires_in":99999,"refresh_expires_in":99999999}`)
		after := time.Now().UTC()
		if status != http.StatusCreated {
			t.Fatalf("mint capped expiry: got status %d, want 201 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if decoded["expires_in"] != float64(3600) {
			t.Fatalf("capped expires_in: got %v, want 3600 (%s)", decoded["expires_in"], body)
		}
		claims := parseSATClaims(t, stringField(t, decoded, "access_token"), testSATSecret)
		exp, _ := claims["exp"].(float64)
		iat, _ := claims["iat"].(float64)
		if exp-iat != 3600 {
			t.Fatalf("capped SAT lifetime: got exp-iat %v, want 3600", exp-iat)
		}
		var expiresAt time.Time
		if err := pool.QueryRow(context.Background(), "SELECT expires_at FROM subscriber_refresh_tokens WHERE token_hash = $1", hashRefreshToken(stringField(t, decoded, "refresh_token"))).Scan(&expiresAt); err != nil {
			t.Fatalf("read stored SRT expiry: %v", err)
		}
		earliest := before.Add(7776000 * time.Second).Add(-10 * time.Second)
		latest := after.Add(7776000 * time.Second).Add(10 * time.Second)
		if expiresAt.Before(earliest) || expiresAt.After(latest) {
			t.Fatalf("stored SRT expiry: got %v, want within [%v, %v]", expiresAt, earliest, latest)
		}
	})

	t.Run("refresh rotates to a new pair and reuse of the old SRT returns 401 invalid_token", func(t *testing.T) {
		status, _, body := refreshSessionViaAPI(t, client, server.URL, firstSRT)
		if status != http.StatusOK {
			t.Fatalf("refresh happy path: got status %d, want 200 (%s)", status, body)
		}
		rotated := decodeObject(t, body)
		rotatedSAT := stringField(t, rotated, "access_token")
		rotatedSRT := stringField(t, rotated, "refresh_token")
		if rotatedSRT == firstSRT || rotatedSAT == "" {
			t.Fatalf("refresh did not rotate token pair: %s", body)
		}
		parseSATClaims(t, rotatedSAT, testSATSecret)
		if rotated["subscriber_id"] != sessionUserID || rotated["external_id"] != "session-user" || rotated["token_type"] != "Bearer" || rotated["expires_in"] != float64(900) {
			t.Fatalf("refresh response mismatch: %s", body)
		}
		status, header, body := refreshSessionViaAPI(t, client, server.URL, firstSRT)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
		status, _, body = refreshSessionViaAPI(t, client, server.URL, rotatedSRT)
		if status != http.StatusOK {
			t.Fatalf("second rotation with new SRT: got status %d, want 200 (%s)", status, body)
		}
		second := decodeObject(t, body)
		if stringField(t, second, "refresh_token") == rotatedSRT {
			t.Fatalf("second rotation did not rotate token pair: %s", body)
		}
	})

	t.Run("refresh with garbage expired or revoked SRT returns 401 invalid_token", func(t *testing.T) {
		status, header, body := refreshSessionViaAPI(t, client, server.URL, "ns_srt_garbage-value")
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
		status, _, body = mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"session-user"}`)
		if status != http.StatusCreated {
			t.Fatalf("mint for expired SRT case: got status %d (%s)", status, body)
		}
		expiredSRT := stringField(t, decodeObject(t, body), "refresh_token")
		if _, err := pool.Exec(context.Background(), "UPDATE subscriber_refresh_tokens SET expires_at = now() - interval '1 hour' WHERE token_hash = $1", hashRefreshToken(expiredSRT)); err != nil {
			t.Fatalf("backdate SRT expiry: %v", err)
		}
		status, header, body = refreshSessionViaAPI(t, client, server.URL, expiredSRT)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
		status, _, body = mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"session-user"}`)
		if status != http.StatusCreated {
			t.Fatalf("mint for revoked SRT case: got status %d (%s)", status, body)
		}
		revokedSRT := stringField(t, decodeObject(t, body), "refresh_token")
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/sessions/revoke", keys.valid, []byte(`{"subscriber_external_id":"session-user"}`), nil)
		if status != http.StatusOK {
			t.Fatalf("revoke for revoked SRT case: got status %d (%s)", status, body)
		}
		status, header, body = refreshSessionViaAPI(t, client, server.URL, revokedSRT)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("revoke returns count of live refresh tokens and blocks their refresh while unknown subscriber returns 404", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"revoke-user"}`)
		_, _, bodyOne := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"revoke-user"}`)
		_, _, bodyTwo := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"revoke-user"}`)
		srtOne := stringField(t, decodeObject(t, bodyOne), "refresh_token")
		srtTwo := stringField(t, decodeObject(t, bodyTwo), "refresh_token")
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/sessions/revoke", keys.valid, []byte(`{"subscriber_external_id":"revoke-user"}`), nil)
		if status != http.StatusOK {
			t.Fatalf("revoke sessions: got status %d, want 200 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if decoded["revoked_count"] != float64(2) || decoded["external_id"] != "revoke-user" || decoded["subscriber_id"] == nil || decoded["subscriber_id"] == "" {
			t.Fatalf("revoke response mismatch: %s", body)
		}
		for _, rawSRT := range []string{srtOne, srtTwo} {
			status, _, body = refreshSessionViaAPI(t, client, server.URL, rawSRT)
			if status != http.StatusUnauthorized {
				t.Fatalf("refresh after revoke: got status %d, want 401 (%s)", status, body)
			}
			if decodeObject(t, body)["code"] != "invalid_token" {
				t.Fatalf("refresh after revoke code: got %s, want invalid_token", body)
			}
		}
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/sessions/revoke", keys.valid, []byte(`{"subscriber_external_id":"ghost-user"}`), nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
	})

	t.Run("outstanding SAT remains valid for feed reads after revoke-all", func(t *testing.T) {
		sat := mintSATFor(t, client, server.URL, keys.valid, "revoke-user")
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/sessions/revoke", keys.valid, []byte(`{"subscriber_external_id":"revoke-user"}`), nil)
		if status != http.StatusOK {
			t.Fatalf("revoke before feed check: got status %d (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", sat, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed with SAT after revoke-all: got status %d, want 200 (%s)", status, body)
		}
	})
}

func runSATMiddleware(t *testing.T, client *http.Client, server *httptest.Server, pool *pgxpool.Pool, keys seededKeys) {
	createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"matrix-user"}`)
	var matrixSAT string
	var matrixClaims jwt.MapClaims

	t.Run("SAT middleware rejects missing header with 401 invalid_token", func(t *testing.T) {
		matrixSAT = mintSATFor(t, client, server.URL, keys.valid, "matrix-user")
		matrixClaims = parseSATClaims(t, matrixSAT, testSATSecret)
		status, _, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", matrixSAT, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("feed with valid SAT: got status %d, want 200 (%s)", status, body)
		}
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", "", nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("SAT middleware rejects non-Bearer scheme with 401 invalid_token", func(t *testing.T) {
		status, header, body := doRawRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", "Token "+matrixSAT, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("SAT middleware rejects an ns_live_ API key with 401 invalid_token", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", keys.valid, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("SAT middleware rejects a bad-signature token with 401 invalid_token", func(t *testing.T) {
		forged := craftSAT(t, cloneClaims(matrixClaims), "wrong-secret-value")
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", forged, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("SAT middleware rejects an expired token with 401 token_expired", func(t *testing.T) {
		claims := cloneClaims(matrixClaims)
		nowSeconds := float64(time.Now().Unix())
		claims["iat"] = nowSeconds - 7200
		claims["exp"] = nowSeconds - 3600
		expired := craftSAT(t, claims, testSATSecret)
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", expired, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "token_expired")
	})

	t.Run("SAT middleware rejects wrong audience with 401 invalid_token", func(t *testing.T) {
		claims := cloneClaims(matrixClaims)
		claims["aud"] = "other_audience"
		forged := craftSAT(t, claims, testSATSecret)
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", forged, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("SAT middleware rejects wrong issuer with 401 invalid_token", func(t *testing.T) {
		claims := cloneClaims(matrixClaims)
		claims["iss"] = "other-issuer"
		forged := craftSAT(t, claims, testSATSecret)
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", forged, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("SAT middleware rejects a token missing the in_app scope with 401 invalid_token", func(t *testing.T) {
		claims := cloneClaims(matrixClaims)
		delete(claims, "scope")
		forged := craftSAT(t, claims, testSATSecret)
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", forged, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})

	t.Run("SAT middleware rejects a token whose subscriber was deactivated after mint with 401 invalid_token", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"matrix-off-user"}`)
		sat := mintSATFor(t, client, server.URL, keys.valid, "matrix-off-user")
		if _, err := pool.Exec(context.Background(), "UPDATE subscribers SET is_active = false WHERE project_id = $1 AND external_id = 'matrix-off-user'", keys.projectID); err != nil {
			t.Fatalf("deactivate matrix subscriber: %v", err)
		}
		status, header, body := doRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", sat, nil, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
	})
}

func runSessionEdgeCases(t *testing.T, client *http.Client, server *httptest.Server, pool *pgxpool.Pool, keys seededKeys) {
	t.Run("inactive_subscriber_matrix", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"inactive-matrix-user"}`)
		status, _, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"inactive-matrix-user"}`)
		if status != http.StatusCreated {
			t.Fatalf("mint before deactivation: got status %d, want 201 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		sat := stringField(t, decoded, "access_token")
		srt := stringField(t, decoded, "refresh_token")
		if _, err := pool.Exec(context.Background(), "UPDATE subscribers SET is_active = false WHERE project_id = $1 AND external_id = 'inactive-matrix-user'", keys.projectID); err != nil {
			t.Fatalf("deactivate subscriber: %v", err)
		}
		status, header, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"inactive-matrix-user"}`)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
		status, header, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/in-app/sessions/revoke", keys.valid, []byte(`{"subscriber_external_id":"inactive-matrix-user"}`), nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusNotFound, "not_found")
		status, header, body = doRawRequest(t, client, http.MethodGet, server.URL+"/api/v1/in-app", "Bearer "+sat, nil)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
		status, header, body = refreshSessionViaAPI(t, client, server.URL, srt)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
		var revokedAt pgtype.Timestamptz
		if err := pool.QueryRow(context.Background(), "SELECT revoked_at FROM subscriber_refresh_tokens WHERE token_hash = $1", hashRefreshToken(srt)).Scan(&revokedAt); err != nil {
			t.Fatalf("read inactive-matrix SRT row: %v", err)
		}
		if revokedAt.Valid {
			t.Fatalf("refresh after deactivation rotated the SRT: revoked_at = %v, want NULL", revokedAt.Time)
		}
	})

	t.Run("refresh_for_inactive_subscriber_returns_401_and_does_not_rotate", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"refresh-inactive-user"}`)
		status, _, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"refresh-inactive-user"}`)
		if status != http.StatusCreated {
			t.Fatalf("mint for refresh-inactive user: got status %d, want 201 (%s)", status, body)
		}
		srt := stringField(t, decodeObject(t, body), "refresh_token")
		if _, err := pool.Exec(context.Background(), "UPDATE subscribers SET is_active = false WHERE project_id = $1 AND external_id = 'refresh-inactive-user'", keys.projectID); err != nil {
			t.Fatalf("deactivate subscriber: %v", err)
		}
		status, header, body := refreshSessionViaAPI(t, client, server.URL, srt)
		assertProblemCodeBytes(t, status, header, body, http.StatusUnauthorized, "invalid_token")
		var revokedAt pgtype.Timestamptz
		if err := pool.QueryRow(context.Background(), "SELECT revoked_at FROM subscriber_refresh_tokens WHERE token_hash = $1", hashRefreshToken(srt)).Scan(&revokedAt); err != nil {
			t.Fatalf("read refresh-inactive SRT row: %v", err)
		}
		if revokedAt.Valid {
			t.Fatalf("refresh for inactive subscriber rotated the SRT: revoked_at = %v, want NULL", revokedAt.Time)
		}
	})

	t.Run("sat_jti_present_and_same_second_mints_differ", func(t *testing.T) {
		createSubscriberViaAPI(t, client, server.URL, keys.valid, `{"external_id":"jti-user"}`)
		status, _, body := mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"jti-user"}`)
		if status != http.StatusCreated {
			t.Fatalf("first jti mint: got status %d, want 201 (%s)", status, body)
		}
		firstToken := stringField(t, decodeObject(t, body), "access_token")
		status, _, body = mintSession(t, client, server.URL, keys.valid, `{"subscriber_external_id":"jti-user"}`)
		if status != http.StatusCreated {
			t.Fatalf("second jti mint: got status %d, want 201 (%s)", status, body)
		}
		secondToken := stringField(t, decodeObject(t, body), "access_token")
		if firstToken == secondToken {
			t.Fatal("back-to-back mints produced identical access tokens")
		}
		firstClaims := parseSATClaims(t, firstToken, testSATSecret)
		secondClaims := parseSATClaims(t, secondToken, testSATSecret)
		firstJTI, _ := firstClaims["jti"].(string)
		secondJTI, _ := secondClaims["jti"].(string)
		if firstJTI == "" || secondJTI == "" {
			t.Fatalf("SAT jti missing or empty: first %q second %q", firstJTI, secondJTI)
		}
		if firstJTI == secondJTI {
			t.Fatalf("back-to-back mints share jti %q", firstJTI)
		}
	})
}
