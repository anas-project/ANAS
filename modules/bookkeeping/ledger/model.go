// Package ledger models personal bookkeeping independently of mail and plugins.
package ledger

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
)

var (
	ErrInvalid      = errors.New("invalid bookkeeping data")
	ErrNotFound     = errors.New("bookkeeping object unavailable")
	ErrConflict     = errors.New("bookkeeping version conflict")
	idPattern       = regexp.MustCompile(`^[a-f0-9]{32}$`)
	amountPattern   = regexp.MustCompile(`^(0|[1-9][0-9]{0,63})(\.[0-9]{1,32})?$`)
	currencyPattern = regexp.MustCompile(`^[A-Z]{3,12}$`)
)

func NewID() string { return hex.EncodeToString(randomBytes()) }
func randomBytes() []byte {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return b
}
func ValidID(id string) bool { return idPattern.MatchString(id) }

// Money deliberately uses decimal text, never binary floating point. Direction
// belongs to the fund kind. Currency is an explicit code, not a default unit.
type Money struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

func (m Money) Validate() error {
	if !amountPattern.MatchString(m.Amount) || !currencyPattern.MatchString(m.Currency) {
		return ErrInvalid
	}
	return nil
}

type Field struct {
	Name string `json:"name"`
	Type string `json:"type"`
}
type Category struct {
	ID     string  `json:"id"`
	Fields []Field `json:"fields"`
}

// InitialCategories returns fresh definitions so callers cannot mutate defaults.
func InitialCategories() []Category {
	var out []Category
	for _, id := range []string{"shopping", "payment", "bank", "receipt", "invoice"} {
		out = append(out, Category{ID: id, Fields: []Field{{"reference", "text"}, {"party", "text"}, {"date", "date"}, {"amount", "money"}}})
	}
	return out
}

type Transaction struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind"`
	Description string     `json:"description"`
	Version     int64      `json:"version"`
	Funds       []Fund     `json:"funds"`
	Evidence    []Evidence `json:"evidence"`
}
type Fund struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Money      Money  `json:"money"`
	OccurredOn string `json:"occurred_on,omitempty"`
	BookedOn   string `json:"booked_on,omitempty"`
}
type Evidence struct {
	ID            string                     `json:"id"`
	Category      string                     `json:"category"`
	FundID        string                     `json:"fund_id,omitempty"`
	MaterialID    string                     `json:"material_id"`
	Locator       string                     `json:"locator,omitempty"`
	Fields        map[string]json.RawMessage `json:"fields"`
	AttachmentIDs []string                   `json:"attachment_ids"`
}

// Material is metadata only. M2 will add authorized original-file persistence.
type Material struct {
	ID            string `json:"id"`
	Origin        string `json:"origin"`
	MailboxID     string `json:"mailbox_id,omitempty"`
	MailboxAlias  string `json:"mailbox_alias,omitempty"`
	Name          string `json:"name"`
	MediaType     string `json:"media_type"`
	SourceLocator string `json:"source_locator"`
}

func textValid(s string, max int) bool { return len(s) <= max && !strings.ContainsRune(s, '\x00') }
func dateValid(s string) bool {
	d, err := time.Parse("2006-01-02", s)
	return err == nil && d.Format("2006-01-02") == s
}
func (m Material) Validate() error {
	if !ValidID(m.ID) || m.Name == "" || !textValid(m.Name, 512) || m.MediaType == "" || !textValid(m.MediaType, 256) || m.SourceLocator == "" || !textValid(m.SourceLocator, 2048) || !textValid(m.MailboxAlias, 256) {
		return ErrInvalid
	}
	switch m.Origin {
	case "mail":
		if m.MailboxID == "" || !textValid(m.MailboxID, 256) || m.MailboxAlias == "" {
			return ErrInvalid
		}
	case "upload":
		if m.MailboxID != "" || m.MailboxAlias != "" {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}

func (t Transaction) Validate() error {
	if !ValidID(t.ID) || !textValid(t.Description, 4096) || len(t.Funds) > 1000 || len(t.Evidence) > 1000 {
		return ErrInvalid
	}
	switch t.Kind {
	case "expense", "income", "refund", "transfer", "credit_card_repayment":
	default:
		return ErrInvalid
	}
	funds := map[string]bool{}
	for _, f := range t.Funds {
		if !ValidID(f.ID) || funds[f.ID] || f.Money.Validate() != nil || (f.OccurredOn != "" && !dateValid(f.OccurredOn)) || (f.BookedOn != "" && !dateValid(f.BookedOn)) {
			return ErrInvalid
		}
		switch f.Kind {
		case "payment", "receipt", "refund":
		default:
			return ErrInvalid
		}
		funds[f.ID] = true
	}
	evidence := map[string]bool{}
	for _, e := range t.Evidence {
		if !ValidID(e.ID) || evidence[e.ID] || !ValidID(e.MaterialID) || !textValid(e.Locator, 2048) || (e.FundID != "" && !funds[e.FundID]) || len(e.AttachmentIDs) > 1000 {
			return ErrInvalid
		}
		evidence[e.ID] = true
		var category *Category
		for _, c := range InitialCategories() {
			if c.ID == e.Category {
				category = &c
				break
			}
		}
		if category == nil {
			return ErrInvalid
		}
		for name, raw := range e.Fields {
			kind := ""
			for _, f := range category.Fields {
				if f.Name == name {
					kind = f.Type
					break
				}
			}
			switch kind {
			case "text", "date":
				var value *string
				if json.Unmarshal(raw, &value) != nil || value == nil || !textValid(*value, 4096) || (kind == "date" && !dateValid(*value)) {
					return ErrInvalid
				}
			case "money":
				var m Money
				var fields map[string]json.RawMessage
				if json.Unmarshal(raw, &m) != nil || m.Validate() != nil || json.Unmarshal(raw, &fields) != nil || len(fields) != 2 {
					return ErrInvalid
				}
			default:
				return ErrInvalid
			}
		}
		seen := map[string]bool{}
		for _, id := range e.AttachmentIDs {
			if !ValidID(id) || seen[id] {
				return ErrInvalid
			}
			seen[id] = true
		}
	}
	return nil
}
