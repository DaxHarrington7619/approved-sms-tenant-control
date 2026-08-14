package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCreateApprovedAssetRetries429AndPreservesBoundary(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-key" {
			t.Fatalf("authorization = %q", got)
		}
		if got := r.Header.Get("Idempotency-Key"); got != "change-42" {
			t.Fatalf("idempotency key = %q", got)
		}
		if calls == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"ok":false,"error":{"message":"try later"},"data":null,"metadata":{}}`))
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"data":{"id":"asset-7"},"error":null,"metadata":{}}`))
	}))
	defer server.Close()

	client := NewSMSClient("test-key")
	client.baseURL = server.URL
	client.sleep = func(context.Context, time.Duration) error { return nil }
	data, err := client.CreateApprovedAsset(context.Background(), "template", "change-42", json.RawMessage(`{"approved":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || string(data) != `{"id":"asset-7"}` {
		t.Fatalf("calls = %d, data = %s", calls, data)
	}
}
