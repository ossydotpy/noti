// device create by subscriber_external_id returns 201
// device create by subscriber_id returns 201
// device create with neither subscriber reference returns 422 naming both fields
// device create with both subscriber references returns 422 naming both fields
// device create with an unsupported platform returns 422 fields.platform
// device create with missing push_token returns 422 fields.push_token
// device create for an absent subscriber returns 404
// device token re-register transfers ownership returns 200 and a single row
// device soft delete returns 204 and excludes the device from subscriber devices
// device delete absent or cross-project returns 404
// device re-register of a deleted token reactivates it and returns 200

package integration_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func runDevices(t *testing.T, client *http.Client, server *httptest.Server, pool *pgxpool.Pool, keys seededKeys, otherKey string, sub1ID string) {
	var device2ID string
	t.Run("device create by subscriber_external_id returns 201", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"push_token":"token-1","platform":"android","subscriber_external_id":"sub-1"}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("create device by external id: got status %d, want 201 (%s)", status, body)
		}
	})

	t.Run("device create by subscriber_id returns 201", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(fmt.Sprintf(`{"push_token":"token-2","platform":"ios","subscriber_id":%q}`, sub1ID)), nil)
		if status != http.StatusCreated {
			t.Fatalf("create device by subscriber id: got status %d, want 201 (%s)", status, body)
		}
		device2ID = stringField(t, decodeObject(t, body), "id")
	})

	t.Run("device create with neither subscriber reference returns 422 naming both fields", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"push_token":"token-neither","platform":"web"}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("device neither reference: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		for _, field := range []string{"subscriber_external_id", "subscriber_id"} {
			if _, present := fields[field]; !present {
				t.Fatalf("device neither reference: fields missing %q (%s)", field, body)
			}
		}
	})

	t.Run("device create with both subscriber references returns 422 naming both fields", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(fmt.Sprintf(`{"push_token":"token-both","platform":"web","subscriber_external_id":"sub-1","subscriber_id":%q}`, sub1ID)), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("device both references: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		for _, field := range []string{"subscriber_external_id", "subscriber_id"} {
			if _, present := fields[field]; !present {
				t.Fatalf("device both references: fields missing %q (%s)", field, body)
			}
		}
	})

	t.Run("device create with an unsupported platform returns 422 fields.platform", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"push_token":"token-platform","platform":"windows","subscriber_external_id":"sub-1"}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("device bad platform: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["platform"]; !present {
			t.Fatalf("device bad platform: fields missing platform (%s)", body)
		}
	})

	t.Run("device create with missing push_token returns 422 fields.push_token", func(t *testing.T) {
		status, header, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"platform":"web","subscriber_external_id":"sub-1"}`), nil)
		if status != http.StatusUnprocessableEntity {
			t.Fatalf("device missing token: got status %d, want 422 (%s)", status, body)
		}
		fields := problemFields(t, header, body, http.StatusUnprocessableEntity, "validation_failed")
		if _, present := fields["push_token"]; !present {
			t.Fatalf("device missing token: fields missing push_token (%s)", body)
		}
	})

	t.Run("device create for an absent subscriber returns 404", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"push_token":"token-ghost","platform":"web","subscriber_external_id":"ghost"}`), nil)
		if status != http.StatusNotFound {
			t.Fatalf("device absent subscriber external: got status %d, want 404 (%s)", status, body)
		}
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"push_token":"token-ghost-2","platform":"web","subscriber_id":"99999999-9999-9999-9999-999999999999"}`), nil)
		if status != http.StatusNotFound {
			t.Fatalf("device absent subscriber id: got status %d, want 404 (%s)", status, body)
		}
	})

	t.Run("device token re-register transfers ownership returns 200 and a single row", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/subscribers", keys.valid, []byte(`{"external_id":"device-owner-two","first_name":"Second"}`), nil)
		if status != http.StatusCreated {
			t.Fatalf("seed second device owner: got status %d (%s)", status, body)
		}
		ownerTwoID := stringField(t, decodeObject(t, body), "id")
		status, _, body = doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"push_token":"token-1","platform":"ios","subscriber_external_id":"device-owner-two"}`), nil)
		if status != http.StatusOK {
			t.Fatalf("transfer device token: got status %d, want 200 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if decoded["subscriber_id"] != ownerTwoID || decoded["platform"] != "ios" {
			t.Fatalf("transferred device mismatch: %s", body)
		}
		var rows int
		if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM devices WHERE project_id = $1 AND push_token = 'token-1'", keys.projectID).Scan(&rows); err != nil {
			t.Fatalf("count transferred token rows: %v", err)
		}
		if rows != 1 {
			t.Fatalf("transferred token rows: got %d, want 1", rows)
		}
		if ownerTwoID == "" || sub1ID == "" {
			t.Fatalf("device owner ids missing")
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers/"+sub1ID, keys.valid, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("get previous owner: got status %d (%s)", status, body)
		}
		for _, item := range decodeObject(t, body)["devices"].([]any) {
			if decodeObjectValue(t, item)["push_token"] == "token-1" {
				t.Fatalf("previous owner still lists transferred token: %s", body)
			}
		}
	})

	t.Run("device soft delete returns 204 and excludes the device from subscriber devices", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodDelete, server.URL+"/api/v1/devices/"+device2ID, keys.valid, nil, nil)
		if status != http.StatusNoContent {
			t.Fatalf("delete device: got status %d, want 204 (%s)", status, body)
		}
		if len(bytes.TrimSpace(body)) != 0 {
			t.Fatalf("delete device body: got %q, want empty", body)
		}
		status, _, body = doRequest(t, client, http.MethodGet, server.URL+"/api/v1/subscribers/"+sub1ID, keys.valid, nil, nil)
		if status != http.StatusOK {
			t.Fatalf("get owner after delete: got status %d (%s)", status, body)
		}
		for _, item := range decodeObject(t, body)["devices"].([]any) {
			if decodeObjectValue(t, item)["push_token"] == "token-2" {
				t.Fatalf("deleted device still listed: %s", body)
			}
		}
		status, _, body = doRequest(t, client, http.MethodDelete, server.URL+"/api/v1/devices/"+device2ID, keys.valid, nil, nil)
		if status != http.StatusNoContent {
			t.Fatalf("delete archived device again: got status %d, want 204 (%s)", status, body)
		}
	})

	t.Run("device delete absent or cross-project returns 404", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodDelete, server.URL+"/api/v1/devices/99999999-9999-9999-9999-999999999999", keys.valid, nil, nil)
		if status != http.StatusNotFound {
			t.Fatalf("delete absent device: got status %d, want 404 (%s)", status, body)
		}
		var token1ID string
		if err := pool.QueryRow(context.Background(), "SELECT id::text FROM devices WHERE project_id = $1 AND push_token = 'token-1'", keys.projectID).Scan(&token1ID); err != nil {
			t.Fatalf("lookup token-1 id: %v", err)
		}
		status, _, body = doRequest(t, client, http.MethodDelete, server.URL+"/api/v1/devices/"+token1ID, otherKey, nil, nil)
		if status != http.StatusNotFound {
			t.Fatalf("delete cross-project device: got status %d, want 404 (%s)", status, body)
		}
	})

	t.Run("device re-register of a deleted token reactivates it and returns 200", func(t *testing.T) {
		status, _, body := doRequest(t, client, http.MethodPost, server.URL+"/api/v1/devices", keys.valid, []byte(`{"push_token":"token-2","platform":"web","subscriber_external_id":"sub-1"}`), nil)
		if status != http.StatusOK {
			t.Fatalf("re-register deleted token: got status %d, want 200 (%s)", status, body)
		}
		decoded := decodeObject(t, body)
		if stringField(t, decoded, "id") != device2ID {
			t.Fatalf("re-registered token id: got %q, want original %q (%s)", decoded["id"], device2ID, body)
		}
		if decoded["is_active"] != true || decoded["platform"] != "web" {
			t.Fatalf("re-registered token not reactivated: %s", body)
		}
	})
}
