package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func certificateFixture(t *testing.T, name string, expired bool) ([]byte, []byte) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(now.UnixNano()), Subject: pkix.Name{CommonName: name},
		DNSNames:  []string{"example.test", "*.example.test"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(30 * 24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature,
	}
	if expired {
		cert.NotAfter = now.Add(-time.Minute)
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
}

func writeCertificateFile(t *testing.T, path string, content []byte) {
	t.Helper()
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestCertificateConfigRetainsLastValidPair(t *testing.T) {
	if _, err := exec.LookPath("openssl"); err != nil {
		t.Skip("openssl unavailable")
	}
	root := t.TempDir()
	certPath, keyPath := filepath.Join(root, "source.crt"), filepath.Join(root, "source.key")
	configPath := filepath.Join(root, "cert.yml")
	publish := func() string {
		t.Helper()
		cmd := exec.Command("sh", "../traefik/anas-cert-watch.sh", "--once", root, certPath, keyPath)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("certificate publisher: %v: %s", err, out)
		}
		return string(out)
	}
	publish()
	if _, err := os.Stat(configPath); !os.IsNotExist(err) {
		t.Fatal("missing source pair published a configuration")
	}
	firstCert, firstKey := certificateFixture(t, "internal", false)
	secondCert, secondKey := certificateFixture(t, "ACME replacement", false)
	writeCertificateFile(t, certPath, firstCert)
	writeCertificateFile(t, keyPath, firstKey)
	publish()
	previous, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(configPath)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatal("TLS configuration must be owner-only")
	}
	if output := publish(); output != "" {
		t.Fatalf("unchanged pair was republished: %s", output)
	}
	after, err := os.Stat(configPath)
	if err != nil || !after.ModTime().Equal(info.ModTime()) {
		t.Fatal("unchanged pair rewrote the watched configuration")
	}
	for _, tc := range []struct {
		name      string
		cert, key []byte
	}{
		{"certificate replaced before key", secondCert, firstKey},
		{"invalid certificate", []byte("incomplete PEM"), secondKey},
		{"empty certificate", nil, secondKey},
		{"missing private key", secondCert, nil},
		{"invalid private key", secondCert, []byte("incomplete key")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeCertificateFile(t, certPath, tc.cert)
			writeCertificateFile(t, keyPath, tc.key)
			if tc.key == nil {
				if err := os.Remove(keyPath); err != nil {
					t.Fatal(err)
				}
			}
			publish()
			got, err := os.ReadFile(configPath)
			if err != nil || !bytes.Equal(got, previous) {
				t.Fatal("incomplete update replaced the last valid pair")
			}
		})
	}
	expiredCert, expiredKey := certificateFixture(t, "expired", true)
	writeCertificateFile(t, certPath, expiredCert)
	writeCertificateFile(t, keyPath, expiredKey)
	publish()
	if got, err := os.ReadFile(configPath); err != nil || !bytes.Equal(got, previous) {
		t.Fatal("expired certificate replaced the last valid pair")
	}
	// Preserve the whole PEM chain, not only the first certificate parsed by OpenSSL.
	chain := append(append([]byte{}, secondCert...), firstCert...)
	writeCertificateFile(t, certPath, chain)
	writeCertificateFile(t, keyPath, secondKey)
	publish()
	content, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		TLS struct {
			Certificates []struct {
				CertFile string   `yaml:"certFile"`
				KeyFile  string   `yaml:"keyFile"`
				Stores   []string `yaml:"stores"`
			} `yaml:"certificates"`
		} `yaml:"tls"`
	}
	if err := yaml.Unmarshal(content, &config); err != nil || len(config.TLS.Certificates) != 1 {
		t.Fatalf("invalid TLS configuration: %v", err)
	}
	pair := config.TLS.Certificates[0]
	parsed, err := tls.X509KeyPair([]byte(pair.CertFile), []byte(pair.KeyFile))
	if err != nil || len(parsed.Certificate) != 2 || len(pair.Stores) != 1 || pair.Stores[0] != "default" {
		t.Fatal("published configuration lost the valid certificate chain, key or store")
	}
}

func TestEntrypointForwardsTerminationAndPreservesExitStatus(t *testing.T) {
	for _, termination := range []bool{false, true} {
		t.Run(map[bool]string{false: "child exit", true: "SIGTERM"}[termination], func(t *testing.T) {
			root := t.TempDir()
			child := filepath.Join(root, "proxy.sh")
			ready, stopped := filepath.Join(root, "ready"), filepath.Join(root, "stopped")
			body := "#!/bin/sh\nexit 7\n"
			if termination {
				body = "#!/bin/sh\ntrap 'touch \"" + stopped + "\"; exit 0' TERM\ntouch \"" + ready + "\"\nwhile :; do sleep 0.1; done\n"
			}
			if err := os.WriteFile(child, []byte(body), 0o700); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "sh", "../traefik/anas-entrypoint.sh")
			cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "ANAS_CONFIG_DIR=" + root,
				"ANAS_TRAEFIK_BINARY=" + child, "LEGO_CERT_NAME=example.test.crt", "LEGO_KEY_NAME=example.test.key"}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			if termination {
				deadline := time.Now().Add(3 * time.Second)
				for time.Now().Before(deadline) {
					if _, err := os.Stat(ready); err == nil {
						break
					}
					time.Sleep(20 * time.Millisecond)
				}
				if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
					t.Fatal(err)
				}
			}
			err := cmd.Wait()
			want := 7
			if termination {
				want = 143
				if _, err := os.Stat(stopped); err != nil {
					t.Fatal("SIGTERM was not forwarded to Traefik")
				}
			}
			if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != want || ctx.Err() != nil {
				t.Fatalf("entrypoint exit = %v, want %d", err, want)
			}
		})
	}
}

// Set ANAS_TRAEFIK_TEST_BINARY to an unpacked Traefik 3.7.10 binary to verify
// actual TLS handshakes. Ordinary CI remains offline and skips this integration.
func TestTraefikReloadsTLSCertificate(t *testing.T) {
	binary := os.Getenv("ANAS_TRAEFIK_TEST_BINARY")
	if binary == "" {
		t.Skip("ANAS_TRAEFIK_TEST_BINARY is not set")
	}
	root := t.TempDir()
	source, config := filepath.Join(root, "source"), filepath.Join(root, "dynamic")
	for _, dir := range []string{source, config} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	entrypoint, err := os.ReadFile("../traefik/anas-entrypoint.sh")
	if err != nil {
		t.Fatal(err)
	}
	watcher, err := os.ReadFile("../traefik/anas-cert-watch.sh")
	if err != nil {
		t.Fatal(err)
	}
	entry := filepath.Join(root, "entrypoint.sh")
	writeCertificateFile(t, entry, []byte(strings.ReplaceAll(string(entrypoint), "/certs/", source+"/")))
	writeCertificateFile(t, filepath.Join(root, "anas-cert-watch.sh"), watcher)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", entry, "--entrypoints.https.address="+address,
		"--entrypoints.https.http.tls=true", "--providers.file.directory="+config,
		"--providers.file.watch=true", "--providers.providersThrottleDuration=100ms", "--log.level=ERROR")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "ANAS_CONFIG_DIR=" + config,
		"ANAS_TRAEFIK_BINARY=" + binary, "LEGO_CERT_NAME=example.test.crt", "LEGO_KEY_NAME=example.test.key"}
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 3 * time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cmd.Process.Signal(syscall.SIGTERM)
		cmd.Wait()
	})
	peer := func() []byte {
		conn, err := tls.DialWithDialer(&net.Dialer{Timeout: time.Second}, "tcp", address,
			&tls.Config{InsecureSkipVerify: true, ServerName: "example.test"})
		if err != nil {
			return nil
		}
		defer conn.Close()
		return conn.ConnectionState().PeerCertificates[0].Raw
	}
	await := func(expected []byte) {
		t.Helper()
		block, _ := pem.Decode(expected)
		deadline := time.Now().Add(12 * time.Second)
		for time.Now().Before(deadline) {
			if bytes.Equal(peer(), block.Bytes) {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatal("Traefik did not present the updated certificate without a restart")
	}
	firstCert, firstKey := certificateFixture(t, "internal", false)
	secondCert, secondKey := certificateFixture(t, "ACME replacement", false)
	certPath, keyPath := filepath.Join(source, "example.test.crt"), filepath.Join(source, "example.test.key")
	// Start without a pair, then cover delayed initial issuance and ACME adoption.
	startupDeadline := time.Now().Add(10 * time.Second)
	for peer() == nil {
		if time.Now().After(startupDeadline) {
			t.Fatal("Traefik did not start before certificate issuance")
		}
		time.Sleep(100 * time.Millisecond)
	}
	writeCertificateFile(t, certPath, firstCert)
	writeCertificateFile(t, keyPath, firstKey)
	await(firstCert)
	writeCertificateFile(t, certPath, secondCert)
	// More than one polling interval: a half-written pair must not replace LKG.
	deadline := time.Now().Add(6 * time.Second)
	block, _ := pem.Decode(firstCert)
	for time.Now().Before(deadline) {
		if !bytes.Equal(peer(), block.Bytes) {
			t.Fatal("partial certificate update interrupted the working TLS pair")
		}
		time.Sleep(100 * time.Millisecond)
	}
	writeCertificateFile(t, keyPath, secondKey)
	await(secondCert)
}
