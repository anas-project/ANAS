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

// Installation-only entry point. Output is an exclusive private file so a
// normal service log or a browser can never receive an application secret.
func mailAPICommand(args []string) error {
	if len(args) != 3 || (args[0] != "mail-api-register" && args[0] != "mail-api-rotate") {
		return errors.New("usage: mail-api-register|mail-api-rotate PRIVATE_REQUEST PRIVATE_RESULT")
	}
	info, err := os.Lstat(args[1])
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 8192 {
		return errors.New("private mail API registration request required")
	}
	in, err := os.Open(args[1])
	if err != nil {
		return errors.New("mail API registration request unavailable")
	}
	defer in.Close()
	var req struct {
		ApplicationID string `json:"application_id,omitempty"`
		InstanceKey   string `json:"instance_key"`
		DisplayName   string `json:"display_name"`
		RedirectURI   string `json:"redirect_uri"`
	}
	dec := json.NewDecoder(io.LimitReader(in, 8193))
	dec.DisallowUnknownFields()
	var extra any
	if dec.Decode(&req) != nil || dec.Decode(&extra) != io.EOF {
		return errors.New("invalid mail API registration request")
	}
	// Reserve before mutation. Existing or symlink output is never overwritten.
	out, err := os.OpenFile(args[2], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("new private mail API result file required")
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
		return errors.New("mail API database initialization failed")
	}
	var result store.APIRegistration
	if args[0] == "mail-api-rotate" {
		if req.InstanceKey != "" || req.DisplayName != "" || req.RedirectURI != "" {
			return errors.New("invalid rotation request")
		}
		result, err = data.RotateAPIApplicationSecret(ctx, req.ApplicationID)
	} else {
		if req.ApplicationID != "" {
			return errors.New("invalid registration request")
		}
		result, err = data.RegisterAPIApplication(ctx, req.InstanceKey, req.DisplayName, req.RedirectURI)
	}
	if err != nil {
		return errors.New("mail API registration denied or unavailable")
	}
	if json.NewEncoder(out).Encode(result) != nil || out.Sync() != nil {
		return errors.New("mail API result persistence failed; registration may have completed")
	}
	complete = true
	return nil
}
