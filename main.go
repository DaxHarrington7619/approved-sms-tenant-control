package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
)

type server struct {
	registry *TenantRegistry
	sms      *SMSClient
}

type lifecycleRequest struct {
	TenantID string      `json:"tenant_id"`
	State    TenantState `json:"state"`
}

type assetRequest struct {
	TenantID       string          `json:"tenant_id"`
	Kind           string          `json:"kind"`
	Approved       bool            `json:"approved"`
	IdempotencyKey string          `json:"idempotency_key"`
	Payload        json.RawMessage `json:"payload"`
}

func main() {
	apiKey := os.Getenv("INFRAI_API_KEY")
	if apiKey == "" {
		log.Fatal("INFRAI_API_KEY is required")
	}
	s := &server{registry: NewTenantRegistry(), sms: NewSMSClient(apiKey)}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /tenants/onboard", s.onboard)
	mux.HandleFunc("POST /admin/tenants/state", s.changeState)
	mux.HandleFunc("POST /admin/sms-assets", s.createAsset)
	log.Println("sms control plane listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", mux))
}

func (s *server) onboard(w http.ResponseWriter, r *http.Request) {
	var input lifecycleRequest
	if !decode(w, r, &input) || input.TenantID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id is required"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"tenant_id": input.TenantID, "state": s.registry.Onboard(input.TenantID)})
}

func (s *server) changeState(w http.ResponseWriter, r *http.Request) {
	var input lifecycleRequest
	if !decode(w, r, &input) || (input.State != TenantActive && input.State != TenantSuspended) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "state must be active or suspended"})
		return
	}
	if err := s.registry.SetState(input.TenantID, input.State); err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, input)
}

func (s *server) createAsset(w http.ResponseWriter, r *http.Request) {
	var input assetRequest
	if !decode(w, r, &input) || (input.Kind != "template" && input.Kind != "signature") || input.IdempotencyKey == "" || !json.Valid(input.Payload) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tenant_id, kind, idempotency_key, and valid payload are required"})
		return
	}
	if err := s.registry.AuthorizeCreate(input.TenantID, input.IdempotencyKey, input.Approved); err != nil {
		status := http.StatusConflict
		if errors.Is(err, ErrTenantNotActive) || errors.Is(err, ErrApprovalRequired) {
			status = http.StatusForbidden
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	data, err := s.sms.CreateApprovedAsset(r.Context(), input.Kind, input.IdempotencyKey, input.Payload)
	if err != nil {
		s.registry.Release(input.IdempotencyKey)
		status := http.StatusBadGateway
		var apiErr *InfraiError
		if errors.As(err, &apiErr) && apiErr.Status >= 400 && apiErr.Status < 500 {
			status = apiErr.Status
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"tenant_id": input.TenantID, "kind": input.Kind, "asset": json.RawMessage(data)})
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target) == nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
