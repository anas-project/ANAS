package main

// Page language selection, eight-language dictionaries and home/empty/error
// pages. No requirement ID covers interface languages yet, so this file does
// not claim a TEST_CASES entry.

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/anas-project/ANAS/internal/appcatalog"
	"github.com/anas-project/ANAS/modules/bookkeeping/ledger"
)

func TestWordsComplete(t *testing.T) {
	if len(words) != len(appcatalog.SupportedLanguages) {
		t.Fatal("dictionary languages", len(words))
	}
	verbs := regexp.MustCompile(`%[ds]`)
	base := words["zh-CN"]
	for _, lang := range appcatalog.SupportedLanguages {
		w, ok := words[lang]
		if !ok || len(w) != len(base) {
			t.Fatalf("%s: %d keys, want %d", lang, len(w), len(base))
		}
		for key, value := range base {
			if strings.TrimSpace(w[key]) == "" {
				t.Fatalf("%s: missing %s", lang, key)
			}
			if strings.Join(verbs.FindAllString(w[key], -1), "") != strings.Join(verbs.FindAllString(value, -1), "") {
				t.Fatalf("%s: %s has different format verbs", lang, key)
			}
		}
	}
	if len(languageNames) != len(appcatalog.SupportedLanguages) {
		t.Fatal("language switcher incomplete")
	}
	// Every key used by a template or by Go code must exist.
	used := regexp.MustCompile(`\.T\.([a-z_]+)`)
	for _, tpl := range []string{pageTop, homePage.Tree.Root.String(), materialListPage.Tree.Root.String(), materialDetailPage.Tree.Root.String(), mailSettings.Tree.Root.String(), errorPage.Tree.Root.String(), anonymousPage.Tree.Root.String()} {
		for _, m := range used.FindAllStringSubmatch(tpl, -1) {
			if _, ok := base[m[1]]; !ok {
				t.Fatalf("template uses unknown key %s", m[1])
			}
		}
	}
	p := page{T: base}
	for _, v := range []string{"active", "pending", "retry", "saved", "blocked", "stopped", "scanning", "complete", "gap", "needs_boundary", "other"} {
		if p.State(v) == "" {
			t.Fatal("state text", v)
		}
	}
	for _, v := range []string{"original_size_limit", "authorization_denied", "raw_not_authorized", "source_unavailable", "capacity_exceeded", "retry_window_elapsed", "other"} {
		if p.Failure(v) == "" {
			t.Fatal("failure text", v)
		}
	}
}

func TestLanguageSelection(t *testing.T) {
	// local/portal are the remembered cookies; setLocal/setPortal the cookie
	// values the response must write ("-" means cleared, "" untouched).
	for _, c := range []struct {
		name, query, local, portal, accept, deployment, want, setLocal, setPortal string
		follow                                                                    bool
	}{
		{name: "portal language", query: "?lang=fr", accept: "ja", want: "fr", setPortal: "fr"},
		{name: "portal traditional", query: "?lang=zh-Hant", want: "zh-TW", setPortal: "zh-TW"},
		{name: "portal unsupported uses English", query: "?lang=pt-BR", accept: "zh-CN", deployment: "de", want: "en", setPortal: "en"},
		{name: "remembered portal beats browser", portal: "de", accept: "ja", want: "de"},
		{name: "in-app choice beats portal", local: "ko", portal: "de", want: "ko", follow: true},
		{name: "in-app choice survives a portal launch", query: "?lang=fr", local: "ko", want: "ko", setPortal: "fr", follow: true},
		{name: "switcher saves in-app choice", query: "?set_lang=es", portal: "de", want: "es", setLocal: "es", follow: true},
		{name: "follow portal clears in-app choice", query: "?set_lang=portal", local: "ko", portal: "de", want: "de", setLocal: "-"},
		{name: "invalid cookies ignored", local: "pt", portal: "xx", accept: "ko", want: "ko"},
		{name: "browser quality", accept: "en;q=0.4, zh-TW;q=0.9", want: "zh-TW"},
		{name: "browser region", accept: "es-MX", want: "es"},
		{name: "deployment default", deployment: "ja-JP", want: "ja"},
		{name: "English last", want: "en"},
	} {
		h := newHandler(Config{URL: "https://bookkeeping.example", Issuer: "https://iam.example", DefaultLanguage: c.deployment}, &fakeStore{}, nil)
		r := httptest.NewRequest("GET", "https://bookkeeping.example/"+c.query, nil)
		if c.local != "" {
			r.AddCookie(&http.Cookie{Name: languageCookie, Value: c.local})
		}
		if c.portal != "" {
			r.AddCookie(&http.Cookie{Name: portalLanguageCookie, Value: c.portal})
		}
		if c.accept != "" {
			r.Header.Set("Accept-Language", c.accept)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		body := w.Body.String()
		if w.Code != 200 || !strings.Contains(body, `<html lang="`+c.want+`">`) || w.Header().Get("Content-Language") != c.want || !strings.Contains(body, words[c.want]["sign_in"]) {
			t.Fatalf("%s: status %d language %q", c.name, w.Code, w.Header().Get("Content-Language"))
		}
		if strings.Contains(body, words[c.want]["language_follow_portal"]) != c.follow || strings.Contains(body, "?lang=") {
			t.Fatalf("%s: switcher links", c.name)
		}
		written := map[string]string{}
		for _, k := range w.Result().Cookies() {
			if !k.Secure || !k.HttpOnly || k.Path != "/" {
				t.Fatalf("%s: unsafe cookie", c.name)
			}
			written[k.Name] = k.Value
			if k.MaxAge < 0 {
				written[k.Name] = "-"
			}
		}
		if written[languageCookie] != c.setLocal || written[portalLanguageCookie] != c.setPortal {
			t.Fatalf("%s: cookies %v", c.name, written)
		}
	}
}

func TestLanguageQueryDoesNotBreakStrictRoutes(t *testing.T) {
	h, _ := fixtureHandler()
	for _, path := range []string{"/settings/mail?lang=ko", "/settings/mail?set_lang=ko", "/settings/mail?lang=ko&set_lang=portal"} {
		if w := request(h, "GET", path, "", "", ""); w.Code != 303 || w.Header().Get("Location") != "/login" {
			t.Fatal("language query blocked the mail login redirect", path, w.Code)
		}
	}
}

type homeStore struct {
	fakeStore
	originals      []ledger.OriginalInfo
	originalsError error
	entriesError   error
}

func (s *homeStore) Originals(_ context.Context, owner string, limit int) ([]ledger.OriginalInfo, error) {
	if owner != s.owner || limit != homeOriginalLimit && limit != 100 {
		return nil, errors.New("wrong owner")
	}
	return s.originals, s.originalsError
}
func (s *homeStore) List(_ context.Context, owner string, _ int) ([]ledger.Transaction, error) {
	return nil, s.entriesError
}

func TestHomeSummaryAndEmptyStates(t *testing.T) {
	s := &homeStore{fakeStore: fakeStore{owner: ledger.NewID(), token: ledger.Secret()}}
	h := newHandler(Config{URL: "https://bookkeeping.example", Issuer: "https://iam.example"}, s, nil)
	page := func(path string) string {
		w := request(h, "GET", path, s.token, "", "")
		if w.Code != 200 {
			t.Fatal(path, w.Code)
		}
		return w.Body.String()
	}
	body := page("/?lang=en")
	for _, want := range []string{words["en"]["originals_empty"], words["en"]["mail_disabled"], words["en"]["tx_empty"], `action="/logout"`} {
		if !strings.Contains(body, want) {
			t.Fatal("empty home misses", want)
		}
	}
	if strings.Contains(body, words["en"]["mail_open"]) {
		t.Fatal("disabled Mail still links to settings")
	}
	at := time.Date(2026, 11, 10, 8, 30, 0, 0, time.UTC)
	s.originals = []ledger.OriginalInfo{{Material: ledger.Material{ID: ledger.NewID(), Origin: "upload", Name: "<latest>.pdf"}, CreatedAt: at}, {Material: ledger.Material{ID: ledger.NewID(), Origin: "upload", Name: "older.png"}}}
	body = page("/")
	if !strings.Contains(body, "2 originals saved.") || !strings.Contains(body, "&lt;latest&gt;.pdf") || !strings.Contains(body, "2026-11-10 08:30 UTC") || strings.Contains(body, "<latest>") {
		t.Fatal("home summary")
	}
	s.originals = make([]ledger.OriginalInfo, homeOriginalLimit)
	for i := range s.originals {
		s.originals[i].ID = ledger.NewID()
	}
	if body = page("/?lang=de"); !strings.Contains(body, "Mindestens 100 Originale gespeichert.") || strings.Count(body, `href="/materials/`) != 6 {
		t.Fatal("bounded count")
	}
	s.originalsError, s.entriesError = errors.New("private-db-detail"), errors.New("private-db-detail")
	if body = page("/?lang=ja"); !strings.Contains(body, words["ja"]["originals_failed"]) || !strings.Contains(body, words["ja"]["tx_failed"]) || strings.Contains(body, "private-db-detail") {
		t.Fatal("home failures", body)
	}
	s.originalsError, s.originals = nil, nil
	if body = page("/materials?lang=fr"); !strings.Contains(body, words["fr"]["originals_none"]) {
		t.Fatal("materials empty state")
	}
}

func TestPageErrorsAreLocalizedHTML(t *testing.T) {
	h, s := fixtureHandler()
	w := request(h, "GET", "/materials?lang=es", "", "", "")
	if w.Code != 401 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") || !strings.Contains(w.Body.String(), words["es"]["err_unauthorized"]) || !strings.Contains(w.Body.String(), `href="/login"`) {
		t.Fatal("anonymous materials page", w.Code)
	}
	if w = request(h, "GET", "/settings/mail?lang=zh-TW", s.token, "", ""); w.Code != 503 || !strings.Contains(w.Body.String(), words["zh-TW"]["err_mail"]) || strings.Contains(w.Body.String(), "secret") {
		t.Fatal("mail unavailable page", w.Code)
	}
	if w = request(h, "GET", "/api/materials", "", "", ""); w.Code != 401 || w.Header().Get("Content-Type") != "application/json" {
		t.Fatal("API errors must stay JSON", w.Code)
	}
}
