package main

import (
	_ "embed"
	"encoding/json"
	"strconv"
	"strings"
)

//go:embed portal-entry.js
var portalEntryScript string

func portalEntryHTML(destination string) string {
	return portalSigninHTML(destination, true)
}

func portalSigninHTML(destination string, redirect bool) string {
	encoded, _ := json.Marshal(destination)
	script := strings.ReplaceAll(portalEntryScript, "__ANAS_PORTAL_URL__", string(encoded))
	script = strings.ReplaceAll(script, "__ANAS_PORTAL_REDIRECT__", strconv.FormatBool(redirect))
	return "<script>" + script + "</script>"
}
