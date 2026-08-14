package main

import (
	"errors"
	"sync"
)

type TenantState string

const (
	TenantOnboarding TenantState = "onboarding"
	TenantActive     TenantState = "active"
	TenantSuspended  TenantState = "suspended"
)

var (
	ErrTenantMissing    = errors.New("tenant not found")
	ErrTenantNotActive  = errors.New("tenant is not active")
	ErrApprovalRequired = errors.New("admin approval is required")
	ErrDuplicateRequest = errors.New("idempotency key already used")
)

type TenantRegistry struct {
	mu       sync.Mutex
	states   map[string]TenantState
	approved map[string]struct{}
}

func NewTenantRegistry() *TenantRegistry {
	return &TenantRegistry{states: make(map[string]TenantState), approved: make(map[string]struct{})}
}

func (r *TenantRegistry) Onboard(tenantID string) TenantState {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.states[tenantID] = TenantOnboarding
	return TenantOnboarding
}

func (r *TenantRegistry) SetState(tenantID string, state TenantState) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.states[tenantID]; !ok {
		return ErrTenantMissing
	}
	r.states[tenantID] = state
	return nil
}

func (r *TenantRegistry) AuthorizeCreate(tenantID, idempotencyKey string, approved bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.states[tenantID] != TenantActive {
		return ErrTenantNotActive
	}
	if !approved {
		return ErrApprovalRequired
	}
	if _, exists := r.approved[idempotencyKey]; exists {
		return ErrDuplicateRequest
	}
	r.approved[idempotencyKey] = struct{}{}
	return nil
}

func (r *TenantRegistry) Release(idempotencyKey string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.approved, idempotencyKey)
}
