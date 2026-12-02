package dms

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
)

var nativeCheckParameters = []string{"header_checks", "body_checks", "mime_header_checks", "nested_header_checks", "milter_header_checks"}

// These maps are inspected as complete bounded local files, not by testing one
// chosen message. Conditional BCC/REDIRECT/FILTER would invalidate isolation of
// every retained unknown, even when a different message passed the queue read.
func nativeCheckRule(line string) (string, error) {
	if strings.HasPrefix(line, "!") {
		line = line[1:]
	}
	if len(line) < 3 || line[0] != '/' {
		return "", ErrNativeAdmission
	}
	escaped := false
	end := -1
	for i := 1; i < len(line); i++ {
		if escaped {
			escaped = false
			continue
		}
		if line[i] == '\\' {
			escaped = true
			continue
		}
		if line[i] == '/' {
			end = i
			break
		}
	}
	if end < 1 {
		return "", ErrNativeAdmission
	}
	tail := line[end+1:]
	at := 0
	for at < len(tail) && tail[at] != ' ' && tail[at] != '\t' {
		if tail[at] < 'A' || tail[at] > 'Z' && tail[at] < 'a' || tail[at] > 'z' {
			return "", ErrNativeAdmission
		}
		at++
	}
	return strings.TrimSpace(tail[at:]), nil
}
func nativeCheckMap(raw []byte) error {
	if len(raw) > 1<<20 || strings.ContainsAny(string(raw), "\x00\r") {
		return ErrNativeAdmission
	}
	depth := 0
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		// Folded/continued map results and dynamic includes are deliberately not
		// promoted: their complete action grammar has not been demonstrated here.
		if line[0] == ' ' || line[0] == '\t' {
			return ErrNativeAdmission
		}
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "if ") {
			rest, err := nativeCheckRule(strings.TrimSpace(line[3:]))
			if err != nil || rest != "" || depth >= 16 {
				return ErrNativeAdmission
			}
			depth++
			continue
		}
		if line == "endif" {
			if depth == 0 {
				return ErrNativeAdmission
			}
			depth--
			continue
		}
		action, err := nativeCheckRule(line)
		if err != nil {
			return err
		}
		words := strings.Fields(action)
		if len(words) == 0 {
			return ErrNativeAdmission
		}
		switch words[0] {
		case "DUNNO", "OK", "REJECT", "DEFER_IF_PERMIT", "DEFER_IF_REJECT", "WARN", "INFO", "IGNORE", "STRIP", "PREPEND", "REPLACE", "HOLD", "DISCARD":
		default:
			return ErrNativeAdmission
		}
	}
	if depth != 0 {
		return ErrNativeAdmission
	}
	return nil
}
func nativeCheckPaths(value string) ([]string, error) {
	// The standard MIME/nested checks inherit header_checks. All global and
	// per-service header_checks alternatives are included in this same audit.
	if value == "$header_checks" || value == "${header_checks}" {
		return []string{}, nil
	}
	out := []string{}
	for _, part := range strings.Fields(strings.ReplaceAll(value, ",", " ")) {
		kind, path, ok := strings.Cut(part, ":")
		if !ok || kind != "regexp" && kind != "pcre" || !filepath.IsAbs(path) || filepath.Clean(path) != path || !strings.HasPrefix(path, "/etc/postfix/") || strings.ContainsAny(path, "{}$\x00\r\n") {
			return nil, ErrNativeAdmission
		}
		out = append(out, path)
	}
	if len(out) > 32 {
		return nil, ErrNativeAdmission
	}
	return out, nil
}
func nativeRoutingCheckFiles(ctx context.Context, run nativeCommand, overrides map[string]string) ([]string, error) {
	raw, err := run(ctx, "/usr/sbin/postconf", append([]string{"-x"}, nativeCheckParameters...)...)
	values, parseErr := nativeParameterMap(raw)
	if err != nil || parseErr != nil || len(values) != len(nativeCheckParameters) {
		return nil, ErrNativeAdmission
	}
	for _, name := range nativeCheckParameters {
		if _, ok := values[name]; !ok {
			return nil, ErrNativeAdmission
		}
	}
	unexpanded, err := run(ctx, "/usr/sbin/postconf", nativeCheckParameters...)
	if err != nil {
		return nil, ErrNativeAdmission
	}
	rawValues, err := nativeParameterMap(unexpanded)
	if err != nil || len(rawValues) != len(nativeCheckParameters) {
		return nil, ErrNativeAdmission
	}
	for _, name := range nativeCheckParameters {
		value, ok := rawValues[name]
		if !ok {
			return nil, ErrNativeAdmission
		}
		if strings.Contains(value, "$") && value != "$header_checks" && value != "${header_checks}" {
			return nil, ErrNativeAdmission
		}
		if !strings.Contains(value, "$") && value != values[name] {
			return nil, ErrNativeAdmission
		}
	}

	for key, value := range overrides {
		i := strings.LastIndexByte(key, '/')
		if i < 1 {
			return nil, ErrNativeAdmission
		}
		if !slices.Contains(nativeCheckParameters, key[i+1:]) {
			continue
		}
		// This is the existing isolated cloud intake route. Ordinary smtpd is
		// independently pinned to cleanup, never to this private cleanup service.
		if key == "anas_intake_cleanup/unix/header_checks" && value == "$anas_intake_header_checks" {
			continue
		}
		values[key] = value
	}
	unique := map[string]bool{}
	for _, value := range values {
		paths, err := nativeCheckPaths(value)
		if err != nil {
			return nil, err
		}
		for _, path := range paths {
			unique[path] = true
		}
	}
	paths := make([]string, 0, len(unique))
	for path := range unique {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	for _, path := range paths {
		raw, _, err := nativeProtectedFile(path, 1<<20)
		if err != nil {
			return nil, err
		}
		err = nativeCheckMap(raw)
		clear(raw)
		if err != nil {
			return nil, err
		}
	}
	return paths, nil
}
