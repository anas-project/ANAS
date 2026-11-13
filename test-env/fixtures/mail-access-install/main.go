// TEST_CASES: MAILACCESS-T-010
// Native configuration fixture only. This never substitutes for DMS delivery.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/store"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func run() error {
	if len(os.Args) != 2 {
		return errors.New("private native fixture path required")
	}
	info, err := os.Stat(os.Args[1])
	if err != nil || info.Mode().Perm()&0077 != 0 {
		return errors.New("private fixture required")
	}
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		return err
	}
	var c struct {
		DSN   string                                               `json:"dsn"`
		Users []struct{ Anchor, Mailbox, Version, Address string } `json:"users"`
	}
	if json.Unmarshal(raw, &c) != nil || len(c.Users) != 2 || !strings.Contains(c.DSN, "/anas_mail_model_1025?") {
		return errors.New("isolated Mail database and two synthetic people required")
	}
	db, err := sql.Open("pgx", c.DSN)
	if err != nil {
		return errors.New("fixture database unavailable")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s := store.Store{DB: db}
	if err := s.Migrate(ctx); err != nil {
		return errors.New("fixture migration failed")
	}
	for _, u := range c.Users {
		r := identity.MailboxResource{ID: u.Mailbox, OwnerAnchor: u.Anchor, Version: u.Version, OperationID: u.Version, OperationState: "complete", State: "active", Kind: "primary", DefaultAddress: u.Address}
		r.Addresses = []identity.AddressResource{{Address: u.Address, Kind: "primary", State: "active", Version: u.Version, OperationID: u.Version, OperationState: "complete"}}
		p, err := s.StageMailbox(ctx, r, "")
		if err != nil {
			return errors.New("fixture stage failed")
		}
		if _, err = s.ConfirmMailbox(ctx, u.Mailbox, p.Revision, p.Fingerprint); err != nil {
			return errors.New("fixture confirm failed")
		}
	}
	fmt.Println("two synthetic mailbox projections seeded; no DMS delivery acceptance")
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
