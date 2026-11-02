package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

// Core supplies an installation credential through the private Compose job
// environment. Results contain metadata only; no browser can call this path.
func mailAccessProvider(args []string, out io.Writer) error {
	if len(args) != 1 || (args[0] != "ensure" && args[0] != "inspect" && args[0] != "revoke") {
		return errors.New("invalid mail access provider operation")
	}
	raw := os.Getenv("ANAS_MAIL_ACCESS_REQUEST")
	if len(raw) > 8192 || !uniqueInstallJSON([]byte(raw), "application_id application_secret declaration") {
		return errors.New("invalid mail access provider request")
	}
	var req struct {
		ApplicationID string                   `json:"application_id"`
		Secret        string                   `json:"application_secret"`
		Declaration   store.WebhookDeclaration `json:"declaration"`
	}
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	var extra any
	if d.Decode(&req) != nil || d.Decode(&extra) != io.EOF {
		return errors.New("invalid mail access provider request")
	}
	cfg, err := readLoginConfig()
	if err != nil || cfg == nil {
		return errors.New("private mail identity binding required")
	}
	domain, err := mailAccessIdentityDomain(cfg.Directory.BaseDN)
	if err != nil || domain != req.Declaration.IdentityDomain || req.Declaration.InstanceKey != "anas/"+req.ApplicationID {
		return errors.New("mail access provider identity mismatch")
	}
	origin, err := loginOrigin(cfg.URL)
	if err != nil {
		return errors.New("mail access provider origin invalid")
	}
	db, err := database()
	if err != nil {
		return errors.New("mail access provider database unavailable")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	data := store.Store{DB: db}
	if data.Migrate(ctx) != nil {
		return errors.New("mail access provider migration failed")
	}
	var result store.WebhookRegistration
	if args[0] == "ensure" {
		result, err = data.EnsureWebhookApplication(ctx, req.Declaration, req.ApplicationID, req.Secret)
	} else {
		// Revoke is idempotent, but still requires the installation credential even
		// after revocation. A mismatch must not act on another installation's ID.
		result.Application, err = data.InspectManagedWebhookApplication(ctx, req.Declaration, req.ApplicationID, req.Secret)
		if err == nil && args[0] == "revoke" {
			err = data.RevokeWebhookApplication(ctx, req.ApplicationID)
			result.Application.Revoked = true
		}
	}
	if err != nil {
		return errors.New("mail access provider operation denied or unavailable")
	}
	return json.NewEncoder(out).Encode(map[string]any{"application": result.Application, "created": result.Created, "configuration_url": origin.String() + "/mail-access/settings", "discovery_url": origin.String() + "/api/mail/v1/discovery"})
}
