// TEST_CASES: MAILMOD-T-116
package httpapi

import (
	"context"
	"encoding/json"
	"github.com/anas-project/ANAS/internal/application"
	"github.com/anas-project/ANAS/internal/serviceauth"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestServiceMailTransferMachineOnlyRouteBoundaries(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	issues, consumes := 0, 0
	api := &ServiceAPIOptions{Authenticate: func(_ context.Context, token, permission, workspace, resource string) (string, error) {
		if workspace != "main" || resource != "mail" {
			return "", serviceauth.ErrForbidden
		}
		if token == "issuer" && permission == serviceauth.MailTransferIssuePermission {
			return "mail-client", nil
		}
		if token == "consumer" && permission == serviceauth.MailTransferConsumePermission {
			return "portal-client", nil
		}
		return "", serviceauth.ErrForbidden
	}, Factory: func(string) application.ApplicationCredentialService { return nil }, Audit: func(context.Context, ServiceCredentialAuditEvent) error { return nil }}
	input := serviceauth.MailTransferEnvelope{Source: "mail", Target: "user_portal", Action: "authorize", BodySHA256: strings.Repeat("a", 64)}
	reviewInput := input
	reviewInput.Action = "review"
	api.MailTransferIssue = func(ctx context.Context, c ServiceMailTransferCall) (serviceauth.MailTransferTicketResult, func(), error) {
		issues++
		if c.ClientID != "mail-client" || c.WorkspaceID != "main" || c.WorkspacePath == "" || c.Envelope != input && c.Envelope != reviewInput || c.Reauthorize(ctx) != nil {
			t.Fatal("wrong trusted machine scope")
		}
		now := time.Now().UTC()
		return serviceauth.MailTransferTicketResult{Schema: "anas.mail-address-transfer-ticket/v1", MailTransferEnvelope: c.Envelope, Workspace: "main", Ticket: "mat1-" + strings.Repeat("b", 64), IssuedAt: now, ExpiresAt: now.Add(15 * time.Second)}, func() {}, nil
	}
	api.MailTransferConsume = func(ctx context.Context, c ServiceMailTransferCall) (serviceauth.MailTransferMachineBinding, error) {
		consumes++
		if c.ClientID != "portal-client" || c.Envelope != input || c.Reauthorize(ctx) != nil {
			t.Fatal("wrong receiver scope")
		}
		return serviceauth.MailTransferMachineBinding{Schema: "anas.mail-address-transfer-machine/v1", MailTransferEnvelope: input, Workspace: "main", SourceClientID: "mail-client", TargetClientID: "portal-client", CheckedAt: time.Now().UTC()}, nil
	}
	h, e := New(Options{Registry: registry, Security: SecurityOptions{InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }}, ServiceAPI: api})
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(input)
	body := string(raw)
	path := "/api/v1/service/workspaces/main/applications/mail/mail-address-transfer-ticket"
	for _, tc := range []struct {
		name, body, token, path string
		want                    int
	}{
		{"valid issue", body, "issuer", path, 200},
		{"valid review issue", strings.Replace(body, `"authorize"`, `"review"`, 1), "issuer", path, 200},
		{"other existing permission", body, "verification", path, 403},
		{"consumer cannot issue", body, "consumer", path, 403},
		{"browser actor cannot attest", strings.TrimSuffix(body, "}") + `,"actor":"admin"}`, "issuer", path, 400},
		{"duplicate action", strings.TrimSuffix(body, "}") + `,"action":"commit"}`, "issuer", path, 400},
		{"null field", strings.Replace(body, `"source":"mail"`, `"source":null`, 1), "issuer", path, 400},
		{"wrong service", strings.Replace(body, `"mail"`, `"other"`, 1), "issuer", path, 400},
		{"wrong action", strings.Replace(body, `"authorize"`, `"create-user"`, 1), "issuer", path, 400},
		{"wrong resource", body, "issuer", strings.Replace(path, "/mail/", "/other/", 1), 404},
		{"no query", body, "issuer", path + "?ticket=ignored", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := issues
			w := bindingTestRequest(MailInstallOnly(h), "POST", tc.path, tc.token, tc.body, "application/json", true)
			if w.Code != tc.want {
				t.Fatalf("status %d want %d", w.Code, tc.want)
			}
			if tc.want == 200 {
				before++
			}
			if issues != before {
				t.Fatal("denied issue reached producer")
			}
		})
	}
	consume := strings.TrimSuffix(body, "}") + `,"ticket":"mat1-` + strings.Repeat("b", 64) + `"}`
	w := bindingTestRequest(MailInstallOnly(h), "POST", path+"/consume", "consumer", consume, "application/json", true)
	if w.Code != 404 || consumes != 0 {
		t.Fatal("Mail Unix listener exposed consumer")
	}
	w = bindingTestRequest(h, "POST", path+"/consume", "consumer", consume, "application/json", true)
	if w.Code != 200 || consumes != 1 {
		t.Fatal("normal HTTPS receiver unavailable")
	}
	bootstrap, e := New(Options{Registry: registry, Security: SecurityOptions{InitialState: StateBootstrap, HostAllowed: func(*http.Request) bool { return true }}, ServiceAPI: api})
	if e != nil {
		t.Fatal(e)
	}
	before := issues
	w = bindingTestRequest(bootstrap, "POST", path, "issuer", body, "application/json", true)
	if w.Code == 200 || issues != before {
		t.Fatal("bootstrap minted ticket")
	}
	w = bindingTestRequest(h, "POST", path, "issuer", body, "application/json", false)
	if w.Code == 200 || issues != before {
		t.Fatal("plaintext minted ticket")
	}
}

func TestServiceMailTransferReverseListenerAndPurposeBoundaries(t *testing.T) {
	registry, _ := testRegistry(t, "main")
	issues, consumes := 0, 0
	input := serviceauth.MailTransferEnvelope{Source: "user_portal", Target: "mail", Action: "authority", BodySHA256: strings.Repeat("a", 64), NotAfter: time.Now().UTC().Add(90 * time.Second).Format(time.RFC3339Nano)}
	api := &ServiceAPIOptions{Authenticate: func(_ context.Context, token, permission, workspace, resource string) (string, error) {
		if workspace != "main" || resource != "mail" {
			return "", serviceauth.ErrForbidden
		}
		if token == "portal" && permission == serviceauth.MailTransferAuthorityIssuePermission {
			return "portal-client", nil
		}
		if token == "mail" && permission == serviceauth.MailTransferAuthorityConsumePermission {
			return "mail-client", nil
		}
		return "", serviceauth.ErrForbidden
	}, Factory: func(string) application.ApplicationCredentialService { return nil }, Audit: func(context.Context, ServiceCredentialAuditEvent) error { return nil }}
	api.MailTransferIssue = func(_ context.Context, c ServiceMailTransferCall) (serviceauth.MailTransferTicketResult, func(), error) {
		issues++
		now := time.Now().UTC()
		return serviceauth.MailTransferTicketResult{Schema: "anas.mail-address-transfer-ticket/v1", MailTransferEnvelope: input, Workspace: "main", Ticket: "mat1-" + strings.Repeat("b", 64), IssuedAt: now, ExpiresAt: now.Add(15 * time.Second)}, func() {}, nil
	}
	api.MailTransferConsume = func(_ context.Context, c ServiceMailTransferCall) (serviceauth.MailTransferMachineBinding, error) {
		consumes++
		return serviceauth.MailTransferMachineBinding{Schema: "anas.mail-address-transfer-machine/v1", MailTransferEnvelope: input, Workspace: "main", SourceClientID: "portal-client", TargetClientID: "mail-client", CheckedAt: time.Now().UTC()}, nil
	}
	h, e := New(Options{Registry: registry, Security: SecurityOptions{InitialState: StateFull, HostAllowed: func(*http.Request) bool { return true }}, ServiceAPI: api})
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(input)
	body := string(raw)
	consume := strings.TrimSuffix(body, "}") + `,"ticket":"mat1-` + strings.Repeat("b", 64) + `"}`
	path := "/api/v1/service/workspaces/main/applications/mail/mail-address-transfer-authority-ticket"
	for _, tc := range []struct {
		name, path, token, body string
		socket                  bool
		want                    int
	}{
		{"portal normal https", path, "portal", body, false, 200},
		{"portal cannot issue from mail socket", path, "portal", body, true, 404},
		{"mail socket exact consume", path + "/consume", "mail", consume, true, 200},
		{"mail consume unavailable on tcp", path + "/consume", "mail", consume, false, 404},
		{"other direction", strings.Replace(path, "-authority-ticket", "-ticket", 1), "portal", body, false, 403},
		{"no original expiry", path, "portal", strings.Replace(body, `,"not_after":"`+input.NotAfter+`"`, "", 1), false, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var handler http.Handler = h
			if tc.socket {
				handler = MailInstallOnly(h)
			}
			before := issues + consumes
			w := bindingTestRequest(handler, "POST", tc.path, tc.token, tc.body, "application/json", true)
			if w.Code != tc.want {
				t.Fatalf("status %d want %d", w.Code, tc.want)
			}
			if tc.want == 200 {
				before++
			}
			if issues+consumes != before {
				t.Fatal("rejected listener reached ticket producer")
			}
		})
	}
}
