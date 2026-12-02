package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

type credentialOperation struct {
	Handler          string `json:"handler"`
	CredentialID     string `json:"credential_id"`
	SecretKey        string `json:"secret_key"`
	DesiredSecretKey string `json:"desired_secret_key"`
	Authority        string `json:"authority"`
	Generation       uint64 `json:"generation"`
}

type credentialResult struct {
	CredentialID string `json:"credential_id"`
	Status       string `json:"status"`
	Changed      bool   `json:"changed,omitempty"`
}

var runPostgresCredentialCommand = func(container, action, desired string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "docker", "exec", "-i", container, "/usr/local/bin/anas-postgres-credential", action)
	command.Stdin = strings.NewReader(desired)
	body, err := command.Output()
	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return body, err
}

func handleCredential(req hookRequest) (credentialResult, error) {
	operation := req.Credential
	handlers := map[string]string{
		"credential_probe":     "probe-postgres-password",
		"credential_reconcile": "reconcile-postgres-password",
		"credential_verify":    "verify-postgres-password",
	}
	if operation == nil || operation.CredentialID != "postgres.superuser" || operation.SecretKey != "POSTGRES_PASSWORD" ||
		handlers[req.Phase] == "" || operation.Handler != handlers[req.Phase] {
		return credentialResult{}, fmt.Errorf("invalid PostgreSQL credential operation")
	}
	desired := req.Secrets[operation.DesiredSecretKey]
	if desired == "" {
		return credentialResult{}, fmt.Errorf("missing PostgreSQL desired credential")
	}
	container := req.Env["CONTAINER_PREFIX"] + "postgres"
	if container == "postgres" {
		return credentialResult{}, fmt.Errorf("missing PostgreSQL container prefix")
	}
	action := "probe"
	if req.Phase == "credential_reconcile" {
		if operation.Authority != "anas" {
			return credentialResult{}, fmt.Errorf("PostgreSQL credential authority is external")
		}
		action = "reconcile"
	}
	body, err := runPostgresCredentialCommand(container, action, desired)
	if err != nil {
		// A read-only timeout says nothing about the desired password. Preserve
		// the authority's unavailable state so the existing startup/verification
		// barrier can retry. A timed-out mutation must still fail the transaction.
		if action == "probe" && errors.Is(err, context.DeadlineExceeded) {
			return credentialResult{CredentialID: operation.CredentialID, Status: "unavailable"}, nil
		}
		return credentialResult{}, fmt.Errorf("PostgreSQL credential %s failed", action)
	}
	status := strings.TrimSpace(string(body))
	if status != "match" && status != "mismatch" && status != "unavailable" && status != "reconciled" {
		return credentialResult{}, fmt.Errorf("PostgreSQL credential returned invalid status")
	}
	return credentialResult{CredentialID: operation.CredentialID, Status: status, Changed: status == "reconciled"}, nil
}
