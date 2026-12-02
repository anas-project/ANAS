package dms

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
)

// nativeDirectMasterEntries normalizes only the eight master.cf fields. The
// argument tail stays intact, including whitespace protected by Postfix braces.
func nativeDirectMasterEntries(raw string) (map[string]string, error) {
	if raw == "" || len(raw) > 1<<20 || strings.ContainsAny(raw, "\x00\r") {
		return nil, ErrNativeAdmission
	}
	out := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		rest := strings.TrimSpace(line)
		fields := make([]string, 0, 8)
		for range 8 {
			if rest == "" {
				return nil, ErrNativeAdmission
			}
			end := strings.IndexAny(rest, " \t")
			if end < 0 {
				fields = append(fields, rest)
				rest = ""
			} else {
				fields = append(fields, rest[:end])
				rest = strings.TrimSpace(rest[end:])
			}
		}
		key := fields[0] + "/" + fields[1]
		if _, duplicate := out[key]; duplicate {
			return nil, ErrNativeAdmission
		}
		value := strings.Join(fields, " ")
		if rest != "" {
			value += " " + rest
		}
		out[key] = value
	}
	return out, nil
}

// Only the normal, stopped-Postfix installer calls this. Readers cannot repair
// configuration. The conversion is limited to the managed DMS 16 postscreen
// frontend and its original smtpd/pass worker; every other service is retained.
func nativePrepareDirectSMTP(ctx context.Context, c *NativeInboundConfig, raw string, run nativeCommand) (string, error) {
	if c == nil || c.ReceivingMode != "direct" {
		return raw, nil
	}
	if c.Validate() != nil {
		return "", ErrNativeAdmission
	}
	services, err := nativeServiceSet(raw)
	entries, parseErr := nativeDirectMasterEntries(raw)
	if err != nil || parseErr != nil {
		return "", ErrNativeAdmission
	}
	const frontend = "smtp inet n - n - 1 postscreen"
	hasPostscreen := false
	for service, value := range entries {
		if filepath.Base(strings.Fields(value)[7]) != "postscreen" {
			continue
		}
		// Check every entry before the idempotent return, using the same
		// executable basename rule as nativeServiceSet. Only the original
		// managed frontend is a supported stopped-state conversion input.
		if service != "smtp/inet" || value != frontend {
			return "", ErrNativeAdmission
		}
		hasPostscreen = true
	}
	if slices.Equal(services, c.SMTPDServices) {
		if hasPostscreen {
			return "", ErrNativeAdmission
		}
		// An already-direct, complete declared set needs no master.cf mutation.
		return raw, nil
	}
	if slices.Contains(c.SMTPDServices, "smtpd/pass") {
		return "", ErrNativeAdmission
	}
	previous := slices.Clone(c.SMTPDServices)
	for i, service := range previous {
		if service == "smtp/inet" {
			previous[i] = "smtpd/pass"
		}
	}
	slices.Sort(previous)
	if !slices.Equal(services, previous) {
		return "", ErrNativeAdmission
	}
	const worker = "smtpd pass - - n - - smtpd"
	pass, ok := entries["smtpd/pass"]
	if entries["smtp/inet"] != frontend || !ok || pass != worker && !strings.HasPrefix(pass, worker+" ") {
		return "", ErrNativeAdmission
	}
	// The exact frontend above has no per-service override. Require the literal
	// global dispatch target, rather than resolving a variable to a lucky value.
	target, err := run(ctx, "/usr/sbin/postconf", "-h", "smtpd_service_name")
	if err != nil || strings.TrimSpace(target) != "smtpd" {
		return "", ErrNativeAdmission
	}
	direct := "smtp inet n - n - - smtpd" + strings.TrimPrefix(pass, worker)
	if _, err := run(ctx, "/usr/sbin/postconf", "-M", "smtp/inet="+direct); err != nil {
		return "", ErrNativeAdmission
	}
	if _, err := run(ctx, "/usr/sbin/postconf", "-MX", "smtpd/pass"); err != nil {
		return "", ErrNativeAdmission
	}
	after, err := run(ctx, "/usr/sbin/postconf", "-M")
	actual, parseErr := nativeDirectMasterEntries(after)
	current, setErr := nativeServiceSet(after)
	delete(entries, "smtpd/pass")
	entries["smtp/inet"] = direct
	if err != nil || parseErr != nil || setErr != nil || !slices.Equal(current, c.SMTPDServices) || len(actual) != len(entries) {
		return "", ErrNativeAdmission
	}
	for service, expected := range entries {
		if actual[service] != expected {
			return "", ErrNativeAdmission
		}
	}
	return after, nil
}
