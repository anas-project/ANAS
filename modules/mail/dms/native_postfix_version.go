package dms

import (
	"context"
	"os/exec"
	"time"
)

// This exact non-routing warning was observed in the original owned DMS
// version receipt. Other diagnostics require review, never a best-effort parse.
const nativePostconfVersionWarning = "postconf: warning: /etc/postfix/main.cf: unused parameter: rspamd_milter=inet:localhost:11332\n"
const nativePostconfAbsoluteVersionWarning = "/usr/sbin/" + nativePostconfVersionWarning

type nativeVersionCapture struct{ body []byte }

func (b *nativeVersionCapture) Write(p []byte) (int, error) {
	if len(b.body)+len(p) > 4096 {
		return 0, ErrNativeAdmission
	}
	b.body = append(b.body, p...)
	return len(p), nil
}
func nativeVersionFromOutput(stdout, stderr []byte, runError error) (string, error) {
	if runError != nil || string(stdout) != nativePostfixGrammarVersion+"\n" ||
		len(stderr) != 0 && string(stderr) != nativePostconfVersionWarning && string(stderr) != nativePostconfAbsoluteVersionWarning {
		return "", ErrNativeAdmission
	}
	return nativePostfixGrammarVersion, nil
}
func nativeReadPostfixVersion(ctx context.Context) (string, error) {
	work, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var stdout, stderr nativeVersionCapture
	cmd := exec.CommandContext(work, "/usr/sbin/postconf", "-h", "mail_version")
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	defer clear(stdout.body)
	defer clear(stderr.body)
	return nativeVersionFromOutput(stdout.body, stderr.body, err)
}
