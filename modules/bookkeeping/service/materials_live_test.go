package main

// TEST_CASES: BOOK-T-007

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"testing"

	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

func liveOriginals(t *testing.T, ctx context.Context, store *ledger.Store, a, b *http.Client, owner ledger.Session, csrf string) {
	t.Helper()
	var other struct {
		CSRF string `json:"csrf"`
	}
	if json.Unmarshal(liveStatus(t, b, "GET", "/api/me", nil, "", 200), &other) != nil || other.CSRF == "" {
		t.Fatal("other session CSRF absent")
	}
	upload := func(client *http.Client, name string, data []byte, token, origin string, truncate bool, want int) []byte {
		t.Helper()
		body, typ := multipartFixture(t, name, data, token)
		if truncate {
			body = body[:len(body)-20]
		}
		r, err := http.NewRequest("POST", liveOrigin+"/api/materials", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", typ)
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		resp, err := client.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != want {
			t.Fatalf("upload %s status=%d want=%d", name, resp.StatusCode, want)
		}
		return raw
	}
	fixtures := uploadFixtures(t)
	var originals []ledger.OriginalInfo
	for name, data := range fixtures {
		raw := upload(a, name, data, csrf, liveOrigin, false, 201)
		var info ledger.OriginalInfo
		if json.Unmarshal(raw, &info) != nil {
			t.Fatal("invalid upload reply")
		}
		sum := sha256.Sum256(data)
		if info.Origin != "upload" || info.MailboxAlias != "" || info.MailboxID != "" || info.SizeBytes != int64(len(data)) || info.SHA256 != hex.EncodeToString(sum[:]) {
			t.Fatal("upload provenance or digest changed")
		}
		originals = append(originals, info)
		got := liveStatus(t, a, "GET", "/api/materials/"+info.ID+"/content", nil, "", 200)
		if !bytes.Equal(got, data) {
			t.Fatal("download changed original")
		}
		r, err := a.Get(liveOrigin + "/api/materials/" + info.ID + "/content")
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.Header.Get("Content-Type") != info.MediaType || r.Header.Get("Content-Disposition") == "" {
			t.Fatal("download headers missing")
		}
		liveStatus(t, b, "GET", "/api/materials/"+info.ID+"/content", nil, "", 404)
		liveStatus(t, b, "GET", "/api/materials/"+info.ID+"/usage", nil, "", 404)
		liveStatus(t, b, "POST", "/api/materials/"+info.ID+"/delete", url.Values{"csrf": {other.CSRF}, "confirm": {info.ID}}, liveOrigin, 404)
		liveStatus(t, a, "GET", "/materials/"+info.ID, nil, "", 200)
	}
	list := func() []ledger.OriginalInfo {
		t.Helper()
		var items []ledger.OriginalInfo
		raw := liveStatus(t, a, "GET", "/api/materials", nil, "", 200)
		if json.Unmarshal(raw, &items) != nil {
			t.Fatal("invalid original list")
		}
		return items
	}
	before := len(list())
	if bytes.Contains(liveStatus(t, b, "GET", "/api/materials?ledger_id="+owner.LedgerID, nil, "", 200), []byte(originals[0].ID)) {
		t.Fatal("cross-owner original list")
	}
	upload(a, "bad.pdf", []byte("renamed text"), csrf, liveOrigin, false, 400)
	upload(a, "receipt.pdf", fixtures["receipt.pdf"], "wrong", liveOrigin, false, 400)
	upload(a, "receipt.pdf", fixtures["receipt.pdf"], csrf, "https://other.test", false, 400)
	upload(a, "receipt.pdf", fixtures["receipt.pdf"], csrf, liveOrigin, true, 400)
	upload(a, "receipt.pdf", bytes.Repeat([]byte("x"), 4097), csrf, liveOrigin, false, 413)
	if len(list()) != before {
		t.Fatal("failed upload left successful record")
	}
	boundary := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte(" "), 4096-len("%PDF-1.4\n")-len("\n%%EOF"))...)
	boundary = append(boundary, []byte("\n%%EOF")...)
	var free ledger.OriginalInfo
	if json.Unmarshal(upload(a, "boundary.pdf", boundary, csrf, liveOrigin, false, 201), &free) != nil || free.SizeBytes != 4096 {
		t.Fatal("configured boundary rejected")
	}
	// Validate the actual HTML form path and escaping, including redirect to detail.
	page := liveStatus(t, a, "GET", "/materials", nil, "", 200)
	if !bytes.Contains(page, []byte("4096")) || !bytes.Contains(page, []byte("multipart/form-data")) {
		t.Fatal("upload UI limit/form absent")
	}
	body, typ := multipartFixture(t, "<receipt>.pdf", fixtures["receipt.pdf"], csrf)
	req, _ := http.NewRequest("POST", liveOrigin+"/materials/upload", bytes.NewReader(body))
	req.Header.Set("Content-Type", typ)
	req.Header.Set("Origin", liveOrigin)
	resp, err := a.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	html, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != 200 || !bytes.Contains(html, []byte("&lt;receipt&gt;.pdf")) || bytes.Contains(html, []byte("<receipt>.pdf")) {
		t.Fatal("HTML upload/escaping failed")
	}
	tr := ledger.Transaction{ID: ledger.NewID(), Kind: "expense", Evidence: []ledger.Evidence{{ID: ledger.NewID(), Category: "bank", MaterialID: originals[0].ID, AttachmentIDs: []string{originals[1].ID}}}}
	if _, err := store.Save(ctx, owner.LedgerID, tr, 0); err != nil {
		t.Fatal("uploaded evidence association failed", err)
	}
	for _, info := range originals[:2] {
		form := url.Values{"csrf": {csrf}, "confirm": {info.ID}}
		liveStatus(t, a, "POST", "/api/materials/"+info.ID+"/delete", form, liveOrigin, 409)
		liveStatus(t, a, "GET", "/api/materials/"+info.ID+"/content", nil, "", 200)
		var usage ledger.OriginalInfo
		if json.Unmarshal(liveStatus(t, a, "GET", "/api/materials/"+info.ID+"/usage", nil, "", 200), &usage) != nil || usage.References != 1 {
			t.Fatal("reference count lost")
		}
		page := liveStatus(t, a, "GET", "/materials/"+info.ID, nil, "", 200)
		if bytes.Contains(page, []byte(`action="/materials/`+info.ID+`/delete"`)) {
			t.Fatal("referenced original has delete form")
		}
	}
	stored, err := store.Get(ctx, owner.LedgerID, tr.ID)
	if err != nil || len(stored.Evidence) != 1 || len(stored.Evidence[0].AttachmentIDs) != 1 {
		t.Fatal("delete damaged references", err)
	}
	form := url.Values{"csrf": {csrf}, "confirm": {free.ID}}
	liveStatus(t, a, "POST", "/api/materials/"+free.ID+"/delete", url.Values{"csrf": {csrf}}, liveOrigin, 400)
	liveStatus(t, a, "POST", "/api/materials/"+free.ID+"/delete", form, "https://other.test", 400)
	liveStatus(t, a, "POST", "/api/materials/"+free.ID+"/delete", form, liveOrigin, 204)
	liveStatus(t, a, "GET", "/api/materials/"+free.ID+"/content", nil, "", 404)
	t.Log("M2 original upload: four formats, exact bytes, configured boundary, interrupted/invalid/CSRF rejection, UI form, direct/attachment deletion guard passed")
}
