package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestPostgresCredentialReadTimeoutRemainsUnavailableWithoutMaskingMutationFailure(t *testing.T) {
	original := runPostgresCredentialCommand
	defer func() { runPostgresCredentialCommand = original }()
	runPostgresCredentialCommand = func(_, _, _ string) ([]byte, error) {
		return nil, fmt.Errorf("virtual-secret child diagnostic: %w", context.DeadlineExceeded)
	}
	for _, phase := range []string{"credential_probe", "credential_verify", "credential_reconcile"} {
		handler := map[string]string{
			"credential_probe": "probe-postgres-password", "credential_verify": "verify-postgres-password", "credential_reconcile": "reconcile-postgres-password",
		}[phase]
		req := hookRequest{Module: "postgres", Phase: phase, Env: map[string]string{"CONTAINER_PREFIX": "anas_test_"}, Secrets: map[string]string{"candidate": "virtual-secret"},
			Credential: &credentialOperation{Handler: handler, CredentialID: "postgres.superuser", SecretKey: "POSTGRES_PASSWORD", DesiredSecretKey: "candidate", Authority: "anas"}}
		response, err := handle(req)
		if phase == "credential_reconcile" {
			if err == nil || strings.Contains(err.Error(), "virtual-secret") {
				t.Fatal("a timed-out mutation was accepted or leaked its diagnostic")
			}
		} else if err != nil || response.Credential == nil || response.Credential.Status != "unavailable" || response.Credential.Changed {
			t.Fatal("read-only timeout bypassed the existing bounded retry contract")
		}
	}
}

func TestPostgresCredentialLifecycleAndFailureRedaction(t *testing.T) {
	original := runPostgresCredentialCommand
	defer func() { runPostgresCredentialCommand = original }()
	operation := &credentialOperation{CredentialID: "postgres.superuser", SecretKey: "POSTGRES_PASSWORD", DesiredSecretKey: "candidate", Authority: "anas"}
	req := hookRequest{Module: "postgres", Phase: "credential_reconcile", Env: map[string]string{"CONTAINER_PREFIX": "anas_test_"}, Secrets: map[string]string{"candidate": "virtual-secret"}, Credential: operation}
	operation.Handler = "reconcile-postgres-password"
	called := false
	runPostgresCredentialCommand = func(container, action, desired string) ([]byte, error) {
		called = true
		if container != "anas_test_postgres" || action != "reconcile" || desired != "virtual-secret" {
			t.Fatal("credential request was not projected correctly")
		}
		return []byte("reconciled\n"), nil
	}
	response, err := handle(req)
	if err != nil || !called || response.Credential == nil || !response.Credential.Changed || response.Credential.Status != "reconciled" {
		t.Fatal(response, err)
	}
	operation.Authority = "external"
	called = false
	if _, err := handle(req); err == nil || called {
		t.Fatal("external authority was mutated")
	}
	operation.Authority = "anas"
	runPostgresCredentialCommand = func(_, _, _ string) ([]byte, error) { return nil, errors.New("virtual-secret private stderr") }
	if _, err := handle(req); err == nil || strings.Contains(err.Error(), "virtual-secret") || strings.Contains(err.Error(), "private stderr") {
		t.Fatal("failure leaked secret details")
	}
	operation.Handler = "foreign-handler"
	if _, err := handle(req); err == nil {
		t.Fatal("foreign handler accepted")
	}
}
