//go:build linux

package runner

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	engineRuntime "github.com/anas-project/ANAS/internal/userinstance/instanceclient"
)

func llngUIFixture() bool { return os.Getenv("ANAS_GOPEED_LLNG_UI") == "1" }

// This is the real pinned LLNG protocol/UI with its explicit Demo personnel,
// not a production AD or full ANAS LLNG image acceptance claim. Gopeed embeds
// byte-identical UI assets extracted from the SHA-pinned official 1.9.3 release.
// TEST_CASES: GPD-T-010, GPD-T-011, GPD-T-012, GPD-T-015, GPD-T-016, GPD-T-017
func TestGopeedInstalledLLNGOfficialUI(t *testing.T) {
	if !llngUIFixture() || !multiHTTPFixture() || os.Getenv("ANAS_GOPEED_HTTP_GATEWAY") != "1" {
		t.Skip("fresh native IAM/UI guest required")
	}
	pid1, err := os.ReadFile("/proc/1/comm")
	cloud, e := os.ReadFile("/var/lib/cloud/data/instance-id")
	if err != nil || e != nil || strings.TrimSpace(string(pid1)) != "systemd" || !strings.HasPrefix(string(cloud), "anas-fa-native-") {
		t.Fatal("not isolated systemd")
	}
	runGopeedInstalledCoreHostdAdmission(t, true)
}

func setupInstalledLLNG(t *testing.T) {
	t.Helper()
	if !llngUIFixture() || os.Geteuid() != 0 {
		t.Fatal("not the IAM fixture")
	}
	if adUIFixture() {
		setupGopeedAD(t)
	}
	archive, err := os.Open("/inputs/llng-official.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	// Importing nine verified image layers with the disposable VM's vfs
	// driver is setup, not a bounded runtime operation. Keep the normal
	// Docker operation deadline unchanged and give only this fixed import
	// its own finite budget.
	loadContext, cancelLoad := context.WithTimeout(t.Context(), 180*time.Second)
	defer cancelLoad()
	load := exec.CommandContext(loadContext, "/usr/local/bin/docker", "--host", "unix:///run/docker.sock", "load")
	load.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin", "DOCKER_CONFIG=/run/anas-fileaccess-install/docker-client"}
	load.Stdin = archive
	if body, err := load.CombinedOutput(); err != nil {
		t.Fatal("fixed LLNG load", err, string(body))
	}
	const image = "sha256:4b23395bdbb0d3075d51792e6737bff5a83dcf8a43daf9d25435ac0a08a14ffd"
	if body, err := fileInstallDocker(t.Context(), nil, "image", "inspect", "--format", "{{.Id}}", image); err != nil || strings.TrimSpace(string(body)) != image {
		t.Fatal("wrong fixed LLNG image")
	}
	root := "/fixture/llng-native"
	if os.Mkdir(root, 0700) != nil {
		t.Fatal("new LLNG scope required")
	}
	configRaw, err := os.ReadFile("/inputs/llng-default.json")
	if err != nil {
		t.Fatal(err)
	}
	var c map[string]any
	if json.Unmarshal(configRaw, &c) != nil {
		t.Fatal("fixed native config")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]any{
		"portal": httpFixtureIssuer + "/", "domain": "127.0.0.1", "securedCookie": 1, "cookieSameSite": "Lax",
		"authentication": "Demo", "userDB": "Same", "checkXSS": 1, "portalSkin": "bootstrap",
		"issuerDBOpenIDConnectActivation": 1, "oidcServiceAllowAuthorizationCodeFlow": 1,
		"oidcServicePrivateKeySig": string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})),
		"oidcServicePublicKeySig":  string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public})), "oidcServiceKeyIdSig": "isolated-native-llng",
		"oidcRPMetaDataOptions": map[string]any{"gopeed": map[string]any{
			"oidcRPMetaDataOptionsClientID": "anas-gopeed", "oidcRPMetaDataOptionsPublic": 1, "oidcRPMetaDataOptionsRequirePKCE": 1,
			"oidcRPMetaDataOptionsUserIDAttr": "anasIdentityAnchor", "oidcRPMetaDataOptionsIDTokenSignAlg": "RS256", "oidcRPMetaDataOptionsIDTokenForceClaims": 1,
			"oidcRPMetaDataOptionsRedirectUris": httpFixtureOrigin + "/oidc/callback", "oidcRPMetaDataOptionsPostLogoutRedirectUris": httpFixtureOrigin + "/oidc/logout-callback",
			"oidcRPMetaDataOptionsBypassConsent": 1, "oidcRPMetaDataOptionsLogoutBypassConfirm": 1, "oidcRPMetaDataOptionsRule": "$anasIdentityAnchor ne ''",
			"oidcRPMetaDataOptionsLogoutUrl": httpFixtureOrigin + "/oidc/backchannel-logout", "oidcRPMetaDataOptionsLogoutType": "back", "oidcRPMetaDataOptionsLogoutSessionRequired": 0,
		}}, "oidcRPMetaDataExportedVars": map[string]any{"gopeed": map[string]string{"name": "cn", "email": "mail"}},
	} {
		c[k] = v
	}
	macros, ok := c["macros"].(map[string]any)
	if !ok {
		t.Fatal("native macro configuration")
	}
	macros["anasIdentityAnchor"] = "$uid eq 'dwho' ? '" + fileAccessTestAnchor + "' : $uid eq 'rtyler' ? '" + multiHTTPAnchor + "' : ''"
	if adUIFixture() {
		configureLLNGDirectory(t, c, root)
	}
	body, _ := json.Marshal(c)
	if os.WriteFile(filepath.Join(root, "configuration.json"), body, 0600) != nil {
		t.Fatal("native config write")
	}
	const name = "anas-llng-official-ui-fixture"
	t.Cleanup(func() {
		if t.Failed() {
			body, _ := fileInstallDocker(context.Background(), nil, "logs", "--tail", "40", name)
			// Native access logs can contain OIDC query parameters. Preserve
			// them only in the disposable guest's root-private evidence, never
			// in the ordinary test output or a shared browser trace.
			_ = os.WriteFile("/fixture/logs/llng-native-private.log", body, 0600)
			t.Logf("native LLNG diagnostic retained privately: bytes=%d sha256=%x", len(body), sha256.Sum256(body))
		}
		_, _ = fileInstallDocker(context.Background(), nil, "rm", "-f", name)
	})
	args := []string{"run", "-d", "--name", name, "--network", "host", "--entrypoint", "/bin/sh",
		"--env", "SSODOMAIN=127.0.0.1", "--env", "PORT=18088", "--env", "IPV4_ONLY=true", "--env", "PORTAL_HOSTNAME=127.0.0.1", "--env", "LOGLEVEL=notice",
		// Same CA delivery mechanism as the LLNG Module. The back-channel
		// call verifies the fixture's TLS peer rather than disabling checks.
		"--env", "PERL_LWP_SSL_CA_FILE=/fixture-native-ca.pem", "--mount", "type=bind,src=/etc/anas/http-tls/cert.pem,dst=/fixture-native-ca.pem,readonly",
		"--mount", "type=bind,src=" + root + ",dst=/fixture-native,readonly", image, "-ec",
		"cp /fixture-native/configuration.json /var/lib/lemonldap-ng/conf/lmConf-1.json; chown www-data:www-data /var/lib/lemonldap-ng/conf/lmConf-1.json; sed -i -e 's/listen 80;/listen 18088;/' -e '/listen \\[::\\]:80;/d' /etc/nginx/sites-enabled/*; sed -i '/fastcgi_param LLTYPE/a\\    fastcgi_param HTTPS on;' /etc/nginx/sites-enabled/portal-nginx.conf; exec /docker-entrypoint.sh"}
	if adUIFixture() {
		args = adLLNGArguments(args)
	}
	if body, err := fileInstallDocker(t.Context(), nil, args...); err != nil {
		t.Fatal("native LLNG startup", err, string(body))
	}
	client := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	deadline := time.Now().Add(45 * time.Second)
	lastStatus := 0
	for {
		r, err := client.Get("http://127.0.0.1:18088/.well-known/openid-configuration")
		if err == nil {
			lastStatus = r.StatusCode
			body, readErr := io.ReadAll(io.LimitReader(r.Body, 64<<10))
			r.Body.Close()
			var discovery struct {
				Issuer string `json:"issuer"`
			}
			if r.StatusCode == 200 && readErr == nil && json.Unmarshal(body, &discovery) == nil && discovery.Issuer == httpFixtureIssuer+"/" {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("native LLNG discovery not ready; last HTTP status", lastStatus)
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Log("REAL_LLNG_2_23_4_DISCOVERY_READY")
	if adUIFixture() {
		startFixtureDirectoryWatcher(t)
		waitNativeDirectoryWatcher(t)
	}
}

func exerciseInstalledLLNGUI(t *testing.T, workspace string, api *engineRuntime.Client, cert []byte, recovery *adRecoveryDelivery) {
	t.Helper()
	block, _ := pem.Decode(cert)
	if block == nil {
		t.Fatal("public certificate")
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	spki := sha256.Sum256(certificate.RawSubjectPublicKeyInfo)
	manifest, err := os.ReadFile("/inputs/official-ui-manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var ui struct {
		Files map[string]string `json:"files"`
	}
	if json.Unmarshal(manifest, &ui) != nil || len(ui.Files) < 10 {
		t.Fatal("official UI manifest")
	}
	readyData := map[string]any{"schema": "anas-isolated-llng-ui/v1", "issuer": httpFixtureIssuer + "/", "origin": httpFixtureOrigin, "spki": base64.StdEncoding.EncodeToString(spki[:]), "ui": ui.Files, "people": []string{"dwho", "rtyler"}}
	if adUIFixture() {
		readyData["directory"] = "isolated-ad"
		readyData["people"] = []string{"alice", "bob"}
	}
	if adRecoveryFixture() {
		readyData["partial_downloads"] = true
	}
	if btRecoveryFixture() || btSeedingFixture() {
		readyData["partial_downloads"] = false
		readyData["bt_downloads"] = []map[string]string{{"name": btFixtureNames[0], "kind": "torrent", "url": btFixtureURL(btFixtureNames[0], false)}, {"name": btFixtureNames[1], "kind": "magnet", "url": btFixtureURL(btFixtureNames[1], true)}}
	}
	if btSeedingFixture() {
		readyData["bt_seeding"] = true
	}
	ready, _ := json.Marshal(readyData)
	// The outside owner polls this file; publish a complete JSON object by
	// rename rather than exposing an empty/truncated file during WriteFile.
	if writeFileAtomic("/fixture/iam-ui-ready.json", ready, 0600) != nil {
		t.Fatal("ready publication")
	}
	deadline := time.Now().Add(330 * time.Second)
	var result struct {
		CredentialDigests []string        `json:"credential_digests"`
		Schema            string          `json:"schema"`
		Passed            bool            `json:"passed"`
		Checks            map[string]bool `json:"checks"`
	}
	for {
		body, err := os.ReadFile("/fixture/iam-ui-browser-result.json")
		if err == nil {
			if json.Unmarshal(body, &result) != nil {
				t.Fatal("browser result")
			}
			break
		}
		if time.Now().After(deadline) || t.Context().Err() != nil {
			t.Fatal("browser fixture deadline")
		}
		time.Sleep(250 * time.Millisecond)
	}
	if result.Schema != "anas-isolated-llng-ui/v1" || !result.Passed {
		if publicTargetsFixture() {
			ids := diagnosePublicInitialFiles(t, workspace)
			states := []map[string]any{}
			for _, id := range ids {
				v, e := api.Control(t.Context(), id, "inspect", "", 15)
				states = append(states, map[string]any{"confirmed": e == nil, "state": v.State, "prepared": v.LimitsPrepared, "ready": v.LimitsReady, "problem": v.LimitsProblem})
				service := "engine_" + strings.TrimPrefix(id, "u-")
				body, _ := fileInstallDocker(t.Context(), nil, "logs", "--tail", "50", "admission_gopeed-"+service+"-1")
				_ = os.WriteFile("/fixture/logs/public-initial-"+service+"-private.log", body, 0600)
			}
			body, _ := json.MarshalIndent(states, "", "  ")
			_ = os.WriteFile("/fixture/logs/public-initial-states.json", body, 0600)
		}
		t.Error("actual browser failed; inspect bounded browser report")
		verifyBrowserCredentials(t, workspace, result.CredentialDigests)
		t.FailNow()
	}
	verifyBrowserCredentials(t, workspace, result.CredentialDigests)
	for _, key := range []string{"native_login", "official_ui", "two_users", "private_tasks", "download", "ordinary_logout", "credential_boundary"} {
		if !result.Checks[key] {
			t.Fatal("missing actual browser check", key)
		}
	}
	for index, person := range []struct {
		home, id, file string
		uid            uint32
	}{{"alice", httpFixtureInstance, "admission.bin", 20001}, {"bob", multiHTTPInstance, "bob-ui.bin", 20003}} {
		if formalHookFixture() {
			person.id = publishedOwners(t, workspace)[index].ID
		}
		state, err := api.Control(t.Context(), person.id, "inspect", "", 60)
		if err != nil || !state.Ready() {
			t.Fatal("browser did not retain real engine", person.home, err)
		}
		path := filepath.Join(workspace, gopeedFixtureData()+"/Home", person.home, "Downloads", person.file)
		body, err := os.ReadFile(path)
		info, e := os.Stat(path)
		if err != nil || e != nil || !bytes.Equal(body, admissionContent()) {
			t.Fatal("native UI download contents", person.home)
		}
		st := info.Sys().(*syscall.Stat_t)
		expectedUID, expectedGID := person.uid, uint32(20000)
		if adUIFixture() {
			binding := initialDownloadBinding(t, workspace, index, person.id)
			expectedUID, expectedGID = binding.Result.Identity.UID, binding.Result.Identity.GID
			verifyADIdentity(t, binding)
		}
		if st.Uid != expectedUID || st.Gid != expectedGID || info.Mode().Perm() != 0600 {
			t.Fatal("UI file identity")
		}
		sum := sha256.Sum256(body)
		t.Logf("REAL_LLNG_UI_DOWNLOAD user=%s bytes=%d sha256=%s uid=%d", person.home, len(body), hex.EncodeToString(sum[:]), st.Uid)
	}
	t.Log("REAL_LLNG_OFFICIAL_UI_BROWSER_VERIFIED")
	if applyPublishFixture() {
		exerciseGopeedPublication(t, workspace, api)
		return
	}
	if applyPreflightFixture() {
		exerciseGopeedApplyPreflight(t, workspace, api)
		return
	}
	if limitsPolicyFixture() {
		exerciseGopeedLimitsPolicy(t, workspace, api)
		return
	}
	if limitsRecoveryFixture() {
		exerciseGopeedLimitsRecovery(t, workspace, api)
		return
	}
	if bandwidthFixture() {
		exerciseGopeedBandwidth(t, workspace, api, readyData)
		return
	}
	if btSeedingFixture() {
		exerciseBTSeeding(t, workspace, api, readyData)
		return
	}
	if adUIFixture() {
		verifyADRevocation(t, workspace, api)
	}
	if adRecoveryFixture() {
		exerciseADRecovery(t, workspace, api, readyData, recovery)
	}
}

func verifyBrowserCredentials(t *testing.T, workspace string, digests []string) {
	t.Helper()
	if !formalHookFixture() {
		return
	}
	if digests == nil {
		t.Fatal("missing browser credential observation")
	}
	for _, owner := range publishedOwners(t, workspace) {
		for _, digest := range digests {
			if owner.TokenDigest == digest {
				t.Fatal("browser exposed an instance credential")
			}
		}
	}
}
