package ledger

// TEST_CASES: BOOK-T-001, BOOK-T-002

import (
	"encoding/json"
	"reflect"
	"testing"
)

func fixture() Transaction {
	paid := Fund{ID: NewID(), Kind: "payment", Money: Money{"30.00", "USD"}, OccurredOn: "2026-09-01"}
	tail := Fund{ID: NewID(), Kind: "payment", Money: Money{"70.00", "USD"}, OccurredOn: "2026-10-01", BookedOn: "2026-10-02"}
	refund := Fund{ID: NewID(), Kind: "refund", Money: Money{"20.00", "USD"}, OccurredOn: "2026-10-10"}
	return Transaction{ID: NewID(), Kind: "expense", Description: "Synthetic purchase", Funds: []Fund{paid, tail, refund}, Evidence: []Evidence{
		{ID: NewID(), Category: "payment", FundID: paid.ID, MaterialID: NewID(), Fields: map[string]json.RawMessage{"amount": json.RawMessage(`{"amount":"30.00","currency":"USD"}`)}, AttachmentIDs: []string{NewID(), NewID()}},
		{ID: NewID(), Category: "payment", FundID: paid.ID, MaterialID: NewID(), Fields: map[string]json.RawMessage{"reference": json.RawMessage(`"same-payment-second-evidence"`)}},
	}}
}
func TestModelRoundTrip(t *testing.T) {
	input := fixture()
	if err := input.Validate(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	var output Transaction
	if err = json.Unmarshal(raw, &output); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(input, output) {
		t.Fatal("model lost precision, references or source fields")
	}
	if len(output.Funds) != 3 || len(output.Evidence) != 2 || output.Evidence[0].FundID != output.Evidence[1].FundID || len(output.Evidence[0].AttachmentIDs) != 2 {
		t.Fatal("evidence incorrectly duplicates funds or loses attachments")
	}
	want := []string{"shopping", "payment", "bank", "receipt", "invoice"}
	categories := InitialCategories()
	for i, c := range categories {
		if c.ID != want[i] || len(c.Fields) != 4 {
			t.Fatalf("category %d differs", i)
		}
	}
	categories[0].Fields[0].Name = "changed"
	if InitialCategories()[0].Fields[0].Name != "reference" {
		t.Fatal("caller mutated definitions")
	}
	for _, kind := range []string{"expense", "income", "refund", "transfer", "credit_card_repayment"} {
		input.Kind = kind
		if err := input.Validate(); err != nil {
			t.Fatal(kind, err)
		}
	}
	for _, category := range InitialCategories() {
		input := fixture()
		for i := range input.Evidence {
			input.Evidence[i].Category = category.ID
			input.Evidence[i].AttachmentIDs = []string{NewID(), NewID()}
		}
		input.Funds = append(input.Funds, Fund{ID: NewID(), Kind: "refund", Money: Money{"5.00", "USD"}})
		if err := input.Validate(); err != nil {
			t.Fatal("multiple evidence, attachments and refunds rejected", category.ID, err)
		}
	}
}
func TestModelRejectsInvalidData(t *testing.T) {
	cases := map[string]func(*Transaction){
		"missing-currency":   func(x *Transaction) { x.Funds[0].Money.Currency = "" },
		"float-exponent":     func(x *Transaction) { x.Funds[0].Money.Amount = "1e2" },
		"negative":           func(x *Transaction) { x.Funds[0].Money.Amount = "-1" },
		"nan":                func(x *Transaction) { x.Funds[0].Money.Amount = "NaN" },
		"unknown-kind":       func(x *Transaction) { x.Kind = "unknown" },
		"duplicate-fund":     func(x *Transaction) { x.Funds = append(x.Funds, x.Funds[0]) },
		"duplicate-evidence": func(x *Transaction) { x.Evidence = append(x.Evidence, x.Evidence[0]) },
		"unknown-fund":       func(x *Transaction) { x.Evidence[0].FundID = NewID() },
		"unknown-category":   func(x *Transaction) { x.Evidence[0].Category = "new-plugin-category" },
		"unknown-field":      func(x *Transaction) { x.Evidence[0].Fields["new-field"] = json.RawMessage(`"text"`) },
		"wrong-type":         func(x *Transaction) { x.Evidence[0].Fields["reference"] = json.RawMessage(`123`) },
		"null-text":          func(x *Transaction) { x.Evidence[0].Fields["reference"] = json.RawMessage(`null`) },
		"money-as-number": func(x *Transaction) {
			x.Evidence[0].Fields["amount"] = json.RawMessage(`{"amount":1.25,"currency":"USD"}`)
		},
		"money-extra-field": func(x *Transaction) {
			x.Evidence[0].Fields["amount"] = json.RawMessage(`{"amount":"1.25","currency":"USD","rate":1}`)
		},
		"invalid-date": func(x *Transaction) { x.Funds[0].OccurredOn = "2026-02-30" },
		"duplicate-attachment": func(x *Transaction) {
			x.Evidence[0].AttachmentIDs = append(x.Evidence[0].AttachmentIDs, x.Evidence[0].AttachmentIDs[0])
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			x := fixture()
			change(&x)
			if x.Validate() == nil {
				t.Fatal("invalid input accepted")
			}
		})
	}
	for _, amount := range []string{"0", "0.01", "9007199254740993.12345678901234567890123456789012"} {
		if (Money{amount, "USD"}).Validate() != nil {
			t.Fatal("exact decimal rejected", amount)
		}
	}
}
func TestSourceOriginSeparateFromCategory(t *testing.T) {
	mail := Material{ID: NewID(), Origin: "mail", MailboxID: "owned-mailbox", MailboxAlias: "购物邮箱", Name: "statement.eml", MediaType: "message/rfc822", SourceLocator: "uidvalidity:42/uid:7"}
	if err := mail.Validate(); err != nil {
		t.Fatal(err)
	}
	x := fixture()
	x.Evidence[0].Category = "bank"
	x.Evidence[0].MaterialID = mail.ID
	if err := x.Validate(); err != nil {
		t.Fatal("bank evidence cannot come from shopping mailbox", err)
	}
	upload := mail
	upload.ID = NewID()
	upload.Origin = "upload"
	upload.MailboxID = ""
	upload.MailboxAlias = ""
	upload.Name = "statement.xlsx"
	if err := upload.Validate(); err != nil {
		t.Fatal(err)
	}
	upload.MailboxAlias = "spoofed mailbox"
	if upload.Validate() == nil {
		t.Fatal("upload accepted mailbox provenance")
	}
	mail.MailboxID = ""
	if mail.Validate() == nil {
		t.Fatal("mail accepted missing mailbox")
	}
}
