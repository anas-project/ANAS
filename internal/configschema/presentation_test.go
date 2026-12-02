package configschema

// REQUIREMENTS: CONSOLEUX-R-030 CONSOLEUX-R-031

import (
	"strings"
	"testing"
)

func TestPresentationFileRejectsUnknownKeysAndVocabulary(t *testing.T) {
	for name, body := range map[string]string{
		"unknown field":      "parameters:\n  a:\n    lable: {en: A}\n",
		"unknown top level":  "params: {}\n",
		"bad group":          "parameters:\n  a:\n    group: misc\n",
		"bad format":         "parameters:\n  a:\n    format: color\n",
		"units without size": "parameters:\n  a:\n    format: list\n    units: [M]\n",
		"bad unit":           "parameters:\n  a:\n    format: size\n    units: [P]\n",
		"bad language":       "parameters:\n  a:\n    label: {it: A}\n",
		"empty text":         "parameters:\n  a:\n    help: {en: \" \"}\n",
		"undeclared":         "parameters:\n  b:\n    group: other\n",
	} {
		file, err := ParsePresentationFile([]byte(body))
		if err == nil {
			err = ValidatePresentationFile(file, []string{"a"})
		}
		if err == nil {
			t.Errorf("%s: accepted %q", name, body)
		}
	}
	file, err := ParsePresentationFile([]byte("parameters:\n  a:\n    group: resources\n    format: duration\n    units: [seconds, minutes]\n    advanced: true\n    label: {zh-CN: 间隔, en: Interval}\n"))
	if err != nil || ValidatePresentationFile(file, []string{"a"}) != nil {
		t.Fatalf("valid file rejected: %v", err)
	}
}

func TestPresentationTextFallsBackLikeTheCatalog(t *testing.T) {
	text := map[string]string{"zh-CN": "简体", "en": "English", "ja": "日本語"}
	for language, want := range map[string]string{"ja": "日本語", "zh-TW": "简体", "fr": "English", "en": "English"} {
		if got := Text(text, language); got != want {
			t.Errorf("Text(%s) = %q, want %q", language, got, want)
		}
	}
	missing := Presentation{Label: text, Help: text}.MissingLanguages()
	if strings.Join(missing, ",") != "zh-TW,ko,fr,de,es" {
		t.Fatalf("missing = %v", missing)
	}
	if (Presentation{}).GroupOrDefault() != "other" {
		t.Fatal("undeclared group must fall into other")
	}
}
