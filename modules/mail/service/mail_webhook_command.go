package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"time"

	"github.com/anas-project/ANAS/modules/mail/store"
)

// Trusted installation operations. No registration endpoint is exposed on HTTP;
// secrets are delivered once in an exclusive private result file, never stdout.
func mailWebhookCommand(args []string) error {
	if len(args) != 3 {
		return errors.New("usage: mail-access-register|inspect|rotate|revoke PRIVATE_REQUEST PRIVATE_RESULT")
	}
	switch args[0] {
	case "mail-access-register", "mail-access-inspect", "mail-access-rotate", "mail-access-revoke":
	default:
		return errors.New("unknown mail access operation")
	}
	info, err := os.Lstat(args[1])
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 8192 {
		return errors.New("private mail access request required")
	}
	in, err := os.Open(args[1])
	if err != nil {
		return errors.New("mail access request unavailable")
	}
	defer in.Close()
	var req struct {
		ApplicationID string                    `json:"application_id,omitempty"`
		Declaration   *store.WebhookDeclaration `json:"declaration,omitempty"`
	}
	dec := json.NewDecoder(io.LimitReader(in, 8193))
	dec.DisallowUnknownFields()
	var extra any
	if dec.Decode(&req) != nil || dec.Decode(&extra) != io.EOF {
		return errors.New("invalid mail access request")
	}
	if (args[0] == "mail-access-register" && (req.ApplicationID != "" || req.Declaration == nil)) || (args[0] != "mail-access-register" && (req.ApplicationID == "" || req.Declaration != nil)) {
		return errors.New("invalid mail access operation request")
	}
	cfg, err := readLoginConfig()
	if err != nil || cfg == nil {
		return errors.New("private mail identity binding required")
	}
	domain, err := mailAccessIdentityDomain(cfg.Directory.BaseDN)
	if err != nil {
		return err
	}
	origin, err := loginOrigin(cfg.URL)
	if err != nil {
		return err
	}
	if req.Declaration != nil && req.Declaration.IdentityDomain != domain {
		return errors.New("mail access identity domain mismatch")
	}
	out, err := os.OpenFile(args[2], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("new private mail access result required")
	}
	complete := false
	defer func() {
		out.Close()
		if !complete {
			os.Remove(args[2])
		}
	}()
	db, err := database()
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	data := store.Store{DB: db}
	if err = data.Migrate(ctx); err != nil {
		return errors.New("mail access database initialization failed")
	}
	var result store.WebhookRegistration
	switch args[0] {
	case "mail-access-register":
		result, err = data.RegisterWebhookApplication(ctx, *req.Declaration)
	case "mail-access-rotate":
		result, err = data.RotateWebhookApplicationSecret(ctx, req.ApplicationID)
	case "mail-access-revoke":
		err = data.RevokeWebhookApplication(ctx, req.ApplicationID)
		if err == nil {
			result.Application, err = data.WebhookApplication(ctx, req.ApplicationID)
		}
	case "mail-access-inspect":
		result.Application, err = data.WebhookApplication(ctx, req.ApplicationID)
	}
	if err != nil {
		return errors.New("mail access operation denied or unavailable")
	}
	response := struct {
		store.WebhookRegistration
		ConfigurationURL string `json:"configuration_url"`
		DiscoveryURL     string `json:"discovery_url"`
	}{result, origin.String() + "/mail-access/settings", origin.String() + "/api/mail/v1/discovery"}
	if json.NewEncoder(out).Encode(response) != nil || out.Sync() != nil {
		return errors.New("mail access result persistence failed; operation may have completed")
	}
	complete = true
	return nil
}
