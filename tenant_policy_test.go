package main

import (
	"errors"
	"testing"
)

func TestAuthorizeCreate(t *testing.T) {
	tests := []struct {
		name     string
		state    TenantState
		approved bool
		wantErr  error
	}{
		{name: "active tenant with approval", state: TenantActive, approved: true},
		{name: "onboarding tenant", state: TenantOnboarding, approved: true, wantErr: ErrTenantNotActive},
		{name: "suspended tenant", state: TenantSuspended, approved: true, wantErr: ErrTenantNotActive},
		{name: "approval absent", state: TenantActive, approved: false, wantErr: ErrApprovalRequired},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			registry := NewTenantRegistry()
			registry.Onboard("tenant-a")
			if err := registry.SetState("tenant-a", tt.state); err != nil {
				t.Fatal(err)
			}
			err := registry.AuthorizeCreate("tenant-a", "change-42", tt.approved)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("AuthorizeCreate() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestAuthorizeCreateRejectsDuplicate(t *testing.T) {
	registry := NewTenantRegistry()
	registry.Onboard("tenant-a")
	if err := registry.SetState("tenant-a", TenantActive); err != nil {
		t.Fatal(err)
	}
	if err := registry.AuthorizeCreate("tenant-a", "change-42", true); err != nil {
		t.Fatal(err)
	}
	if err := registry.AuthorizeCreate("tenant-a", "change-42", true); !errors.Is(err, ErrDuplicateRequest) {
		t.Fatalf("second authorization error = %v, want %v", err, ErrDuplicateRequest)
	}
}
