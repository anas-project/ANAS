package httpapi

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// writeProblem literals are the console's user-facing error vocabulary. The
// frontend holds its own table per interface language (CONSOLE-R-128,
// CONSOLEUX-R-044) and falls back to the bare enum when a code is missing, so a
// new route can silently ship an untranslated English identifier into a P0
// confirmation flow. This gate keeps the two sides in step instead of relying
// on that fallback.
func TestProblemCodesHaveConsoleMessagesInEveryLanguage(t *testing.T) {
	emitted := emittedProblemCodes(t)
	if len(emitted) < 50 {
		t.Fatalf("scanned %d problem codes, want the full handler vocabulary", len(emitted))
	}
	tables := consoleProblemMessageTables(t)
	for _, language := range consoleLanguages {
		table := tables[language]
		if len(table) == 0 {
			t.Fatalf("console problem message table %s is empty", language)
		}
		var missing []string
		for _, code := range emitted {
			if _, ok := table[code]; !ok {
				missing = append(missing, code)
			}
		}
		if len(missing) != 0 {
			t.Fatalf("web/src/api/problems.ts has no %s message for: %s", language, strings.Join(missing, ", "))
		}
	}
}

// The console's interface languages, matching web/src/i18n/locales.ts.
var consoleLanguages = []string{"zh-CN", "zh-TW", "en", "ja", "ko", "fr", "de", "es"}

var problemCodeLiteral = regexp.MustCompile(`writeProblem\((?:[^,]+,){2}\s*"([a-z][a-z0-9_]*)"`)

func emittedProblemCodes(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(packageDirectory(t))
	if err != nil {
		t.Fatal(err)
	}
	unique := map[string]struct{}{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(packageDirectory(t), name))
		if err != nil {
			t.Fatal(err)
		}
		for _, match := range problemCodeLiteral.FindAllStringSubmatch(string(body), -1) {
			unique[match[1]] = struct{}{}
		}
	}
	codes := make([]string, 0, len(unique))
	for code := range unique {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	return codes
}

var consoleMessageEntry = regexp.MustCompile(`(?m)^[ \t]+([a-z][a-z0-9_]*):\s*"`)

// consoleProblemMessageTables reads the per-language objects without a Node
// toolchain so the gate runs in the same `go test ./...` pass as the routes it
// guards. The simplified-Chinese source block is `const zhCN = {...}`; every
// other language is a `  <key>: {...},` entry of problemMessages.
func consoleProblemMessageTables(t *testing.T) map[string]map[string]struct{} {
	t.Helper()
	body, err := os.ReadFile(filepath.Clean(filepath.Join(packageDirectory(t), "..", "..", "..", "web", "src", "api", "problems.ts")))
	if err != nil {
		t.Fatal(err)
	}
	source := string(body)
	collect := func(section string) map[string]struct{} {
		codes := map[string]struct{}{}
		for _, match := range consoleMessageEntry.FindAllStringSubmatch(section, -1) {
			codes[match[1]] = struct{}{}
		}
		return codes
	}
	section := func(open, close string) string {
		start := strings.Index(source, open)
		if start < 0 {
			t.Fatalf("problems.ts does not declare %q", strings.TrimSpace(open))
		}
		end := strings.Index(source[start:], close)
		if end < 0 {
			t.Fatalf("problems.ts table %q is not closed", strings.TrimSpace(open))
		}
		return source[start : start+end]
	}
	tables := map[string]map[string]struct{}{"zh-CN": collect(section("\nconst zhCN = {", "\n}\n"))}
	for _, language := range consoleLanguages[1:] {
		key := language
		if strings.Contains(language, "-") {
			key = `"` + language + `"`
		}
		tables[language] = collect(section("\n  "+key+": {", "\n  },"))
	}
	return tables
}

func packageDirectory(t *testing.T) string {
	t.Helper()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("locate package source directory")
	}
	return filepath.Dir(source)
}
