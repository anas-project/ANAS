// TEST_CASES: MAILMOD-T-119
package sourceproof

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func originFixture() Origin {
	return Origin{Schema: OriginSchema, Kind: WorkerEmailKind, EntryVersion: WorkerEmailVersion,
		EventID: "11111111-1111-4111-8111-111111111111", ObservedAt: time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC),
		RouteRevision: 1, RouteFingerprint: strings.Repeat("a", 64), BindingID: strings.Repeat("b", 64)}
}
func TestSourceOriginStrictWireAndBinding(t *testing.T) {
	base := originFixture()
	raw, err := json.Marshal(base)
	if err != nil || len(raw) > OriginMaxBytes {
		t.Fatal("origin serialization bound")
	}
	var got Origin
	if json.Unmarshal(raw, &got) != nil || !got.Equal(base) || got.ValidateBinding(base.BindingID, base.ObservedAt) != nil {
		t.Fatal("exact source origin rejected")
	}
	for _, kind := range []string{WorkerEmailKind, RelaySMTPKind} {
		t.Run(kind, func(t *testing.T) {
			value := base
			value.Kind = kind
			if kind == RelaySMTPKind {
				value.EntryVersion = RelaySMTPVersion
			}
			if value.Validate() != nil {
				t.Fatal("actual ABI rejected")
			}
		})
	}
	var fields map[string]any
	if json.Unmarshal(raw, &fields) != nil {
		t.Fatal("test input")
	}
	cases := map[string][]byte{
		"duplicate": append([]byte(`{"kind":"cloud-relay-smtp",`), raw[1:]...),
		"folded":    bytesReplace(raw, `"schema":`, `"Schema":`),
		"unknown":   append([]byte(`{"proof":true,`), raw[1:]...),
		"trailing":  append(append([]byte(nil), raw...), []byte("{}")...),
		"oversized": append([]byte("{"+strings.Repeat(" ", OriginMaxBytes)), raw[1:]...),
	}
	for name, value := range map[string]any{
		"schema": "foreign", "kind": "header", "entry_version": "caller-provided", "event_id": "11111111-1111-1111-8111-111111111111",
		"observed_at": "2026-11-15T00:00:00+00:00", "route_revision": 0, "route_fingerprint": strings.Repeat("g", 64), "binding_id": strings.Repeat("b", 65),
	} {
		copy := map[string]any{}
		for k, v := range fields {
			copy[k] = v
		}
		copy[name] = value
		data, _ := json.Marshal(copy)
		cases["value-"+name] = data
	}
	for name := range fields {
		copy := map[string]any{}
		for k, v := range fields {
			copy[k] = v
		}
		delete(copy, name)
		data, _ := json.Marshal(copy)
		cases["missing-"+name] = data
		copy[name] = nil
		data, _ = json.Marshal(copy)
		cases["null-"+name] = data
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			var out Origin
			if json.Unmarshal(data, &out) == nil {
				t.Fatal("ambiguous/untrusted origin accepted")
			}
		})
	}
	t.Run("wrong-binding", func(t *testing.T) {
		if base.ValidateBinding(strings.Repeat("c", 64), base.ObservedAt) == nil {
			t.Fatal("foreign binding accepted")
		}
	})
	t.Run("entry-after-acceptance", func(t *testing.T) {
		if base.ValidateBinding(base.BindingID, base.ObservedAt.Add(-time.Nanosecond)) == nil {
			t.Fatal("repair time became entry")
		}
	})
	t.Run("future-revision", func(t *testing.T) {
		value := base
		value.RouteRevision = MaxInteger + 1
		if value.Validate() == nil {
			t.Fatal("unsafe integer accepted")
		}
	})
}
func bytesReplace(raw []byte, old, new string) []byte {
	return []byte(strings.Replace(string(raw), old, new, 1))
}

func TestPublicIngressPrivateDTOAndAddressBoundary(t *testing.T) {
	for _, text := range []string{"8.8.8.8", "1.1.1.1", "2606:4700:4700::1111", "2001:4860:4860::8888"} {
		t.Run("public-"+text, func(t *testing.T) {
			if !GloballyRoutable(netip.MustParseAddr(text)) {
				t.Fatal("public address rejected")
			}
		})
	}
	for _, text := range []string{"0.1.2.3", "10.1.2.3", "100.64.0.1", "127.0.0.1", "169.254.1.1", "172.16.0.1", "192.0.0.8", "192.0.2.1", "192.168.1.1", "198.18.0.1", "198.51.100.1", "203.0.113.1", "224.0.0.1", "255.255.255.255", "::", "::1", "::ffff:8.8.8.8", "fc00::1", "fe80::1", "2001:db8::1", "2002:0808:0808::1", "3fff::1", "2001::1", "64:ff9b::808:808"} {
		t.Run("reject-"+text, func(t *testing.T) {
			if GloballyRoutable(netip.MustParseAddr(text)) {
				t.Fatal("non-public endpoint accepted")
			}
		})
	}
	for _, name := range []string{"localhost", "mail.local", "x.lan", "x.invalid", "x.test", "x.example", "127.0.0.1", "mx:25", "MX.example.net", "mx.example.net.", "-mx.example.net", "a..example.net", "user@mx.example.net"} {
		t.Run("host-"+name, func(t *testing.T) {
			if PublicHostname(name) {
				t.Fatal("noncanonical public host accepted")
			}
		})
	}
	for _, value := range []any{Scope{Address: "private-address"}, PublicPeer{Host: "private-host"}, PublicObservation{}, Fact{Reason: "private-detail"}} {
		raw, err := json.Marshal(value)
		if err != nil || string(raw) != "{}" {
			t.Fatal("private observation exposed by JSON")
		}
		if strings.Contains(fmt.Sprintf("%+v %#v", value, value), "private-address") || strings.Contains(fmt.Sprintf("%+v %#v", value, value), "private-host") || strings.Contains(fmt.Sprintf("%+v %#v", value, value), "private-detail") {
			t.Fatal("private observation exposed by formatting")
		}
	}
	now := time.Now().UTC()
	fact := Fact{State: "observed", StartedAt: now.Add(-time.Second), CheckedAt: now, ExpiresAt: now.Add(time.Second)}
	if !fact.FreshAt(now) {
		t.Fatal("actual bounded fact rejected")
	}
	for _, mutate := range []func(*Fact){func(f *Fact) { f.Reason = "caller-proof" }, func(f *Fact) { f.ExpiresAt = now }, func(f *Fact) { f.CheckedAt = now.Add(time.Second) }, func(f *Fact) { f.ExpiresAt = now.Add(6 * time.Minute) }} {
		copy := fact
		mutate(&copy)
		if copy.FreshAt(now) {
			t.Fatal("unconfirmed fact became fresh")
		}
	}
}
