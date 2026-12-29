package consoleauth

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/argon2"
)

func TestPasswordPHCAndVerification(t *testing.T) {
	encoded, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=65536,t=3,p=2$") {
		t.Fatalf("PHC = %q", encoded)
	}
	verified, err := VerifyPassword(encoded, "correct horse battery staple")
	if err != nil || !verified {
		t.Fatalf("correct password = %t, %v", verified, err)
	}
	verified, err = VerifyPassword(encoded, "wrong password")
	if err != nil || verified {
		t.Fatalf("wrong password = %t, %v", verified, err)
	}
	for _, malformed := range []string{
		"plaintext",
		strings.Replace(encoded, "m=65536", "m=1024", 1),
		strings.Replace(encoded, "p=2", "p=2,x=1", 1),
		encoded + "junk",
	} {
		if _, err := VerifyPassword(malformed, "password"); err == nil {
			t.Fatalf("malformed PHC accepted: %q", malformed)
		}
	}
}

func TestLocalOwnerSessionLifecycleAndRestart(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "auth")
	audit := &memoryAudit{}
	clock := newTestClock()
	store := openTestStore(t, directory, audit, clock)
	if err := store.SetOwnerPassword(context.Background(), "owner-password"); err != nil {
		t.Fatal(err)
	}
	assertPrivatePath(t, filepath.Join(directory, localFileName), 0o600)
	assertFileOmits(t, filepath.Join(directory, localFileName), "owner-password")

	if _, err := store.LoginLocal(context.Background(), LocalLoginRequest{Password: "wrong", Origin: "https://anas.example"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong login error = %v", err)
	}
	credential, err := store.LoginLocal(context.Background(), LocalLoginRequest{Password: "owner-password", Origin: "HTTPS://ANAS.EXAMPLE:443/"})
	if err != nil {
		t.Fatal(err)
	}
	assertCredentialEntropy(t, credential.Token)
	assertCredentialEntropy(t, credential.CSRFToken)
	if credential.Origin != "https://anas.example" || credential.ExpiresAt.Sub(credential.CreatedAt) != LocalSessionAbsoluteTTL {
		t.Fatalf("credential = %#v", credential)
	}
	assertFileOmits(t, filepath.Join(directory, localFileName), credential.Token, credential.CSRFToken)

	for _, request := range []LocalAuthenticationRequest{
		{SessionToken: credential.Token, CSRFToken: "wrong", Origin: credential.Origin, RequireCSRF: true},
		{SessionToken: credential.Token, CSRFToken: credential.CSRFToken, Origin: "https://other.example", RequireCSRF: true},
	} {
		if _, err := store.AuthenticateLocal(context.Background(), request); err == nil {
			t.Fatalf("unauthorized local request succeeded: %#v", request)
		}
	}
	clock.Advance(20 * time.Minute)
	restarted := openTestStore(t, directory, audit, clock)
	principal, err := restarted.AuthenticateLocal(context.Background(), LocalAuthenticationRequest{
		SessionToken: credential.Token, CSRFToken: credential.CSRFToken,
		Origin: credential.Origin, RequireCSRF: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if principal.ExpiresAt != credential.ExpiresAt || principal.IdleExpiresAt.Sub(credential.CreatedAt) != 50*time.Minute {
		t.Fatalf("principal = %#v", principal)
	}
	if err := restarted.LogoutLocal(context.Background(), LocalLogoutRequest{
		SessionToken: credential.Token, CSRFToken: "wrong", Origin: credential.Origin,
	}); !errors.Is(err, ErrCSRFMismatch) {
		t.Fatalf("logout CSRF error = %v", err)
	}
	if _, err := restarted.AuthenticateLocal(context.Background(), LocalAuthenticationRequest{
		SessionToken: credential.Token, Origin: credential.Origin,
	}); err != nil {
		t.Fatalf("failed CSRF logout revoked session: %v", err)
	}
	if err := restarted.LogoutLocal(context.Background(), LocalLogoutRequest{
		SessionToken: credential.Token, CSRFToken: credential.CSRFToken, Origin: credential.Origin,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AuthenticateLocal(context.Background(), LocalAuthenticationRequest{SessionToken: credential.Token, Origin: credential.Origin}); !errors.Is(err, ErrSessionUnauthorized) {
		t.Fatalf("logged out authentication error = %v", err)
	}

	events := audit.Events()
	var loginSuccess, loginFailure, logout bool
	for _, event := range events {
		if event.Action == AuditLocalLogin && event.Outcome == AuditSuccess {
			loginSuccess = true
		}
		if event.Action == AuditLocalLogin && event.Outcome == AuditFailure {
			loginFailure = true
		}
		if event.Action == AuditLocalLogout && event.Outcome == AuditSuccess {
			logout = true
		}
	}
	if !loginSuccess || !loginFailure || !logout {
		t.Fatalf("audit events = %#v", events)
	}
}

func TestPasswordChangeAndRevocationInvalidateLocalSessions(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "auth")
	audit := &memoryAudit{}
	clock := newTestClock()
	store := openTestStore(t, directory, audit, clock)
	if err := store.SetOwnerPassword(context.Background(), "password-one"); err != nil {
		t.Fatal(err)
	}
	first, err := store.LoginLocal(context.Background(), LocalLoginRequest{Password: "password-one", Origin: "https://anas.example"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.LoginLocal(context.Background(), LocalLoginRequest{Password: "password-one", Origin: "https://anas.example"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RevokeLocalSessions(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{first.Token, second.Token} {
		if _, err := store.AuthenticateLocal(context.Background(), LocalAuthenticationRequest{SessionToken: token, Origin: "https://anas.example"}); !errors.Is(err, ErrSessionUnauthorized) {
			t.Fatalf("revoked session error = %v", err)
		}
	}
	third, err := store.LoginLocal(context.Background(), LocalLoginRequest{Password: "password-one", Origin: "https://anas.example"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetOwnerPassword(context.Background(), "password-two"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.AuthenticateLocal(context.Background(), LocalAuthenticationRequest{SessionToken: third.Token, Origin: "https://anas.example"}); !errors.Is(err, ErrSessionUnauthorized) {
		t.Fatalf("password-rotation session error = %v", err)
	}
	if _, err := store.LoginLocal(context.Background(), LocalLoginRequest{Password: "password-one", Origin: "https://anas.example"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password error = %v", err)
	}
	if _, err := store.LoginLocal(context.Background(), LocalLoginRequest{Password: "password-two", Origin: "https://anas.example"}); err != nil {
		t.Fatal(err)
	}
}

func TestLocalObserveOnlyAuthenticationDoesNotExtendIdleExpiry(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "auth")
	audit := &memoryAudit{}
	clock := newTestClock()
	store := openTestStore(t, directory, audit, clock)
	if err := store.SetOwnerPassword(context.Background(), "owner-password"); err != nil {
		t.Fatal(err)
	}
	credential, err := store.LoginLocal(context.Background(), LocalLoginRequest{
		Password: "owner-password", Origin: "https://anas.example",
	})
	if err != nil {
		t.Fatal(err)
	}

	clock.Advance(20 * time.Minute)
	principal, err := store.AuthenticateLocal(context.Background(), LocalAuthenticationRequest{
		SessionToken: credential.Token, Origin: credential.Origin, ObserveOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if principal.IdleExpiresAt != credential.IdleExpiresAt {
		t.Fatalf("observe-only idle expiry = %s, want %s", principal.IdleExpiresAt, credential.IdleExpiresAt)
	}

	clock.Advance(10 * time.Minute)
	if _, err := store.AuthenticateLocal(context.Background(), LocalAuthenticationRequest{
		SessionToken: credential.Token, Origin: credential.Origin, ObserveOnly: true,
	}); !errors.Is(err, ErrCredentialExpired) {
		t.Fatalf("observe-only idle expiry error = %v", err)
	}
}

func TestLocalSessionRefreshRotatesCSRFAcrossRestart(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "auth")
	audit := &memoryAudit{}
	clock := newTestClock()
	store := openTestStore(t, directory, audit, clock)
	if err := store.SetOwnerPassword(context.Background(), "owner-password"); err != nil {
		t.Fatal(err)
	}
	session, err := store.LoginLocal(context.Background(), LocalLoginRequest{
		Password: "owner-password", Origin: "https://anas.example",
	})
	if err != nil {
		t.Fatal(err)
	}
	clock.Advance(20 * time.Minute)
	refreshed, err := store.RefreshLocalSession(context.Background(), LocalSessionRefreshRequest{
		SessionToken: session.Token, Origin: session.Origin,
	})
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.CSRFToken == "" || refreshed.CSRFToken == session.CSRFToken || refreshed.ExpiresAt != session.ExpiresAt || refreshed.IdleExpiresAt.Sub(session.CreatedAt) != 50*time.Minute {
		t.Fatalf("refreshed credential = %#v", refreshed)
	}
	restarted := openTestStore(t, directory, audit, clock)
	request := LocalAuthenticationRequest{SessionToken: session.Token, Origin: session.Origin, RequireCSRF: true}
	request.CSRFToken = session.CSRFToken
	if _, err := restarted.AuthenticateLocal(context.Background(), request); !errors.Is(err, ErrCSRFMismatch) {
		t.Fatalf("old CSRF error = %v", err)
	}
	request.CSRFToken = refreshed.CSRFToken
	if _, err := restarted.AuthenticateLocal(context.Background(), request); err != nil {
		t.Fatalf("new CSRF authentication = %v", err)
	}
}

func TestLocalAuditFailureDoesNotCommitSessionOrRevocation(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "auth")
	audit := &memoryAudit{}
	clock := newTestClock()
	store := openTestStore(t, directory, audit, clock)
	if err := store.SetOwnerPassword(context.Background(), "owner-password"); err != nil {
		t.Fatal(err)
	}
	audit.FailNext()
	if _, err := store.LoginLocal(context.Background(), LocalLoginRequest{Password: "owner-password", Origin: "https://anas.example"}); !errors.Is(err, ErrAuditUnavailable) {
		t.Fatalf("login audit error = %v", err)
	}
	state, err := store.loadLocalState()
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Sessions) != 0 {
		t.Fatalf("failed login audit committed sessions: %#v", state.Sessions)
	}
	credential, err := store.LoginLocal(context.Background(), LocalLoginRequest{Password: "owner-password", Origin: "https://anas.example"})
	if err != nil {
		t.Fatal(err)
	}
	audit.FailNext()
	if err := store.LogoutLocal(context.Background(), LocalLogoutRequest{
		SessionToken: credential.Token, CSRFToken: credential.CSRFToken, Origin: credential.Origin,
	}); !errors.Is(err, ErrAuditUnavailable) {
		t.Fatalf("logout audit error = %v", err)
	}
	if _, err := store.AuthenticateLocal(context.Background(), LocalAuthenticationRequest{SessionToken: credential.Token, Origin: credential.Origin}); err != nil {
		t.Fatalf("failed logout audit revoked session: %v", err)
	}
	audit.FailNext()
	if err := store.RevokeLocalSessions(context.Background()); !errors.Is(err, ErrAuditUnavailable) {
		t.Fatalf("revocation audit error = %v", err)
	}
	if _, err := store.AuthenticateLocal(context.Background(), LocalAuthenticationRequest{SessionToken: credential.Token, Origin: credential.Origin}); err != nil {
		t.Fatalf("failed revocation audit revoked session: %v", err)
	}
}

func TestLocalLoginWithoutOwnerFailsClosedAndIsAudited(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "auth")
	audit := &memoryAudit{}
	store := openTestStore(t, directory, audit, newTestClock())
	if _, err := store.LoginLocal(context.Background(), LocalLoginRequest{Password: "guess", Origin: "https://anas.example"}); !errors.Is(err, ErrOwnerNotConfigured) {
		t.Fatalf("login without owner error = %v", err)
	}
	events := audit.Events()
	if len(events) != 1 || events[0].Action != AuditLocalLogin || events[0].Outcome != AuditFailure {
		t.Fatalf("audit events = %#v", events)
	}
	if _, err := os.Stat(filepath.Join(directory, localFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("login without owner wrote state: %v", err)
	}
}

func TestLocalStepUpIsSessionStateBoundAuditedAndDigestOnly(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "auth")
	audit := &memoryAudit{}
	clock := newTestClock()
	store := openTestStore(t, directory, audit, clock)
	if err := store.SetOwnerPassword(context.Background(), "owner-password"); err != nil {
		t.Fatal(err)
	}
	session, err := store.LoginLocal(context.Background(), LocalLoginRequest{Password: "owner-password", Origin: "https://anas.example"})
	if err != nil {
		t.Fatal(err)
	}
	request := LocalStepUpRequest{
		SessionToken: session.Token, CSRFToken: session.CSRFToken, Origin: session.Origin, Password: "owner-password",
		Action: "deployment.apply", WorkspaceID: "main", TargetID: "deployment-a", StateDigest: strings.Repeat("a", 64),
	}
	audit.FailNext()
	if _, err := store.IssueLocalStepUp(context.Background(), request); !errors.Is(err, ErrAuditUnavailable) {
		t.Fatalf("step-up audit error = %v", err)
	}
	state, err := store.loadLocalState()
	if err != nil {
		t.Fatal(err)
	}
	if len(state.StepUps) != 0 {
		t.Fatalf("failed audit persisted step-up proof: %#v", state.StepUps)
	}
	credential, err := store.IssueLocalStepUp(context.Background(), request)
	request.Password = ""
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(credential.Token, "sup_") || credential.ExpiresAt.Sub(credential.CreatedAt) != LocalStepUpTTL ||
		credential.SessionDigest != credentialDigest(session.Token) {
		t.Fatalf("step-up credential = %#v", credential)
	}
	assertFileOmits(t, filepath.Join(directory, localFileName), credential.Token, "owner-password", session.Token, session.CSRFToken)

	authentication := LocalStepUpAuthenticationRequest{
		SessionToken: session.Token, Origin: session.Origin, Token: credential.Token,
		Action: credential.Action, WorkspaceID: credential.WorkspaceID, TargetID: credential.TargetID, StateDigest: credential.StateDigest,
	}
	restarted := openTestStore(t, directory, audit, clock)
	binding, err := restarted.AuthenticateLocalStepUp(context.Background(), authentication)
	if err != nil || binding.Digest != credential.Digest || binding.SessionDigest != credential.SessionDigest {
		t.Fatalf("step-up binding = %#v, %v", binding, err)
	}
	drifted := authentication
	drifted.StateDigest = strings.Repeat("b", 64)
	if _, err := restarted.AuthenticateLocalStepUp(context.Background(), drifted); !errors.Is(err, ErrStepUpUnauthorized) {
		t.Fatalf("drifted state error = %v", err)
	}
	if err := restarted.LogoutLocal(context.Background(), LocalLogoutRequest{
		SessionToken: session.Token, CSRFToken: session.CSRFToken, Origin: session.Origin,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := restarted.AuthenticateLocalStepUp(context.Background(), authentication); !errors.Is(err, ErrStepUpUnauthorized) {
		t.Fatalf("logged-out step-up error = %v", err)
	}
	for _, event := range audit.Events() {
		if event.Action == AuditLocalStepUp && event.Outcome == AuditSuccess {
			if event.AuthorizedAction != "deployment.apply" || event.WorkspaceID != "main" || event.TargetID != "deployment-a" {
				t.Fatalf("step-up audit event = %#v", event)
			}
			return
		}
	}
	t.Fatal("successful step-up audit event was not recorded")
}

func TestConsumeLocalStepUpIsAtomicAndSingleUse(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "auth")
	store := openTestStore(t, directory, &memoryAudit{}, newTestClock())
	if err := store.SetOwnerPassword(context.Background(), "owner-password"); err != nil {
		t.Fatal(err)
	}
	session, err := store.LoginLocal(context.Background(), LocalLoginRequest{Password: "owner-password", Origin: "https://anas.example"})
	if err != nil {
		t.Fatal(err)
	}
	credential, err := store.IssueLocalStepUp(context.Background(), LocalStepUpRequest{
		SessionToken: session.Token, CSRFToken: session.CSRFToken, Origin: session.Origin, Password: "owner-password",
		Action: "local_admin.reveal", WorkspaceID: "main", TargetID: "lad_" + strings.Repeat("a", 64), StateDigest: strings.Repeat("b", 64),
	})
	if err != nil {
		t.Fatal(err)
	}
	request := LocalStepUpAuthenticationRequest{
		SessionToken: session.Token, Origin: session.Origin, Token: credential.Token,
		Action: credential.Action, WorkspaceID: credential.WorkspaceID, TargetID: credential.TargetID, StateDigest: credential.StateDigest,
	}
	binding, err := store.ConsumeLocalStepUp(context.Background(), request)
	if err != nil || binding.Digest != credential.Digest {
		t.Fatalf("consumed binding = %#v, %v", binding, err)
	}
	if _, err := store.ConsumeLocalStepUp(context.Background(), request); !errors.Is(err, ErrStepUpUnauthorized) {
		t.Fatalf("second consume error = %v", err)
	}
	restarted := openTestStore(t, directory, &memoryAudit{}, newTestClock())
	if _, err := restarted.AuthenticateLocalStepUp(context.Background(), request); !errors.Is(err, ErrStepUpUnauthorized) {
		t.Fatalf("consumed proof survived restart: %v", err)
	}
}

func TestOwnerPasswordMinimumAppliesOnlyWhenSetting(t *testing.T) {
	for _, password := range []string{"", "1234567", "密码密码密码密"} {
		if _, err := HashPassword(password); !errors.Is(err, ErrPasswordTooShort) {
			t.Fatalf("HashPassword(%q) = %v", password, err)
		}
	}
	for _, password := range []string{"12345678", "密码密码密码密码", strings.Repeat("a", 1024)} {
		if _, err := HashPassword(password); err != nil {
			t.Fatalf("HashPassword(%d bytes) = %v", len(password), err)
		}
	}
	if _, err := HashPassword(strings.Repeat("a", 1025)); err == nil || errors.Is(err, ErrPasswordTooShort) {
		t.Fatalf("overlong password = %v", err)
	}

	// A record stored before the minimum existed still verifies.
	salt := make([]byte, argonSaltBytes)
	digest := argon2.IDKey([]byte("short"), salt, argonIterations, argonMemoryKiB, argonParallelism, argonKeyBytes)
	stored := fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemoryKiB, argonIterations, argonParallelism,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(digest))
	if ok, err := VerifyPassword(stored, "short"); err != nil || !ok {
		t.Fatalf("stored short password = %v, %v", ok, err)
	}
}
