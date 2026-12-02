// Isolated genuine-history compatibility adapter; production and SQL are unchanged.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/anas-project/ANAS/modules/mail/cloudrelay"
	"github.com/anas-project/ANAS/modules/mail/dms"
	"github.com/anas-project/ANAS/modules/mail/identity"
	"github.com/anas-project/ANAS/modules/mail/ingress"
	"github.com/anas-project/ANAS/modules/mail/store"
	"github.com/jackc/pgx/v5"
	"golang.org/x/sys/unix"
)

// The shared protocol implementation is copied into each independently built
// schema37/schema39 test package. It is not a production package or fixture grant.
const nhRoot = "/native-history"
const nhPrivate = nhRoot + "/private"
const nhInputPath = nhPrivate + "/input.json"
const nhPurpose = "genuine37-routes-to39-local-native-direct"
const nhPrimary = "10000000-0000-4000-8000-000000000001"
const nhAdditional = "10000000-0000-4000-8000-000000000002"

var nhUUID = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)
var nhHash = regexp.MustCompile(`^[a-f0-9]{64}$`)
var nhRunID = regexp.MustCompile(`^[a-f0-9]{32}$`)
var nhSQLName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

type nhRef struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}
type nhFile struct {
	Role   string `json:"role"`
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}
type nhBuild struct {
	Source   nhRef `json:"source_manifest"`
	Selected nhRef `json:"selected_manifest"`
	ELF      nhRef `json:"elf"`
}
type nhInput struct {
	Schema     string   `json:"schema"`
	Purpose    string   `json:"purpose"`
	RunID      string   `json:"run_id"`
	ScopeID    string   `json:"scope_id"`
	VMID       string   `json:"vm_id"`
	GuestRoot  string   `json:"guest_case_root"`
	Deadline   float64  `json:"hard_deadline_unix"`
	Owner      string   `json:"owner_anchor"`
	PrefixID   string   `json:"prefix_source_id"`
	VPSID      string   `json:"vps_source_id"`
	Foundation nhRef    `json:"foundation"`
	Old        nhBuild  `json:"old_build"`
	Current    nhBuild  `json:"current_build"`
	Files      []nhFile `json:"files"`
}
type nhDatabase struct {
	Database      string    `json:"database"`
	Role          string    `json:"role"`
	DatabaseOID   int64     `json:"database_oid"`
	RoleOID       int64     `json:"role_oid"`
	Started       time.Time `json:"postmaster_started_at"`
	SystemID      string    `json:"system_identifier"`
	Owner         string    `json:"database_owner"`
	Fresh         bool      `json:"fresh_empty"`
	Nonprivileged bool      `json:"model_role_nonprivileged"`
}
type nhContainer struct {
	ID      string    `json:"id"`
	Image   string    `json:"image"`
	Created time.Time `json:"created"`
	Started time.Time `json:"started_at"`
}
type nhMount struct {
	Source string `json:"source"`
	Target string `json:"target"`
	RW     bool   `json:"rw"`
}
type nhFoundation struct {
	Schema     string                 `json:"schema"`
	Purpose    string                 `json:"purpose"`
	RunID      string                 `json:"run_id"`
	PlanSHA    string                 `json:"plan_sha256"`
	Database   nhDatabase             `json:"database"`
	Containers map[string]nhContainer `json:"containers"`
	Mounts     []nhMount              `json:"mounts"`
	Inventory  nhRef                  `json:"fresh_inventory_ref"`
	Commands   nhRef                  `json:"command_ledger_ref"`
	Files      []nhFile               `json:"files"`
}
type nhFoundationPlan struct {
	Schema  string `json:"schema"`
	Purpose string `json:"purpose"`
	RunID   string `json:"run_id"`
	Scope   struct {
		ID        string `json:"id"`
		VMID      string `json:"vm_id"`
		GuestRoot string `json:"guest_root"`
	} `json:"scope"`
	CaseRoot      string `json:"case_root"`
	FixtureParent string `json:"fixture_parent"`
	SourceRoot    string `json:"source_root"`
	Docker        struct {
		Path     string `json:"path"`
		SHA256   string `json:"sha256"`
		DataRoot string `json:"data_root"`
	} `json:"docker"`
	Artifacts []nhFile `json:"artifacts"`
	History   struct {
		Owner  string `json:"owner_anchor"`
		Prefix string `json:"prefix_source_id"`
		VPS    string `json:"vps_source_id"`
	} `json:"history"`
	Design   nhRef   `json:"design_ref"`
	Deadline float64 `json:"hard_deadline_unix"`
}
type nhObservedDatabase struct {
	Database    string    `json:"database"`
	Role        string    `json:"role"`
	Owner       string    `json:"owner"`
	DatabaseOID int64     `json:"database_oid"`
	RoleOID     int64     `json:"role_oid"`
	Started     time.Time `json:"postmaster_started_at"`
	Checked     time.Time `json:"checked_at"`
}
type nhNativeConfig struct{ DMS, Dovecot, Sender, Roundcube, CAFile, CertFile, KeyFile, RoundcubeDSN string }
type nhSource struct {
	Name    string
	Path    string
	Config  cloudrelay.RuntimeConfig
	Runtime ingress.RuntimeSource
}
type nhHistory struct {
	Input      nhInput
	InputSHA   string
	Foundation nhFoundation
	Native     nhNativeConfig
	Sources    []nhSource
	ELF        nhRef
	Started    time.Time
	Deadline   time.Time
	ObservedDB nhObservedDatabase
}

var nhPaths = map[string]string{
	"store_config": "/input/roundcube-store.json", "native_config": "/input/roundcube-native.json", "dms_config": "/input/dms.json", "dms_native_config": "/input/native.json", "dms_certificate": "/input/cert.pem", "dms_key": "/input/key.pem",
	"prefix_runtime": nhPrivate + "/prefix-runtime.json", "vps_runtime": nhPrivate + "/vps-runtime.json", "source_certificate": nhPrivate + "/source-tls/cert.pem", "source_key": nhPrivate + "/source-tls/key.pem", "notify_certificate": nhPrivate + "/notify-tls/cert.pem", "notify_key": nhPrivate + "/notify-tls/key.pem",
}

func nhAssert(t *testing.T, ok bool, reason string) {
	t.Helper()
	if !ok {
		t.Fatal("native historical fixture: " + reason)
	}
}
func nhDigest(raw []byte) string { h := sha256.Sum256(raw); return hex.EncodeToString(h[:]) }
func nhPrivateRead(path string, limit int64, mode os.FileMode) ([]byte, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return nil, errors.New("noncanonical private path")
	}
	// Check every directory component. An alias symlink is not an owned input.
	for dir := filepath.Dir(path); dir != "/"; dir = filepath.Dir(dir) {
		st, e := os.Lstat(dir)
		if e != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
			return nil, errors.New("private ancestor unavailable")
		}
	}
	fd, e := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if e != nil {
		return nil, e
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, e
	}
	native, ok := st.Sys().(*syscall.Stat_t)
	if !ok || !st.Mode().IsRegular() || st.Mode().Perm() != mode || native.Nlink != 1 || int(native.Uid) != os.Geteuid() || st.Size() < 1 || st.Size() > limit {
		return nil, errors.New("private file metadata mismatch")
	}
	raw, e := io.ReadAll(io.LimitReader(f, limit+1))
	if e != nil || int64(len(raw)) != st.Size() {
		return nil, errors.New("private file read incomplete")
	}
	after, e := f.Stat()
	if e != nil || !os.SameFile(st, after) || after.Size() != st.Size() || after.ModTime() != st.ModTime() {
		return nil, errors.New("private file changed")
	}
	return raw, nil
}
func nhValidateRef(r nhRef, limit int64, executable bool) ([]byte, error) {
	mode := os.FileMode(0600)
	if executable {
		mode = 0700
	}
	if !nhHash.MatchString(r.SHA256) || r.Bytes < 1 || r.Bytes > limit {
		return nil, errors.New("reference invalid")
	}
	raw, e := nhPrivateRead(r.Path, limit, mode)
	if e != nil {
		return nil, e
	}
	if int64(len(raw)) != r.Bytes || nhDigest(raw) != r.SHA256 {
		return nil, errors.New("reference byte mismatch")
	}
	if executable && (len(raw) < 20 || !bytes.Equal(raw[:6], []byte{0x7f, 'E', 'L', 'F', 2, 1}) || binary.LittleEndian.Uint16(raw[18:20]) != 62) {
		return nil, errors.New("ELF identity mismatch")
	}
	return raw, nil
}
func nhJSONNoDuplicates(d *json.Decoder) error {
	tok, e := d.Token()
	if e != nil {
		return e
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for d.More() {
			tok, e = d.Token()
			if e != nil {
				return e
			}
			key, ok := tok.(string)
			if !ok || seen[key] {
				return errors.New("duplicate JSON key")
			}
			seen[key] = true
			if e = nhJSONNoDuplicates(d); e != nil {
				return e
			}
		}
		tok, e = d.Token()
		if e != nil || tok != json.Delim('}') {
			return errors.New("JSON object not closed")
		}
	case '[':
		for d.More() {
			if e = nhJSONNoDuplicates(d); e != nil {
				return e
			}
		}
		tok, e = d.Token()
		if e != nil || tok != json.Delim(']') {
			return errors.New("JSON array not closed")
		}
	default:
		return errors.New("unexpected JSON delimiter")
	}
	return nil
}
func nhRequired(raw []byte, typ reflect.Type) error {
	if typ == reflect.TypeOf(time.Time{}) {
		if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
			return errors.New("null time")
		}
		return nil
	}
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return errors.New("null required value")
	}
	switch typ.Kind() {
	case reflect.Struct:
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil {
			return errors.New("object required")
		}
		if len(fields) != typ.NumField() {
			return errors.New("exact keys required")
		}
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			name := strings.Split(f.Tag.Get("json"), ",")[0]
			if name == "" {
				name = f.Name
			}
			v, ok := fields[name]
			if !ok {
				return errors.New("required key absent")
			}
			if e := nhRequired(v, f.Type); e != nil {
				return e
			}
		}
	case reflect.Slice:
		var items []json.RawMessage
		if json.Unmarshal(raw, &items) != nil || items == nil {
			return errors.New("array required")
		}
		for _, v := range items {
			if e := nhRequired(v, typ.Elem()); e != nil {
				return e
			}
		}
	case reflect.Map:
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil || fields == nil {
			return errors.New("map required")
		}
		for _, v := range fields {
			if e := nhRequired(v, typ.Elem()); e != nil {
				return e
			}
		}
	}
	return nil
}
func nhDecode(raw []byte, v any, required bool) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if e := nhJSONNoDuplicates(d); e != nil {
		return e
	}
	if _, e := d.Token(); e != io.EOF {
		return errors.New("trailing JSON")
	}
	if required {
		if e := nhRequired(raw, reflect.TypeOf(v).Elem()); e != nil {
			return e
		}
	}
	d = json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		return e
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errors.New("trailing JSON")
	}
	return nil
}
func nhWrite(path string, v any) (nhRef, error) {
	var empty nhRef
	raw, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return empty, e
	}
	raw = append(raw, '\n')
	if len(raw) > 8<<20 {
		return empty, errors.New("evidence limit")
	}
	info, e := os.Lstat(filepath.Dir(path))
	if e != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
		return empty, errors.New("private evidence directory unavailable")
	}
	fd, e := unix.Open(path, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if e != nil {
		return empty, e
	}
	f := os.NewFile(uintptr(fd), path)
	if _, e = f.Write(raw); e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		return empty, e
	}
	dir, e := os.Open(filepath.Dir(path))
	if e != nil {
		return empty, e
	}
	e = dir.Sync()
	closeErr = dir.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		return empty, e
	}
	return nhRef{path, nhDigest(raw), int64(len(raw))}, nil
}
func nhStartTicks(pid int) (string, error) {
	raw, e := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if e != nil {
		return "", e
	}
	end := bytes.LastIndexByte(raw, ')')
	if end < 1 {
		return "", errors.New("process identity unavailable")
	}
	fields := strings.Fields(string(raw[end+1:]))
	if len(fields) < 20 {
		return "", errors.New("process identity incomplete")
	}
	if _, e = strconv.ParseUint(fields[19], 10, 64); e != nil {
		return "", e
	}
	return fields[19], nil
}
func nhLoad(t *testing.T, phase string, budget time.Duration) *nhHistory {
	t.Helper()
	nhAssert(t, os.Getenv("MAIL_NATIVE_HISTORY_TEST") == "1" && os.Getenv("MAIL_NATIVE_HISTORY_INPUT") == nhInputPath, "explicit immutable history input required")
	flags := map[string]string{"MAIL_STORE_TEST_CONFIG": "/input/roundcube-store.json", "MAIL_ROUNDCUBE_NATIVE_CONFIG": "/input/roundcube-native.json", "MAIL_NATIVE_VPS_TEST": "1", "MAIL_NATIVE_VPS_FORWARD_TEST": "0", "MAIL_NATIVE_VPS_OFFLINE_TEST": "0", "MAIL_NATIVE_VPS_GUARD_TEST": "0", "MAIL_NATIVE_RESEND_PUBLIC": "0", "MAIL_NATIVE_TEST_HLONG_DOMAIN": "0"}
	for name, want := range flags {
		nhAssert(t, os.Getenv(name) == want, "fixed selected native mode mismatch")
	}
	for _, name := range []string{"MAIL_NATIVE_VPS_CROSSHOST_CONFIG", "MAIL_NATIVE_VPS_PUBLIC_CONFIG", "MAIL_NATIVE_WORKER_CONFIG", "MAIL_NATIVE_RESEND_NONCE", "MAIL_NATIVE_RESEND_KIND"} {
		nhAssert(t, os.Getenv(name) == "", "unselected external native mode present")
	}
	selector := map[string]string{"old37": "^TestPrepareNativeHistoricalRoutes37$", "migrate39": "^TestMigrateNativeHistoricalRoutes39$", "pre-native39": "^TestCheckNativeHistoricalFixture39$", "native39": "^TestRoundcubeNativeMailProtocol$"}[phase]
	nhAssert(t, selector != "" && flag.Lookup("test.run").Value.String() == selector, "exact isolated selector required")
	processBudget, e := time.ParseDuration(flag.Lookup("test.timeout").Value.String())
	nhAssert(t, e == nil && processBudget == budget && flag.Lookup("test.count").Value.String() == "1", "original exact Go timeout and single execution required")
	raw, e := nhPrivateRead(nhInputPath, 1<<20, 0600)
	nhAssert(t, e == nil, "input unavailable")
	var in nhInput
	nhAssert(t, nhDecode(raw, &in, true) == nil, "input wire rejected")
	nhAssert(t, in.Schema == "anas.mail-native-history-input/v1" && in.Purpose == nhPurpose && nhRunID.MatchString(in.RunID) && nhUUID.MatchString(in.Owner) && nhUUID.MatchString(in.PrefixID) && nhUUID.MatchString(in.VPSID) && in.PrefixID != in.VPSID, "input identity rejected")
	nhAssert(t, in.ScopeID != "" && !strings.ContainsAny(in.ScopeID, "/\\\x00\r\n") && in.VMID != "" && filepath.IsAbs(in.GuestRoot) && filepath.Clean(in.GuestRoot) == in.GuestRoot && strings.HasSuffix(in.GuestRoot, "/native-history/r1"), "scope path rejected")
	started := time.Now().UTC()
	nhAssert(t, in.Deadline-(float64(started.Unix())+float64(started.Nanosecond())/float64(time.Second)) > (budget+30*time.Second).Seconds(), "full phase and terminal reserve unavailable")
	h := &nhHistory{Input: in, InputSHA: nhDigest(raw), Started: started, Deadline: started.Add(budget)}
	nhAssert(t, in.Foundation.Path == nhPrivate+"/foundation-proof.json", "foundation path rejected")
	raw, e = nhValidateRef(in.Foundation, 1<<20, false)
	nhAssert(t, e == nil && nhDecode(raw, &h.Foundation, true) == nil, "actual foundation proof unavailable")
	f := h.Foundation
	nhAssert(t, f.Schema == "anas.mail-native-history-foundation-proof/v1" && f.Purpose == nhPurpose && f.RunID == in.RunID && nhHash.MatchString(f.PlanSHA), "foundation scope mismatch")
	planRaw, e := nhPrivateRead(nhPrivate+"/foundation-plan.json", 1<<20, 0600)
	nhAssert(t, e == nil && nhDigest(planRaw) == f.PlanSHA, "original foundation plan not bound")
	var plan nhFoundationPlan
	nhAssert(t, nhDecode(planRaw, &plan, true) == nil, "foundation plan exact wire invalid")
	nhAssert(t, plan.Schema == "anas.mail-native-history-foundation-plan/v1" && plan.Purpose == nhPurpose && plan.RunID == in.RunID && plan.CaseRoot == in.GuestRoot && plan.Deadline == in.Deadline, "foundation plan identity differs")
	scopeRoot := "/var/lib/anas-mail-go-test-" + in.ScopeID
	nhAssert(t, regexp.MustCompile(`^[a-f0-9]{12}$`).MatchString(in.ScopeID) && in.VMID == "anas-mail-lab-"+in.ScopeID && in.GuestRoot == scopeRoot+"/native-history/r1" && plan.Scope.ID == in.ScopeID && plan.Scope.VMID == in.VMID && plan.Scope.GuestRoot == scopeRoot && plan.FixtureParent == in.GuestRoot+"/anas-mail-runtime-test-"+in.ScopeID, "foundation owned scope differs")
	nhAssert(t, plan.History.Owner == in.Owner && plan.History.Prefix == in.PrefixID && plan.History.VPS == in.VPSID, "foundation personnel/source plan differs")
	nhAssert(t, filepath.IsAbs(plan.SourceRoot) && filepath.Clean(plan.SourceRoot) == plan.SourceRoot && strings.HasPrefix(plan.SourceRoot, scopeRoot+"/") && !strings.HasPrefix(plan.SourceRoot+"/", in.GuestRoot+"/") && len(plan.Artifacts) > 0 && plan.Design.Bytes > 0 && nhHash.MatchString(plan.Design.SHA256), "foundation source/design provenance missing")

	nhAssert(t, len(f.Containers) == 3, "exact container set required")
	for _, name := range []string{"dms", "postgres", "roundcube"} {
		v, ok := f.Containers[name]
		nhAssert(t, ok && nhHash.MatchString(v.ID) && strings.HasPrefix(v.Image, "sha256:") && nhHash.MatchString(strings.TrimPrefix(v.Image, "sha256:")) && !v.Created.IsZero() && !v.Started.Before(v.Created), "actual container birth missing")
	}
	expectedMounts := []nhMount{{in.GuestRoot + "/anas-mail-runtime-test-" + in.ScopeID + "/dms-fixture/input", "/input", false}, {in.GuestRoot, nhRoot, true}, {in.GuestRoot + "/anas-mail-runtime-test-" + in.ScopeID, nhRoot + "/anas-mail-runtime-test-" + in.ScopeID, false}}
	sort.Slice(expectedMounts, func(i, j int) bool { return expectedMounts[i].Target < expectedMounts[j].Target })
	sort.Slice(f.Mounts, func(i, j int) bool { return f.Mounts[i].Target < f.Mounts[j].Target })
	nhAssert(t, reflect.DeepEqual(f.Mounts, expectedMounts), "readonly input/alias or control mount differs")
	for _, ref := range []nhRef{f.Inventory, f.Commands} {
		_, e = nhValidateRef(ref, 8<<20, false)
		nhAssert(t, e == nil && strings.HasPrefix(ref.Path, nhPrivate+"/"), "foundation actual evidence reference invalid")
	}
	db := f.Database
	nhAssert(t, db.Database == "anas_mail_cold_1025" && db.Role == "anas_mail_model" && db.Owner == db.Role && db.DatabaseOID > 0 && db.RoleOID > 0 && !db.Started.IsZero() && db.Fresh && db.Nonprivileged, "fresh nonprivileged database proof missing")
	_, e = strconv.ParseUint(db.SystemID, 10, 64)
	nhAssert(t, e == nil && db.SystemID != "0", "actual bootstrap system identifier missing")
	nhAssert(t, len(in.Files) == len(nhPaths) && len(f.Files) == len(nhPaths), "exact private file set required")
	byRole := map[string]nhFile{}
	for _, ref := range in.Files {
		nhAssert(t, nhPaths[ref.Role] == ref.Path && byRole[ref.Role].Role == "", "private input role/path mismatch")
		_, e = nhValidateRef(nhRef{ref.Path, ref.SHA256, ref.Bytes}, 1<<20, false)
		nhAssert(t, e == nil, "private input bytes changed")
		byRole[ref.Role] = ref
	}
	seen := map[string]bool{}
	for _, ref := range f.Files {
		nhAssert(t, !seen[ref.Role] && byRole[ref.Role] == ref, "foundation file provenance differs")
		seen[ref.Role] = true
	}
	for name, build := range map[string]nhBuild{"old37": in.Old, "current39": in.Current} {
		nhAssert(t, build.ELF.Path == nhPrivate+"/bin/"+name+"-service.test" && build.Source.Path == nhPrivate+"/builds/"+name+"-source-manifest.json" && build.Selected.Path == nhPrivate+"/builds/"+name+"-selected-manifest.json", "immutable build path mismatch")
		for _, ref := range []nhRef{build.Source, build.Selected} {
			_, e = nhValidateRef(ref, 8<<20, false)
			nhAssert(t, e == nil, "full build input manifest unavailable")
		}
		_, e = nhValidateRef(build.ELF, 256<<20, true)
		nhAssert(t, e == nil, "frozen Linux ELF bytes unavailable")
	}
	h.ELF = in.Current.ELF
	if phase == "old37" {
		h.ELF = in.Old.ELF
	}
	exe, e := os.Executable()
	nhAssert(t, e == nil && exe == h.ELF.Path, "wrong actual executing ELF path")
	_, e = nhValidateRef(nhRef{exe, h.ELF.SHA256, h.ELF.Bytes}, 256<<20, true)
	nhAssert(t, e == nil, "actual executing ELF changed")
	raw, e = nhPrivateRead(nhPaths["native_config"], 1<<20, 0600)
	nhAssert(t, e == nil && nhDecode(raw, &h.Native, true) == nil, "native configuration invalid")
	nhAssert(t, h.Native.CAFile == "/input/cert.pem" && h.Native.CertFile == "/input/cert.pem" && h.Native.KeyFile == "/input/key.pem" && webmailKeyPattern.MatchString(h.Native.DMS) && webmailKeyPattern.MatchString(h.Native.Dovecot) && webmailKeyPattern.MatchString(h.Native.Sender) && webmailKeyPattern.MatchString(h.Native.Roundcube), "original native identity changed")
	sourceCert, e := nhPrivateRead(nhPaths["source_certificate"], 32<<10, 0600)
	nhAssert(t, e == nil, "source certificate missing")
	sourceKey, e := nhPrivateRead(nhPaths["source_key"], 32<<10, 0600)
	nhAssert(t, e == nil, "source key missing")
	notifyCert, e := nhPrivateRead(nhPaths["notify_certificate"], 32<<10, 0600)
	nhAssert(t, e == nil, "notify certificate missing")
	specs := []ingress.SourceSpec{}
	creds := map[string]ingress.SourceCredentials{}
	for i, name := range []string{"prefix", "vps"} {
		cfg, e := cloudrelay.LoadRuntimeConfig(nhPaths[name+"_runtime"])
		nhAssert(t, e == nil, "fixed runtime configuration unavailable")
		id := in.PrefixID
		mode := "draining"
		listen := "127.0.0.1:8445"
		if i == 1 {
			id = in.VPSID
			mode = "active"
			listen = "127.0.0.1:8446"
		}
		nhAssert(t, cfg.Directory == nhRoot+"/sources/"+name && cfg.SourceID == id && cfg.Generation == nhPrimary && reflect.DeepEqual(cfg.Domains, []string{"example.test"}) && cfg.CapacityBytes == 8<<20 && cfg.DeliveredDays == 7 && cfg.Listen == listen && cfg.CertificateHost == "127.0.0.1" && cfg.ForwardDomain == "" && cfg.TLSCertificate == string(sourceCert) && cfg.TLSPrivateKey == string(sourceKey), "runtime historical identity changed")
		if i == 0 {
			nhAssert(t, cfg.NotificationOrigin == "" && cfg.NotificationSecret == "" && cfg.NotificationCA == "" && cfg.SMTPListen == "" && cfg.SMTPHostname == "", "prefix unselected listener present")
		} else {
			nhAssert(t, cfg.NotificationOrigin == "https://127.0.0.1:8447" && cfg.NotificationCA == string(notifyCert) && cfg.SMTPListen == "127.0.0.1:2526" && cfg.SMTPHostname == "relay.example.test", "VPS notification/SMTP binding changed")
		}
		nhAssert(t, cloudrelay.ValidateRuntimeConfig(cfg) == nil, "runtime TLS identity invalid")
		spec := ingress.SourceSpec{ID: id, Generation: nhPrimary, Provider: "cloud-relay", Mode: mode, Origin: "https://" + listen, Domains: []string{"example.test"}, CapacityBytes: 8 << 20, DeliveredDays: 7, Notifications: i == 1, IPv4Only: false}
		specs = append(specs, spec)
		creds[id] = ingress.SourceCredentials{Reader: cfg.Reader, Control: cfg.Control, Notification: cfg.NotificationSecret}
		h.Sources = append(h.Sources, nhSource{Name: name, Path: nhPaths[name+"_runtime"], Config: cfg})
	}
	specRaw, _ := json.Marshal(specs)
	credsRaw, _ := json.Marshal(creds)
	runtimeSources, e := ingress.ParseSources(string(specRaw), string(credsRaw), []string{"example.test"})
	nhAssert(t, e == nil && ingress.ValidateCapacity(runtimeSources, 16<<20) == nil, "complete two-source production configuration rejected")
	for i := range h.Sources {
		h.Sources[i].Runtime = runtimeSources[i]
	}
	clear(sourceKey)
	clear(credsRaw)
	return h
}
func (h *nhHistory) call(t *testing.T, allocation time.Duration, label string) (context.Context, context.CancelFunc) {
	t.Helper()
	nhAssert(t, time.Until(h.Deadline) >= allocation, "full original call window unavailable: "+label)
	return context.WithTimeout(t.Context(), allocation)
}
func (h *nhHistory) openDB(t *testing.T, fresh bool) *sql.DB {
	t.Helper()
	ctx, cancel := h.call(t, 30*time.Second, "database identity")
	defer cancel()
	return h.openDBContext(t, ctx, fresh)
}
func (h *nhHistory) openDBContext(t *testing.T, ctx context.Context, fresh bool) *sql.DB {
	t.Helper()
	raw, e := nhPrivateRead(nhPaths["store_config"], 1<<20, 0600)
	nhAssert(t, e == nil, "store configuration unavailable")
	var cfg struct {
		DSN string `json:"dsn"`
	}
	nhAssert(t, nhDecode(raw, &cfg, true) == nil, "store config rejected")
	pg, e := pgx.ParseConfig(cfg.DSN)
	nhAssert(t, e == nil && pg.Database == "anas_mail_cold_1025" && pg.User == "anas_mail_model" && pg.Host == "127.0.0.1" && pg.Port == 5432 && pg.TLSConfig == nil, "exclusive fixture DB/role/endpoint required")
	db, e := sql.Open("pgx", cfg.DSN)
	nhAssert(t, e == nil, "database unavailable")
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	h.verifyDBContext(t, ctx, db, fresh)
	return db
}
func (h *nhHistory) verifyDBContext(t *testing.T, ctx context.Context, db *sql.DB, fresh bool) {
	t.Helper()
	var name, role, owner string
	var dboid, roleoid int64
	var started time.Time
	var super, createDB, createRole, replicate, bypass bool
	e := db.QueryRowContext(ctx, `SELECT current_database(),current_user,d.oid::bigint,r.oid::bigint,pg_get_userbyid(d.datdba),pg_postmaster_start_time(),r.rolsuper,r.rolcreatedb,r.rolcreaterole,r.rolreplication,r.rolbypassrls FROM pg_database d JOIN pg_roles r ON r.rolname=current_user WHERE d.datname=current_database()`).Scan(&name, &role, &dboid, &roleoid, &owner, &started, &super, &createDB, &createRole, &replicate, &bypass)
	want := h.Foundation.Database
	nhAssert(t, e == nil && name == want.Database && role == want.Role && owner == want.Owner && dboid == want.DatabaseOID && roleoid == want.RoleOID && started.Equal(want.Started) && !super && !createDB && !createRole && !replicate && !bypass, "actual PG identity/privilege drift")
	var others int
	e = db.QueryRowContext(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND backend_type='client backend' AND pid<>pg_backend_pid()`).Scan(&others)
	nhAssert(t, e == nil && others == 0, "other historical database client exists")
	h.ObservedDB = nhObservedDatabase{Database: name, Role: role, Owner: owner, DatabaseOID: dboid, RoleOID: roleoid, Started: started.UTC(), Checked: time.Now().UTC()}
	if fresh {
		var objects int
		e = db.QueryRowContext(ctx, `SELECT count(*) FROM information_schema.tables WHERE table_schema NOT IN ('information_schema','pg_catalog')`).Scan(&objects)
		nhAssert(t, e == nil && objects == 0, "old preparation requires an actually empty dedicated database")
		var mail bool
		e = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname='mail')`).Scan(&mail)
		nhAssert(t, e == nil && !mail, "mail schema already exists before old writer")
	}
}
func nhResources(owner string) []identity.MailboxResource {
	result := make([]identity.MailboxResource, 0, 2)
	for i, id := range []string{nhPrimary, nhAdditional} {
		kind := "primary"
		if i == 1 {
			kind = "additional"
		}
		address := fmt.Sprintf("native%d-%s@example.test", i, owner[:8])
		r := identity.MailboxResource{ID: id, OwnerAnchor: owner, Kind: kind, DefaultAddress: address, State: "active", Version: id, OperationID: id, OperationState: "complete", Addresses: []identity.AddressResource{{Address: address, Kind: kind, State: "active", Version: id, OperationID: id, OperationState: "complete"}}}
		if i == 0 {
			r.Addresses = append(r.Addresses, identity.AddressResource{Address: "alias-" + owner[:8] + "@example.test", Kind: "alias", State: "active", Version: id, OperationID: id, OperationState: "complete"})
		}
		result = append(result, r)
	}
	return result
}
func nhRoutes(owner, name string) []ingress.Route {
	resources := nhResources(owner)
	out := []ingress.Route{}
	for _, r := range resources {
		addresses := r.Addresses
		if name == "prefix" {
			addresses = addresses[len(addresses)-1:]
		}
		for _, a := range addresses {
			out = append(out, ingress.Route{Address: a.Address, ClaimVersion: a.Version, MailboxID: r.ID, OwnerAnchor: owner})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Address < out[j].Address })
	return out
}
func nhCheckRoutes(t *testing.T, h *nhHistory, source nhSource, routes ingress.RouteState) {
	t.Helper()
	want := nhRoutes(h.Input.Owner, source.Name)
	fp, e := ingress.RouteFingerprint(want)
	nhAssert(t, e == nil && routes.SourceID == source.Runtime.ID && routes.Generation == nhPrimary && routes.Revision == 1 && routes.Sequence == 0 && nhUUID.MatchString(routes.OperationID) && routes.Fingerprint == fp && len(routes.Bindings) == len(want), "historical routes not exact once-created state")
	got := append([]ingress.RouteBinding{}, routes.Bindings...)
	sort.Slice(got, func(i, j int) bool { return got[i].Address < got[j].Address })
	for i, b := range got {
		expected := store.IngressBinding{SourceID: source.Runtime.ID, Generation: nhPrimary, Address: want[i].Address, ClaimVersion: want[i].ClaimVersion, MailboxID: want[i].MailboxID, OwnerAnchor: want[i].OwnerAnchor, FirstSequence: 1}
		nhAssert(t, b.Route == want[i] && b.ID == expected.Key() && b.FirstSequence == 1 && b.ClosedSequence == nil, "historical binding changed")
	}
}

type nhColumn struct {
	Name       string          `json:"name"`
	Definition json.RawMessage `json:"definition"`
}
type nhTable struct {
	Columns []nhColumn        `json:"columns"`
	Rows    []json.RawMessage `json:"rows"`
}
type nhDBSnapshot struct {
	Schema      string                     `json:"schema"`
	Tables      map[string]nhTable         `json:"tables"`
	Sequences   map[string]json.RawMessage `json:"sequences"`
	Indexes     map[string]string          `json:"indexes"`
	Constraints map[string]string          `json:"constraints"`
}

func nhSnapshot(t *testing.T, h *nhHistory, db *sql.DB, before *nhDBSnapshot) nhDBSnapshot {
	t.Helper()
	ctx, cancel := h.call(t, 30*time.Second, "complete database snapshot")
	defer cancel()
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	nhAssert(t, e == nil, "readonly snapshot transaction failed")
	defer tx.Rollback()
	out := nhDBSnapshot{Schema: "anas.mail-native-history-database/v1", Tables: map[string]nhTable{}, Sequences: map[string]json.RawMessage{}, Indexes: map[string]string{}, Constraints: map[string]string{}}
	rows, e := tx.QueryContext(ctx, `SELECT table_name,column_name,to_jsonb(c)::text FROM information_schema.columns c WHERE table_schema='mail' ORDER BY table_name,ordinal_position`)
	nhAssert(t, e == nil, "complete column inventory unavailable")
	for rows.Next() {
		var table, column, definition string
		nhAssert(t, rows.Scan(&table, &column, &definition) == nil && nhSQLName.MatchString(table) && nhSQLName.MatchString(column), "column inventory invalid")
		tab := out.Tables[table]
		tab.Columns = append(tab.Columns, nhColumn{column, json.RawMessage(definition)})
		if tab.Rows == nil {
			tab.Rows = []json.RawMessage{}
		}
		out.Tables[table] = tab
	}
	nhAssert(t, rows.Err() == nil && rows.Close() == nil, "column inventory incomplete")
	names := make([]string, 0, len(out.Tables))
	for name := range out.Tables {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		tab := out.Tables[name]
		columns := tab.Columns
		if before != nil {
			if prior, ok := before.Tables[name]; ok {
				columns = prior.Columns
				present := map[string]json.RawMessage{}
				for _, col := range tab.Columns {
					present[col.Name] = col.Definition
				}
				for _, col := range columns {
					nhAssert(t, bytes.Equal(present[col.Name], col.Definition), "old column definition changed")
				}
			}
			// New tables retain their complete real rows; an empty placeholder must not
			// be confused with the migration's actual inserted legacy/gate rows.
		}

		quoted := make([]string, len(columns))
		for i, c := range columns {
			quoted[i] = `"` + c.Name + `"`
		}
		filter := ""
		if name == "schema_migration" && before != nil {
			filter = " WHERE version<=37"
		}
		query := `SELECT to_jsonb(q)::text FROM (SELECT ` + strings.Join(quoted, ",") + ` FROM mail."` + name + `"` + filter + `) q ORDER BY to_jsonb(q)::text`
		rr, e := tx.QueryContext(ctx, query)
		nhAssert(t, e == nil, "old-column rows unavailable")
		for rr.Next() {
			var raw string
			nhAssert(t, rr.Scan(&raw) == nil, "row read failed")
			tab.Rows = append(tab.Rows, json.RawMessage(raw))
		}
		nhAssert(t, rr.Err() == nil && rr.Close() == nil, "row set incomplete")
		out.Tables[name] = tab
	}
	rows, e = tx.QueryContext(ctx, `SELECT sequencename FROM pg_sequences WHERE schemaname='mail' ORDER BY sequencename`)
	nhAssert(t, e == nil, "sequence inventory unavailable")
	seqs := []string{}
	for rows.Next() {
		var name string
		nhAssert(t, rows.Scan(&name) == nil && nhSQLName.MatchString(name), "sequence name invalid")
		seqs = append(seqs, name)
	}
	nhAssert(t, rows.Err() == nil && rows.Close() == nil, "sequence inventory incomplete")
	for _, name := range seqs {
		var raw string
		e = tx.QueryRowContext(ctx, `SELECT jsonb_build_object('last_value',last_value,'is_called',is_called)::text FROM mail."`+name+`"`).Scan(&raw)
		nhAssert(t, e == nil, "sequence value unavailable")
		out.Sequences[name] = json.RawMessage(raw)
	}
	rows, e = tx.QueryContext(ctx, `SELECT indexname,indexdef FROM pg_indexes WHERE schemaname='mail' ORDER BY indexname`)
	nhAssert(t, e == nil, "index inventory unavailable")
	for rows.Next() {
		var name, value string
		nhAssert(t, rows.Scan(&name, &value) == nil, "index read failed")
		out.Indexes[name] = value
	}
	nhAssert(t, rows.Err() == nil && rows.Close() == nil, "index inventory incomplete")
	rows, e = tx.QueryContext(ctx, `SELECT c.relname||'.'||p.conname,pg_get_constraintdef(p.oid) FROM pg_constraint p JOIN pg_class c ON c.oid=p.conrelid JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='mail' ORDER BY 1`)
	nhAssert(t, e == nil, "constraint inventory unavailable")
	for rows.Next() {
		var name, value string
		nhAssert(t, rows.Scan(&name, &value) == nil, "constraint read failed")
		out.Constraints[name] = value
	}
	nhAssert(t, rows.Err() == nil && rows.Close() == nil, "constraint inventory incomplete")
	nhAssert(t, tx.Commit() == nil, "readonly snapshot completion unknown")
	if before != nil {
		for name, prior := range before.Tables {
			tab, ok := out.Tables[name]
			nhAssert(t, ok && reflect.DeepEqual(prior.Rows, tab.Rows), "a prior table row/column value changed")
		}
		for name, value := range before.Sequences {
			nhAssert(t, bytes.Equal(value, out.Sequences[name]), "old sequence changed")
		}
		for name, value := range before.Indexes {
			nhAssert(t, out.Indexes[name] == value, "old index changed")
		}
		for name, value := range before.Constraints {
			nhAssert(t, out.Constraints[name] == value, "old constraint changed")
		}
	}
	return out
}

type nhTreeEntry struct {
	Path      string `json:"path"`
	Mode      uint32 `json:"mode"`
	UID       uint32 `json:"uid"`
	GID       uint32 `json:"gid"`
	Bytes     int64  `json:"bytes"`
	SHA256    string `json:"sha256"`
	Directory bool   `json:"directory"`
}

func nhSourceTrees(t *testing.T, h *nhHistory) map[string][]nhTreeEntry {
	t.Helper()
	out := map[string][]nhTreeEntry{}
	for _, source := range h.Sources {
		root := source.Config.Directory
		entries := []nhTreeEntry{}
		var total int64
		e := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			st, err := os.Lstat(path)
			if err != nil {
				return err
			}
			native, ok := st.Sys().(*syscall.Stat_t)
			if !ok || int(native.Uid) != os.Geteuid() || st.Mode()&os.ModeSymlink != 0 || (!st.IsDir() && !st.Mode().IsRegular()) || len(entries) >= 10000 {
				return errors.New("source tree unsafe")
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			entry := nhTreeEntry{Path: rel, Mode: uint32(st.Mode().Perm()), UID: native.Uid, GID: native.Gid, Directory: st.IsDir()}
			if st.IsDir() {
				if st.Mode().Perm() != 0700 {
					return errors.New("source directory mode")
				}
			} else {
				if st.Mode().Perm() != 0600 || native.Nlink != 1 {
					return errors.New("source file mode")
				}
				total += st.Size()
				if total > 32<<20 {
					return errors.New("source evidence bound")
				}
				if st.Size() == 0 {
					entry.Bytes = 0
					entry.SHA256 = nhDigest(nil)
				} else {
					raw, err := nhPrivateRead(path, 32<<20, 0600)
					if err != nil {
						return err
					}
					entry.Bytes = int64(len(raw))
					entry.SHA256 = nhDigest(raw)
				}
			}
			entries = append(entries, entry)
			return nil
		})
		nhAssert(t, e == nil && len(entries) > 3, "nonempty actual source tree unavailable")
		out[source.Name] = entries
	}
	return out
}
func nhNoIntake(t *testing.T, h *nhHistory, db *sql.DB) {
	t.Helper()
	ctx, cancel := h.call(t, 10*time.Second, "route-only zero-intake proof")
	defer cancel()
	for _, table := range []string{"ingress_message", "ingress_notice", "ingress_poll"} {
		var n int
		e := db.QueryRowContext(ctx, `SELECT count(*) FROM mail.`+table+` WHERE source_id IN ($1,$2)`, h.Input.PrefixID, h.Input.VPSID).Scan(&n)
		nhAssert(t, e == nil && n == 0, "old preparation polluted native/source counts")
	}
}

type nhStop struct {
	Name            string    `json:"name"`
	CancelRequested bool      `json:"cancel_requested"`
	Joined          bool      `json:"join_observed"`
	ReturnedError   bool      `json:"returned_error"`
	Finished        time.Time `json:"finished_at"`
}
type nhLiveSource struct {
	name    string
	cancel  context.CancelFunc
	done    chan error
	stopped bool
}

// nhProjectionDMS observes the unchanged production TLS client. A non-empty
// matching receipt with ErrUnavailable is returned only for a validated HTTP503;
// transport/authentication/parse failures have an empty receipt and stay unknown.
// Receipt has no epoch field: epoch is pinned from the actual ApplyRequest and
// must remain identical before every subsequent production call.
const nhProjectionConfirmationWindow = 70 * time.Second

var nhProjectionUnknown = errors.New("native historical projection outcome unknown")

type nhProjectionGeneration struct {
	MailboxID   string `json:"mailbox_id"`
	Revision    string `json:"revision"`
	Fingerprint string `json:"fingerprint"`
	Epoch       int64  `json:"authorization_epoch"`
}
type nhProjectionCall struct {
	Method           string                 `json:"method"`
	Input            nhProjectionGeneration `json:"input"`
	ExpectedRevision string                 `json:"expected_revision,omitempty"`
	Receipt          dms.Receipt            `json:"receipt"`
	Error            string                 `json:"error,omitempty"`
	Outcome          string                 `json:"outcome"`
}
type nhProjectionAttempt struct {
	Number           int                `json:"number"`
	Started          time.Time          `json:"started_at"`
	Finished         time.Time          `json:"finished_at"`
	Calls            []nhProjectionCall `json:"calls"`
	CoordinatorError string             `json:"coordinator_error,omitempty"`
	Decision         string             `json:"decision"`
}
type nhProjectionConfirmation struct {
	MailboxID  string                 `json:"mailbox_id"`
	Started    time.Time              `json:"started_at"`
	Deadline   time.Time              `json:"deadline"`
	Generation nhProjectionGeneration `json:"generation"`
	State      string                 `json:"state"`
	Attempts   []nhProjectionAttempt  `json:"attempts"`
}
type nhProjectionClock struct {
	now  func() time.Time
	wait func(context.Context, time.Duration) error
}
type nhProjectionDMS struct {
	*dms.Client
	mailboxID, fingerprint string
	generation             nhProjectionGeneration
	attempt                *nhProjectionAttempt
	fault                  string
}

func nhProjectionRealClock() nhProjectionClock {
	return nhProjectionClock{now: time.Now, wait: func(ctx context.Context, delay time.Duration) error {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return nil
		}
	}}
}
func (v *nhProjectionDMS) matches(receipt dms.Receipt) bool {
	return v.generation.Revision != "" && receipt.MailboxID == v.generation.MailboxID && receipt.Revision == v.generation.Revision && receipt.Fingerprint == v.generation.Fingerprint
}
func (v *nhProjectionDMS) Read(ctx context.Context, id string) (dms.Receipt, error) {
	return v.read(ctx, id, v.Client.Read)
}
func (v *nhProjectionDMS) read(ctx context.Context, id string, invoke func(context.Context, string) (dms.Receipt, error)) (dms.Receipt, error) {
	if v.attempt == nil {
		return dms.Receipt{}, nhProjectionUnknown
	}
	call := nhProjectionCall{Method: "Read", Input: v.generation, Outcome: "unknown"}
	call.Input.MailboxID = id
	n := len(v.attempt.Calls)
	if v.fault != "" || id != v.mailboxID || !nhUUID.MatchString(id) || n != 0 && !(n == 2 && v.attempt.Calls[1].Method == "Apply" && v.attempt.Calls[1].Outcome == "confirmed") {
		v.fault = "read identity or original call order changed"
		call.Error = v.fault
		v.attempt.Calls = append(v.attempt.Calls, call)
		return dms.Receipt{}, nhProjectionUnknown
	}
	receipt, err := invoke(ctx, id)
	call.Receipt = receipt
	if err != nil {
		call.Error = err.Error()
	}
	switch {
	case v.generation.Revision == "" && n == 0 && errors.Is(err, dms.ErrConflict) && receipt == (dms.Receipt{}):
		// The original first read of a fresh, not-yet-staged mailbox is absent.
		// This is not permission to repeat an Apply or a failed transport.
		call.Outcome = "known-absent-before-first-apply"
	case v.matches(receipt) && err == nil && receipt.Applied:
		call.Outcome = "confirmed"
	case v.matches(receipt) && errors.Is(err, dms.ErrUnavailable) && !receipt.Applied:
		call.Outcome = "known-pending-503"
	default:
		v.fault = "read response unknown or generation changed"
	}
	v.attempt.Calls = append(v.attempt.Calls, call)
	if v.fault != "" {
		return receipt, nhProjectionUnknown
	}
	return receipt, err
}
func (v *nhProjectionDMS) Apply(ctx context.Context, in dms.ApplyRequest) (dms.Receipt, error) {
	return v.apply(ctx, in, v.Client.Apply)
}
func (v *nhProjectionDMS) apply(ctx context.Context, in dms.ApplyRequest, invoke func(context.Context, dms.ApplyRequest) (dms.Receipt, error)) (dms.Receipt, error) {
	if v.attempt == nil {
		return dms.Receipt{}, nhProjectionUnknown
	}
	g := nhProjectionGeneration{MailboxID: in.Projection.Mailbox.ID, Revision: in.Projection.Revision, Fingerprint: in.Projection.Fingerprint, Epoch: in.Projection.Epoch}
	call := nhProjectionCall{Method: "Apply", Input: g, ExpectedRevision: in.ExpectedRevision, Outcome: "unknown"}
	if v.fault != "" || len(v.attempt.Calls) != 1 || v.attempt.Calls[0].Method != "Read" || g.MailboxID != v.mailboxID || g.Fingerprint != v.fingerprint || !nhUUID.MatchString(g.Revision) || !nhHash.MatchString(g.Fingerprint) || g.Epoch < 1 || in.ExpectedRevision != "" && in.ExpectedRevision != g.Revision || v.generation.Revision != "" && g != v.generation {
		v.fault = "apply identity, epoch, CAS or original call order changed"
		call.Error = v.fault
		v.attempt.Calls = append(v.attempt.Calls, call)
		return dms.Receipt{}, nhProjectionUnknown
	}
	if v.generation.Revision == "" {
		v.generation = g
	}
	receipt, err := invoke(ctx, in)
	call.Receipt = receipt
	if err != nil {
		call.Error = err.Error()
	}
	switch {
	case v.matches(receipt) && err == nil && receipt.Applied:
		call.Outcome = "confirmed"
	case v.matches(receipt) && errors.Is(err, dms.ErrUnavailable) && !receipt.Applied:
		call.Outcome = "known-pending-503"
	default:
		v.fault = "apply response unknown or generation changed"
	}
	v.attempt.Calls = append(v.attempt.Calls, call)
	if v.fault != "" {
		return receipt, nhProjectionUnknown
	}
	return receipt, err
}
func nhConfirmProjection(ctx context.Context, observed *nhProjectionDMS, reconcile func(context.Context) error, record func(nhProjectionAttempt) error, clock nhProjectionClock) (nhProjectionConfirmation, error) {
	started := clock.now()
	deadline := started.Add(nhProjectionConfirmationWindow)
	result := nhProjectionConfirmation{MailboxID: observed.mailboxID, Started: started.UTC(), Deadline: deadline.UTC(), State: "UNKNOWN", Attempts: []nhProjectionAttempt{}}
	outerDeadline, ok := ctx.Deadline()
	if !ok || outerDeadline.Before(deadline) || ctx.Err() != nil {
		return result, errors.Join(nhProjectionUnknown, errors.New("full single confirmation window unavailable"))
	}
	// One deadline for this mailbox intent; no per-attempt renewal.
	work, stop := context.WithDeadline(ctx, deadline)
	defer stop()
	for {
		if work.Err() != nil || !clock.now().Before(deadline) {
			return result, errors.Join(nhProjectionUnknown, context.DeadlineExceeded)
		}
		attempt := nhProjectionAttempt{Number: len(result.Attempts) + 1, Started: clock.now().UTC(), Calls: []nhProjectionCall{}, Decision: "UNKNOWN"}
		observed.attempt, observed.fault = &attempt, ""
		err := reconcile(work)
		observed.attempt = nil
		attempt.Finished = clock.now().UTC()
		if err != nil {
			attempt.CoordinatorError = err.Error()
		}
		calls := attempt.Calls
		late := work.Err() != nil || !clock.now().Before(deadline)
		if !late && observed.fault == "" {
			switch {
			case err == nil && len(calls) == 3 && calls[0].Method == "Read" && calls[1].Method == "Apply" && calls[1].Outcome == "confirmed" && calls[2].Method == "Read" && calls[2].Outcome == "confirmed":
				attempt.Decision = "CONFIRMED"
			case err != nil && err.Error() == "dms-unavailable" && len(calls) == 2 && calls[0].Method == "Read" && calls[1].Method == "Apply" && calls[1].Outcome == "known-pending-503":
				attempt.Decision = "KNOWN_PENDING_SAME_GENERATION"
			}
		}
		result.Generation = observed.generation
		result.Attempts = append(result.Attempts, attempt)
		// Pending and failed attempts become durable before any further call.
		if err := record(attempt); err != nil {
			return result, errors.Join(nhProjectionUnknown, err)
		}
		if late || work.Err() != nil || !clock.now().Before(deadline) {
			return result, errors.Join(nhProjectionUnknown, context.DeadlineExceeded)
		}
		if attempt.Decision == "CONFIRMED" {
			result.State = "CONFIRMED"
			return result, nil
		}
		if attempt.Decision != "KNOWN_PENDING_SAME_GENERATION" {
			return result, nhProjectionUnknown
		}
		remaining := deadline.Sub(clock.now())
		if remaining <= 0 {
			return result, errors.Join(nhProjectionUnknown, context.DeadlineExceeded)
		}
		delay := time.Second
		if remaining < delay {
			delay = remaining
		}
		if err := clock.wait(work, delay); err != nil {
			return result, errors.Join(nhProjectionUnknown, err)
		}
	}
}

// These tests exercise only the receipt/identity/window state machine. They do
// not open a database, create an HTTP server, submit a DMS request or run a fixture.
func TestNativeHistoricalProjectionPendingConfirmation(t *testing.T) {
	input := func() dms.ApplyRequest {
		return dms.ApplyRequest{Projection: store.Projection{Mailbox: store.Mailbox{ID: nhPrimary}, Revision: "20000000-0000-4000-8000-000000000001", Fingerprint: strings.Repeat("a", 64), Epoch: 2}}
	}
	receipt := func(in dms.ApplyRequest, applied bool) dms.Receipt {
		return dms.Receipt{MailboxID: in.Projection.Mailbox.ID, Revision: in.Projection.Revision, Fingerprint: in.Projection.Fingerprint, Applied: applied}
	}
	setup := func(t *testing.T) (context.Context, *nhProjectionDMS, *time.Time, nhProjectionClock) {
		t.Helper()
		now := time.Now()
		ctx, stop := context.WithDeadline(context.Background(), now.Add(120*time.Second))
		t.Cleanup(stop)
		observed := &nhProjectionDMS{mailboxID: nhPrimary, fingerprint: input().Projection.Fingerprint}
		clock := nhProjectionClock{now: func() time.Time { return now }, wait: func(ctx context.Context, delay time.Duration) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			now = now.Add(delay)
			return nil
		}}
		return ctx, observed, &now, clock
	}
	cycle := func(ctx context.Context, observed *nhProjectionDMS, in dms.ApplyRequest, invoke func(context.Context, dms.ApplyRequest) (dms.Receipt, error)) error {
		readback, _ := observed.read(ctx, nhPrimary, func(context.Context, string) (dms.Receipt, error) {
			if observed.generation.Revision == "" {
				return dms.Receipt{}, dms.ErrConflict
			}
			g := observed.generation
			return dms.Receipt{MailboxID: g.MailboxID, Revision: g.Revision, Fingerprint: g.Fingerprint}, dms.ErrUnavailable
		})
		in.ExpectedRevision = readback.Revision
		if _, err := observed.apply(ctx, in, invoke); err != nil {
			return reconciliationError("dms-unavailable")
		}
		_, err := observed.read(ctx, nhPrimary, func(context.Context, string) (dms.Receipt, error) { return receipt(in, true), nil })
		return err
	}
	t.Run("known-pending-then-confirmed", func(t *testing.T) {
		ctx, observed, _, clock := setup(t)
		calls, saved := 0, []nhProjectionAttempt{}
		result, err := nhConfirmProjection(ctx, observed, func(work context.Context) error {
			return cycle(work, observed, input(), func(context.Context, dms.ApplyRequest) (dms.Receipt, error) {
				calls++
				if calls == 1 {
					return receipt(input(), false), dms.ErrUnavailable
				}
				return receipt(input(), true), nil
			})
		}, func(a nhProjectionAttempt) error { saved = append(saved, a); return nil }, clock)
		if err != nil || result.State != "CONFIRMED" || calls != 2 || len(saved) != 2 || saved[0].Decision != "KNOWN_PENDING_SAME_GENERATION" || saved[1].Decision != "CONFIRMED" || result.Deadline.Sub(result.Started) != 70*time.Second || result.Generation.Epoch != 2 || result.Generation.Revision != input().Projection.Revision {
			t.Fatalf("known receipt did not confirm one fixed generation: result=%+v err=%v calls=%d", result, err, calls)
		}
	})
	t.Run("generation-change-stops-before-apply", func(t *testing.T) {
		for _, field := range []string{"mailbox", "revision", "fingerprint", "epoch"} {
			t.Run(field, func(t *testing.T) {
				ctx, observed, _, clock := setup(t)
				attempts, sent := 0, 0
				result, err := nhConfirmProjection(ctx, observed, func(work context.Context) error {
					attempts++
					in := input()
					if attempts == 2 {
						switch field {
						case "mailbox":
							in.Projection.Mailbox.ID = nhAdditional
						case "revision":
							in.Projection.Revision = "20000000-0000-4000-8000-000000000002"
						case "fingerprint":
							in.Projection.Fingerprint = strings.Repeat("b", 64)
						case "epoch":
							in.Projection.Epoch++
						}
					}
					return cycle(work, observed, in, func(context.Context, dms.ApplyRequest) (dms.Receipt, error) {
						sent++
						return receipt(in, false), dms.ErrUnavailable
					})
				}, func(nhProjectionAttempt) error { return nil }, clock)
				if !errors.Is(err, nhProjectionUnknown) || result.State != "UNKNOWN" || sent != 1 || len(result.Attempts) != 2 || result.Attempts[1].Decision != "UNKNOWN" {
					t.Fatalf("changed generation reached apply or was accepted: %+v %v sent=%d", result, err, sent)
				}
			})
		}
	})
	t.Run("unclassified-or-empty-receipt-is-unknown", func(t *testing.T) {
		bad := receipt(input(), false)
		bad.Revision = "20000000-0000-4000-8000-000000000002"
		for _, tc := range []struct {
			name string
			r    dms.Receipt
			err  error
		}{{"empty-unavailable", dms.Receipt{}, dms.ErrUnavailable}, {"transport-timeout", dms.Receipt{}, context.DeadlineExceeded}, {"identity-mismatch", bad, dms.ErrUnavailable}, {"other-error", receipt(input(), false), dms.ErrConflict}, {"false-without-error", receipt(input(), false), nil}} {
			t.Run(tc.name, func(t *testing.T) {
				ctx, observed, _, clock := setup(t)
				sent := 0
				result, err := nhConfirmProjection(ctx, observed, func(work context.Context) error {
					return cycle(work, observed, input(), func(context.Context, dms.ApplyRequest) (dms.Receipt, error) { sent++; return tc.r, tc.err })
				}, func(nhProjectionAttempt) error { return nil }, clock)
				if !errors.Is(err, nhProjectionUnknown) || result.State != "UNKNOWN" || sent != 1 || len(result.Attempts) != 1 {
					t.Fatalf("unknown receipt was repeated or accepted: %+v %v sent=%d", result, err, sent)
				}
			})
		}
	})
	t.Run("single-deadline-never-renewed", func(t *testing.T) {
		ctx, observed, now, clock := setup(t)
		deadline := now.Add(70 * time.Second)
		sent := 0
		result, err := nhConfirmProjection(ctx, observed, func(work context.Context) error {
			actual, ok := work.Deadline()
			if !ok || !actual.Equal(deadline) {
				t.Fatal("confirmation deadline changed")
			}
			return cycle(work, observed, input(), func(context.Context, dms.ApplyRequest) (dms.Receipt, error) {
				sent++
				*now = now.Add(34 * time.Second)
				return receipt(input(), false), dms.ErrUnavailable
			})
		}, func(nhProjectionAttempt) error { return nil }, clock)
		if !errors.Is(err, context.DeadlineExceeded) || result.State != "UNKNOWN" || sent != 2 || !result.Deadline.Equal(deadline) || !now.Equal(deadline) {
			t.Fatalf("fixed window was renewed: %+v %v sent=%d now=%v", result, err, sent, now)
		}
	})
	t.Run("late-success-is-unknown", func(t *testing.T) {
		ctx, observed, now, clock := setup(t)
		result, err := nhConfirmProjection(ctx, observed, func(work context.Context) error {
			return cycle(work, observed, input(), func(context.Context, dms.ApplyRequest) (dms.Receipt, error) {
				*now = now.Add(71 * time.Second)
				return receipt(input(), true), nil
			})
		}, func(nhProjectionAttempt) error { return nil }, clock)
		if !errors.Is(err, context.DeadlineExceeded) || result.State != "UNKNOWN" || len(result.Attempts) != 1 || result.Attempts[0].Decision != "UNKNOWN" {
			t.Fatalf("late result was accepted: %+v %v", result, err)
		}
	})
	t.Run("insufficient-original-window-does-not-call", func(t *testing.T) {
		_, observed, now, clock := setup(t)
		ctx, stop := context.WithDeadline(context.Background(), now.Add(69*time.Second))
		defer stop()
		calls := 0
		result, err := nhConfirmProjection(ctx, observed, func(context.Context) error { calls++; return nil }, func(nhProjectionAttempt) error { return nil }, clock)
		if !errors.Is(err, nhProjectionUnknown) || calls != 0 || len(result.Attempts) != 0 || result.State != "UNKNOWN" {
			t.Fatalf("missing original budget admitted work: %+v %v calls=%d", result, err, calls)
		}
	})
	t.Run("unknown-read-stops-before-another-apply", func(t *testing.T) {
		ctx, observed, _, clock := setup(t)
		attempts, sent := 0, 0
		result, err := nhConfirmProjection(ctx, observed, func(work context.Context) error {
			attempts++
			if attempts == 1 {
				return cycle(work, observed, input(), func(context.Context, dms.ApplyRequest) (dms.Receipt, error) {
					sent++
					return receipt(input(), false), dms.ErrUnavailable
				})
			}
			_, _ = observed.read(work, nhPrimary, func(context.Context, string) (dms.Receipt, error) { return dms.Receipt{}, dms.ErrUnavailable })
			_, _ = observed.apply(work, input(), func(context.Context, dms.ApplyRequest) (dms.Receipt, error) {
				sent++
				return receipt(input(), false), dms.ErrUnavailable
			})
			return reconciliationError("dms-unavailable")
		}, func(nhProjectionAttempt) error { return nil }, clock)
		if !errors.Is(err, nhProjectionUnknown) || sent != 1 || len(result.Attempts) != 2 || result.Attempts[1].Decision != "UNKNOWN" {
			t.Fatalf("unknown read allowed another mutation: %+v %v sent=%d", result, err, sent)
		}
	})
	t.Run("attempt-persistence-failure-stops", func(t *testing.T) {
		ctx, observed, _, clock := setup(t)
		sent := 0
		result, err := nhConfirmProjection(ctx, observed, func(work context.Context) error {
			return cycle(work, observed, input(), func(context.Context, dms.ApplyRequest) (dms.Receipt, error) {
				sent++
				return receipt(input(), false), dms.ErrUnavailable
			})
		}, func(nhProjectionAttempt) error { return errors.New("private attempt write failed") }, clock)
		if !errors.Is(err, nhProjectionUnknown) || result.State != "UNKNOWN" || sent != 1 {
			t.Fatalf("an unrecorded attempt was repeated: %+v %v sent=%d", result, err, sent)
		}
	})
}

type nhPhase struct {
	h          *nhHistory
	name       string
	db         *sql.DB
	live       []*nhLiveSource
	stops      []nhStop
	operations []map[string]any
	evidence   map[string]any
	unknown    bool
	intent     nhRef
}

func nhBegin(t *testing.T, h *nhHistory, name string) *nhPhase {
	t.Helper()
	ticks, e := nhStartTicks(os.Getpid())
	nhAssert(t, e == nil, "actual Linux process birth unavailable")
	intent, e := nhWrite(nhPrivate+"/"+name+"-intent.json", map[string]any{"schema": "anas.mail-native-history-phase-intent/v1", "purpose": nhPurpose, "run_id": h.Input.RunID, "phase": name, "input_sha256": h.InputSHA, "elf_sha256": h.ELF.SHA256, "pid": os.Getpid(), "start_ticks": ticks, "started_at": h.Started})
	nhAssert(t, e == nil, "exclusive phase intent unavailable; do not replay")
	return &nhPhase{h: h, name: name, intent: intent, stops: []nhStop{}, operations: []map[string]any{}, evidence: map[string]any{}}
}
func (p *nhPhase) stopSources(t *testing.T) {
	t.Helper()
	for i := len(p.live) - 1; i >= 0; i-- {
		live := p.live[i]
		if live.stopped {
			continue
		}
		live.cancel()
		rec := nhStop{Name: live.name, CancelRequested: true}
		select {
		case e := <-live.done:
			rec.Joined = true
			rec.ReturnedError = e != nil
			live.stopped = true
			if e != nil {
				t.Error("native historical fixture: source returned failure")
			}
		case <-time.After(15 * time.Second):
			p.unknown = true
			t.Error("native historical fixture: normal source stop unknown; preserve exact owner state")
		}
		rec.Finished = time.Now().UTC()
		p.stops = append(p.stops, rec)
	}
}
func (p *nhPhase) finish(t *testing.T) {
	t.Helper()
	p.stopSources(t)
	closed := false
	if p.db != nil {
		e := p.db.Close()
		closed = e == nil && p.db.Stats().OpenConnections == 0
		if !closed {
			p.unknown = true
			t.Error("native historical fixture: database close unconfirmed")
		}
	}
	status := "PASS"
	if t.Failed() {
		status = "FAIL"
	}
	if p.unknown {
		status = "UNKNOWN"
	}
	ticks, e := nhStartTicks(os.Getpid())
	if e != nil {
		status = "UNKNOWN"
	}
	_, e = nhWrite(nhPrivate+"/"+p.name+"-result.json", map[string]any{"schema": "anas.mail-native-history-phase-result/v1", "purpose": nhPurpose, "run_id": p.h.Input.RunID, "phase": p.name, "input_sha256": p.h.InputSHA, "elf_sha256": p.h.ELF.SHA256, "pid": os.Getpid(), "start_ticks": ticks, "started_at": p.h.Started, "finished_at": time.Now().UTC(), "status": status, "operations": p.operations, "source_stops": p.stops, "database_closed": closed, "evidence": p.evidence})
	if e != nil {
		t.Error("native historical fixture: terminal evidence not durable")
	}
}

type nhPhaseResult struct {
	Schema     string            `json:"schema"`
	Purpose    string            `json:"purpose"`
	RunID      string            `json:"run_id"`
	Phase      string            `json:"phase"`
	InputSHA   string            `json:"input_sha256"`
	ELFSHA     string            `json:"elf_sha256"`
	PID        int               `json:"pid"`
	StartTicks string            `json:"start_ticks"`
	Started    time.Time         `json:"started_at"`
	Finished   time.Time         `json:"finished_at"`
	Status     string            `json:"status"`
	Operations []json.RawMessage `json:"operations"`
	Stops      []nhStop          `json:"source_stops"`
	Closed     bool              `json:"database_closed"`
	Evidence   json.RawMessage   `json:"evidence"`
}
type nhOldEvidence struct {
	Version     int                           `json:"schema_version"`
	Projections []store.Projection            `json:"projections"`
	Routes      map[string]ingress.RouteState `json:"routes"`
	Database    nhRef                         `json:"database_snapshot"`
	Trees       nhRef                         `json:"source_trees"`
	RouteOnly   bool                          `json:"route_only"`
	OldMessages int                           `json:"old_source_message_count"`
}
type nhOldTerminal struct {
	Schema     string    `json:"schema"`
	Purpose    string    `json:"purpose"`
	RunID      string    `json:"run_id"`
	InputSHA   string    `json:"input_sha256"`
	ResultSHA  string    `json:"result_sha256"`
	ELFSHA     string    `json:"elf_sha256"`
	PID        int       `json:"pid"`
	StartTicks string    `json:"start_ticks"`
	Exit       int       `json:"exit_code"`
	Passed     int       `json:"passed"`
	Skipped    int       `json:"skipped"`
	Absent     bool      `json:"process_absent"`
	PGZero     bool      `json:"pg_clients_zero"`
	Checked    time.Time `json:"checked_at"`
	Command    nhRef     `json:"command_receipt_ref"`
	Birth      nhRef     `json:"birth_check_ref"`
	Activity   nhRef     `json:"pg_activity_ref"`
}

func nhOld(t *testing.T, h *nhHistory) (nhPhaseResult, nhOldEvidence, nhDBSnapshot, map[string][]nhTreeEntry) {
	t.Helper()
	var result nhPhaseResult
	var evidence nhOldEvidence
	var snapshot nhDBSnapshot
	var trees map[string][]nhTreeEntry
	raw, e := nhPrivateRead(nhPrivate+"/old37-result.json", 8<<20, 0600)
	nhAssert(t, e == nil && nhDecode(raw, &result, false) == nil, "old terminal result unavailable")
	resultHash := nhDigest(raw)
	nhAssert(t, result.Schema == "anas.mail-native-history-phase-result/v1" && result.Purpose == nhPurpose && result.RunID == h.Input.RunID && result.Phase == "old37" && result.InputSHA == h.InputSHA && result.ELFSHA == h.Input.Old.ELF.SHA256 && result.Status == "PASS" && result.Closed && len(result.Stops) == 2 && result.PID > 1 && result.Finished.After(result.Started) && !result.Finished.After(time.Now().UTC()), "old result not an actual successful closed writer")
	names := map[string]bool{}
	for _, stop := range result.Stops {
		nhAssert(t, !names[stop.Name] && (stop.Name == "prefix" || stop.Name == "vps") && stop.CancelRequested && stop.Joined && !stop.ReturnedError && !stop.Finished.IsZero() && !stop.Finished.After(result.Finished), "old source normal join missing")
		names[stop.Name] = true
	}
	var terminal nhOldTerminal
	raw, e = nhPrivateRead(nhPrivate+"/old37-terminal.json", 1<<20, 0600)
	nhAssert(t, e == nil && nhDecode(raw, &terminal, true) == nil, "owner original process terminal proof absent")
	nhAssert(t, terminal.Schema == "anas.mail-native-history-old-terminal/v1" && terminal.Purpose == nhPurpose && terminal.RunID == h.Input.RunID && terminal.InputSHA == h.InputSHA && terminal.ResultSHA == resultHash && terminal.ELFSHA == result.ELFSHA && terminal.PID == result.PID && terminal.StartTicks == result.StartTicks && terminal.Exit == 0 && terminal.Passed == 1 && terminal.Skipped == 0 && terminal.Absent && terminal.PGZero && !terminal.Checked.Before(result.Finished) && !terminal.Checked.After(time.Now().UTC()), "actual old command/fence identity differs")
	for _, ref := range []nhRef{terminal.Command, terminal.Birth, terminal.Activity} {
		_, e = nhValidateRef(ref, 8<<20, false)
		nhAssert(t, e == nil && strings.HasPrefix(ref.Path, nhPrivate+"/"), "actual old command/birth/PG evidence missing")
	}
	ticks, e := nhStartTicks(result.PID)
	nhAssert(t, os.IsNotExist(e) || e == nil && ticks != result.StartTicks, "old process birth remains or cannot be observed")
	nhAssert(t, nhDecode(result.Evidence, &evidence, false) == nil && evidence.Version == 37 && evidence.RouteOnly && evidence.OldMessages == 0 && len(evidence.Projections) == 2 && len(evidence.Routes) == 2, "old producer evidence shape invalid")
	resources := nhResources(h.Input.Owner)
	for i, p := range evidence.Projections {
		fp, _, err := store.ProjectionFingerprint(resources[i])
		nhAssert(t, err == nil && p.Applied && p.Mailbox.ID == resources[i].ID && p.Mailbox.OwnerAnchor == h.Input.Owner && p.Fingerprint == fp && p.Revision != "" && p.Epoch > 0, "old actual projection not exact selected person")
	}
	for _, source := range h.Sources {
		nhCheckRoutes(t, h, source, evidence.Routes[source.Name])
	}
	nhAssert(t, evidence.Database.Path == nhPrivate+"/old37-database.json" && evidence.Trees.Path == nhPrivate+"/old37-source-trees.json", "old snapshot path differs")
	raw, e = nhValidateRef(evidence.Database, 8<<20, false)
	nhAssert(t, e == nil && nhDecode(raw, &snapshot, false) == nil && snapshot.Schema == "anas.mail-native-history-database/v1" && len(snapshot.Tables) > 30, "old complete database snapshot unavailable")
	raw, e = nhValidateRef(evidence.Trees, 8<<20, false)
	nhAssert(t, e == nil && nhDecode(raw, &trees, false) == nil && len(trees) == 2, "old complete source trees unavailable")
	for _, table := range []string{"ingress_message", "ingress_notice", "ingress_poll"} {
		tab, ok := snapshot.Tables[table]
		nhAssert(t, ok && tab.Rows != nil && len(tab.Rows) == 0, "old preparation contains previously accepted/intake work")
	}
	return result, evidence, snapshot, trees
}
func nhSnapshotEqual(t *testing.T, want, actual nhDBSnapshot) {
	t.Helper()
	nhAssert(t, reflect.DeepEqual(want, actual), "the complete old schema37 preimage changed before normal migration")
}
func nhCheckNewSchema(t *testing.T, h *nhHistory, db *sql.DB, before, after nhDBSnapshot) {
	t.Helper()
	expected := map[string]bool{}
	for name := range before.Tables {
		expected[name] = true
	}
	for _, name := range []string{"ingress_source_activation", "ingress_source_staged_budget", "setup_verification_inbound", "ingress_activation_step", "ingress_admission", "setup_verification_inbound_proof", "setup_verification_public_ingress", "ingress_cutover_source", "ingress_switch_request", "ingress_switch_child", "ingress_switch_step", "ingress_switch_readback"} {
		expected[name] = true
	}
	nhAssert(t, len(after.Tables) == len(expected), "new migration table set differs")
	for name := range after.Tables {
		nhAssert(t, expected[name], "unexpected migrated table")
	}
	provider := map[string]bool{"ingress_route_operation": true, "cloudflare_rule_operation": true, "forward_destination": true, "forward_rule": true}
	for table, old := range before.Tables {
		now := after.Tables[table]
		extra := 0
		if provider[table] {
			extra = 4
		}
		nhAssert(t, len(now.Columns) == len(old.Columns)+extra, "unexpected old-table column change")
		if extra > 0 {
			want := []string{"gate_version", "activation_step_id", "publication_probe_version", "cutover_step_id"}
			for i, key := range want {
				nhAssert(t, now.Columns[len(old.Columns)+i].Name == key, "new provider fields differ")
			}
		}
	}
	ctx, cancel := h.call(t, 10*time.Second, "exact migration39 legacy state")
	defer cancel()
	var count, maximum int
	e := db.QueryRowContext(ctx, `SELECT count(*),max(version) FROM mail.schema_migration`).Scan(&count, &maximum)
	nhAssert(t, e == nil && count == 39 && maximum == 39, "normal migration did not reach exact39")
	for table := range provider {
		var bad int
		e = db.QueryRowContext(ctx, `SELECT count(*) FROM mail.`+table+` WHERE gate_version<>0 OR activation_step_id IS NOT NULL OR publication_probe_version<>0 OR cutover_step_id IS NOT NULL`).Scan(&bad)
		nhAssert(t, e == nil && bad == 0, "old provider row gained a fabricated permit")
	}
	rows, e := db.QueryContext(ctx, `SELECT source_id::text,generation::text,policy,gate_version,canary_id IS NULL AND active_step_id IS NULL AND activated_run_id IS NULL AND activated_at IS NULL AND activated_postgres_at IS NULL AND activation_binding IS NULL AND publication_handle IS NULL AND publication_operation IS NULL AND publication_probe_version=0 AND publication_state='unobserved' AND publication_checked_at IS NULL AND publication_expires_at IS NULL FROM mail.ingress_source_activation ORDER BY source_id`)
	nhAssert(t, e == nil, "actual legacy policy unavailable")
	seen := map[string]bool{}
	for rows.Next() {
		var id, gen, policy string
		var gate int64
		var clean bool
		nhAssert(t, rows.Scan(&id, &gen, &policy, &gate, &clean) == nil && (id == h.Input.PrefixID || id == h.Input.VPSID) && gen == nhPrimary && policy == "legacy-unverified" && gate == 1 && clean && !seen[id], "migration manufactured verification or changed source identity")
		seen[id] = true
	}
	nhAssert(t, rows.Err() == nil && rows.Close() == nil && len(seen) == 2, "exact historical source backfill missing")
	rows, e = db.QueryContext(ctx, `SELECT source_id::text,outstanding,raw_bytes FROM mail.ingress_source_staged_budget ORDER BY source_id`)
	nhAssert(t, e == nil, "legacy staged budget inventory unavailable")
	budgetSeen := map[string]bool{}
	for rows.Next() {
		var id string
		var outstanding, rawBytes int64
		nhAssert(t, rows.Scan(&id, &outstanding, &rawBytes) == nil && (id == h.Input.PrefixID || id == h.Input.VPSID) && !budgetSeen[id] && outstanding == 0 && rawBytes == 0, "legacy upgrade fabricated held work or changed budget identity")
		budgetSeen[id] = true
	}
	nhAssert(t, rows.Err() == nil && rows.Close() == nil && len(budgetSeen) == 2, "exact legacy staged budget set missing")

	for _, table := range []string{"setup_verification_inbound", "ingress_activation_step", "ingress_admission", "setup_verification_inbound_proof", "setup_verification_public_ingress", "ingress_switch_request", "ingress_switch_child", "ingress_switch_step", "ingress_switch_readback"} {
		var n int
		e = db.QueryRowContext(ctx, `SELECT count(*) FROM mail.`+table).Scan(&n)
		nhAssert(t, e == nil && n == 0, "new upgrade fabricated canary or switch history")
	}
	var cutovers int
	e = db.QueryRowContext(ctx, `SELECT count(*) FROM mail.ingress_cutover_source WHERE source_id IN ($1,$2) AND generation=$3 AND mode='unobserved' AND domains='[]'::jsonb AND structural_fingerprint IS NULL AND provenance='legacy-unverified' AND observed_at IS NULL`, h.Input.PrefixID, h.Input.VPSID, nhPrimary).Scan(&cutovers)
	nhAssert(t, e == nil && cutovers == 2, "normal39 initial source descriptors were fabricated")
}
func TestMigrateNativeHistoricalRoutes39(t *testing.T) {
	if os.Getenv("MAIL_NATIVE_HISTORY_TEST") != "1" {
		t.Skip("explicit isolated historical migration required; no actual pass")
	}
	h := nhLoad(t, "migrate39", 200*time.Second)
	phase := nhBegin(t, h, "migrate39")
	defer phase.finish(t)
	original, evidence, before, trees := nhOld(t, h)
	phase.db = h.openDB(t, false)
	actualBefore := nhSnapshot(t, h, phase.db, nil)
	nhSnapshotEqual(t, before, actualBefore)
	nhAssert(t, reflect.DeepEqual(trees, nhSourceTrees(t, h)), "old source byte preimage changed")
	data := store.Store{DB: phase.db}
	ctx, cancel := h.call(t, 90*time.Second, "normal37 to39 migration")
	phase.unknown = true
	err := data.Migrate(ctx)
	cancel()
	nhAssert(t, err == nil, "normal Migrate39 failed or unknown; no reissue")
	phase.unknown = false
	actualAfter := nhSnapshot(t, h, phase.db, &before)
	nhCheckNewSchema(t, h, phase.db, before, actualAfter)
	ref, err := nhWrite(nhPrivate+"/migrate39-database.json", actualAfter)
	nhAssert(t, err == nil, "actual migrated old-column proof not durable")
	reservations := []store.IngressReservation{}
	sources := []store.IngressSwitchSource{}
	for _, source := range h.Sources {
		reservations = append(reservations, source.Runtime.Reservation())
		spec, e := ingressSwitchSourceSpec(source.Runtime.SourceSpec)
		nhAssert(t, e == nil, "current source runtime structure rejected")
		sources = append(sources, spec)
	}
	ctx, cancel = h.call(t, 5*time.Second, "normal current whole source Reserve")
	phase.unknown = true
	err = data.ReserveIngressSources(ctx, 16<<20, reservations)
	cancel()
	nhAssert(t, err == nil, "current complete source reservation unconfirmed")
	phase.unknown = false
	ctx, cancel = h.call(t, 3*time.Second, "normal current whole source Configure")
	phase.unknown = true
	err = data.ConfigureIngressCutoverSources(ctx, sources)
	cancel()
	nhAssert(t, err == nil, "current deployed-runtime configuration unconfirmed")
	phase.unknown = false
	nhAssert(t, reflect.DeepEqual(trees, nhSourceTrees(t, h)), "migration altered private source bytes")
	phase.operations = append(phase.operations, map[string]any{"name": "normal-migrate39", "state": "completed", "old_columns_rows_sequences_indexes_constraints_equal": true}, map[string]any{"name": "normal-Reserve-and-Configure", "state": "completed", "source_count": len(sources)})
	phase.evidence = map[string]any{"schema_version": 39, "old_result_sha256": func() string {
		raw, _ := nhPrivateRead(nhPrivate+"/old37-result.json", 8<<20, 0600)
		return nhDigest(raw)
	}(), "old_started_at": original.Started, "database_snapshot": ref, "old_database_snapshot": evidence.Database, "source_trees": evidence.Trees, "source_structures": sources, "legacy_policy": "legacy-unverified", "public_verified": false}
}

type nhMailboxEpoch struct {
	ID              string `json:"mailbox_id"`
	Owner           string `json:"owner_anchor"`
	Revision        string `json:"projection_revision"`
	Fingerprint     string `json:"projection_fingerprint"`
	CurrentEpoch    int64  `json:"current_epoch"`
	ProjectionEpoch int64  `json:"projection_epoch"`
}
type nhPreNativeEvidence struct {
	SchemaVersion  int                `json:"schema_version"`
	MigrationCount int                `json:"schema_migration_count"`
	OldSHA         string             `json:"old_result_sha256"`
	MigrationSHA   string             `json:"migration_result_sha256"`
	Database       nhObservedDatabase `json:"database"`
	Mailboxes      []nhMailboxEpoch   `json:"mailboxes"`
	Checked        time.Time          `json:"checked_at"`
}
type nhPreNativeTerminal struct {
	Schema     string    `json:"schema"`
	Purpose    string    `json:"purpose"`
	RunID      string    `json:"run_id"`
	InputSHA   string    `json:"input_sha256"`
	ResultSHA  string    `json:"result_sha256"`
	ELFSHA     string    `json:"elf_sha256"`
	PID        int       `json:"pid"`
	StartTicks string    `json:"start_ticks"`
	Exit       int       `json:"exit_code"`
	Passed     int       `json:"passed"`
	Skipped    int       `json:"skipped"`
	Absent     bool      `json:"process_absent"`
	Checked    time.Time `json:"checked_at"`
	Command    nhRef     `json:"command_receipt_ref"`
	Birth      nhRef     `json:"birth_check_ref"`
}

func nhMigrationResult(t *testing.T, h *nhHistory) (nhPhaseResult, string) {
	t.Helper()
	raw, e := nhPrivateRead(nhPrivate+"/migrate39-result.json", 8<<20, 0600)
	var result nhPhaseResult
	nhAssert(t, e == nil && nhDecode(raw, &result, false) == nil && result.Schema == "anas.mail-native-history-phase-result/v1" && result.Purpose == nhPurpose && result.RunID == h.Input.RunID && result.Phase == "migrate39" && result.InputSHA == h.InputSHA && result.ELFSHA == h.Input.Current.ELF.SHA256 && result.Status == "PASS" && result.Closed && result.Stops != nil && len(result.Stops) == 0 && result.PID > 1 && result.Finished.After(result.Started) && !result.Finished.After(time.Now().UTC()), "normal39 migration result not successful and closed")
	return result, nhDigest(raw)
}
func TestCheckNativeHistoricalFixture39(t *testing.T) {
	if os.Getenv("MAIL_NATIVE_HISTORY_TEST") != "1" {
		t.Skip("explicit isolated historical pre-native check required; no actual pass")
	}
	h := nhLoad(t, "pre-native39", 40*time.Second)
	phase := nhBegin(t, h, "pre-native39")
	defer phase.finish(t)
	_, prior, _, _ := nhOld(t, h)
	migration, migrationSHA := nhMigrationResult(t, h)
	ticks, e := nhStartTicks(migration.PID)
	nhAssert(t, os.IsNotExist(e) || e == nil && ticks != migration.StartTicks, "migration writer still present or unknown")
	// Actual PG identity/privilege and no-other-client check: full 30s allocation.
	phase.db = h.openDB(t, false)
	// Schema and both genuine current mailbox/projection epochs share a readonly
	// 10s transaction. No Migrate, Stage, source runtime or downstream call occurs.
	ctx, cancel := h.call(t, 10*time.Second, "pre-native actual schema and mailbox epochs")
	defer cancel()
	tx, e := phase.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	nhAssert(t, e == nil, "pre-native readonly transaction unavailable")
	defer tx.Rollback()
	var count, maximum int
	var checked time.Time
	e = tx.QueryRowContext(ctx, `SELECT count(*),max(version),clock_timestamp() FROM mail.schema_migration`).Scan(&count, &maximum, &checked)
	nhAssert(t, e == nil && count == 39 && maximum == 39, "current native fixture is not exact migrated39")
	epochs := []nhMailboxEpoch{}
	for _, p := range prior.Projections {
		var got nhMailboxEpoch
		var applied bool
		e = tx.QueryRowContext(ctx, `SELECT m.id::text,m.owner_anchor,p.revision::text,p.fingerprint,m.authorization_epoch,p.authorization_epoch,p.applied_revision=p.revision FROM mail.mailbox m JOIN mail.mailbox_projection p ON p.mailbox_id=m.id WHERE m.id=$1`, p.Mailbox.ID).Scan(&got.ID, &got.Owner, &got.Revision, &got.Fingerprint, &got.CurrentEpoch, &got.ProjectionEpoch, &applied)
		nhAssert(t, e == nil && got.ID == p.Mailbox.ID && got.Owner == h.Input.Owner && got.Revision == p.Revision && got.Fingerprint == p.Fingerprint && got.CurrentEpoch == p.Epoch && got.ProjectionEpoch == p.Epoch && applied, "actual historical mailbox/projection epoch drift")
		epochs = append(epochs, got)
	}
	nhAssert(t, tx.Commit() == nil, "pre-native readonly completion unknown")
	oldRaw, e := nhPrivateRead(nhPrivate+"/old37-result.json", 8<<20, 0600)
	nhAssert(t, e == nil, "old result changed before pre-native seal")
	phase.operations = append(phase.operations, map[string]any{"name": "actual-readonly-PG-identity-schema-epochs", "state": "completed", "source_or_downstream_calls": false})
	phase.evidence = map[string]any{"schema_version": maximum, "schema_migration_count": count, "old_result_sha256": nhDigest(oldRaw), "migration_result_sha256": migrationSHA, "database": h.ObservedDB, "mailboxes": epochs, "checked_at": checked.UTC()}
}
func nhPreNative(t *testing.T, h *nhHistory) (nhOldEvidence, nhPhaseResult) {
	t.Helper()
	// Only private immutable bytes/references are read in the original 420s
	// selector. All additional PG work has already exited in the separate phase.
	raw, e := nhPrivateRead(nhPrivate+"/pre-native39-result.json", 8<<20, 0600)
	var result nhPhaseResult
	nhAssert(t, e == nil && nhDecode(raw, &result, false) == nil && result.Schema == "anas.mail-native-history-phase-result/v1" && result.Purpose == nhPurpose && result.RunID == h.Input.RunID && result.Phase == "pre-native39" && result.InputSHA == h.InputSHA && result.ELFSHA == h.Input.Current.ELF.SHA256 && result.Status == "PASS" && result.Closed && result.Stops != nil && len(result.Stops) == 0 && result.PID > 1 && result.Finished.After(result.Started), "separate pre-native result not successful and closed")
	resultSHA := nhDigest(raw)
	now := time.Now().UTC()
	nhAssert(t, !result.Finished.After(h.Started) && !result.Finished.After(now) && now.Sub(result.Finished) <= 60*time.Second, "pre-native handoff exceeded original 60s freshness; do not replay or retimestamp")
	var terminal nhPreNativeTerminal
	raw, e = nhPrivateRead(nhPrivate+"/pre-native39-terminal.json", 1<<20, 0600)
	nhAssert(t, e == nil && nhDecode(raw, &terminal, true) == nil && terminal.Schema == "anas.mail-native-history-pre-native-terminal/v1" && terminal.Purpose == nhPurpose && terminal.RunID == h.Input.RunID && terminal.InputSHA == h.InputSHA && terminal.ResultSHA == resultSHA && terminal.ELFSHA == result.ELFSHA && terminal.PID == result.PID && terminal.StartTicks == result.StartTicks && terminal.Exit == 0 && terminal.Passed == 1 && terminal.Skipped == 0 && terminal.Absent && !terminal.Checked.Before(result.Finished) && !terminal.Checked.After(h.Started), "pre-native original command terminal/birth evidence differs")
	for _, ref := range []nhRef{terminal.Command, terminal.Birth} {
		_, e = nhValidateRef(ref, 8<<20, false)
		nhAssert(t, e == nil && strings.HasPrefix(ref.Path, nhPrivate+"/"), "pre-native actual command/birth reference missing")
	}
	var evidence nhPreNativeEvidence
	nhAssert(t, nhDecode(result.Evidence, &evidence, true) == nil && evidence.SchemaVersion == 39 && evidence.MigrationCount == 39 && len(evidence.Mailboxes) == 2 && !evidence.Checked.Before(result.Started) && !evidence.Checked.After(result.Finished), "pre-native actual identity/epoch evidence invalid")
	actual := evidence.Database
	want := h.Foundation.Database
	nhAssert(t, actual.Database == want.Database && actual.Role == want.Role && actual.Owner == want.Owner && actual.DatabaseOID == want.DatabaseOID && actual.RoleOID == want.RoleOID && actual.Started.Equal(want.Started) && !actual.Checked.Before(result.Started) && !actual.Checked.After(result.Finished), "pre-native actual PG identity differs")
	oldRaw, e := nhPrivateRead(nhPrivate+"/old37-result.json", 8<<20, 0600)
	var old nhPhaseResult
	var prior nhOldEvidence
	nhAssert(t, e == nil && nhDigest(oldRaw) == evidence.OldSHA && nhDecode(oldRaw, &old, false) == nil && nhDecode(old.Evidence, &prior, false) == nil && old.InputSHA == h.InputSHA && old.ELFSHA == h.Input.Old.ELF.SHA256 && old.Status == "PASS" && prior.Version == 37 && len(prior.Projections) == 2, "pre-native old result provenance differs")
	migration, migrationSHA := nhMigrationResult(t, h)
	nhAssert(t, migrationSHA == evidence.MigrationSHA && !migration.Finished.After(result.Started), "pre-native migration result provenance differs")
	for i, p := range prior.Projections {
		got := evidence.Mailboxes[i]
		nhAssert(t, got.ID == p.Mailbox.ID && got.Owner == h.Input.Owner && got.Revision == p.Revision && got.Fingerprint == p.Fingerprint && got.CurrentEpoch == p.Epoch && got.ProjectionEpoch == p.Epoch && got.CurrentEpoch > 0, "pre-native mailbox epoch proof differs")
	}
	for _, source := range h.Sources {
		nhCheckRoutes(t, h, source, prior.Routes[source.Name])
	}
	nhAssert(t, time.Since(result.Finished) <= 60*time.Second, "pre-native handoff elapsed during private verification; no automatic recheck")
	return prior, migration
}

type nhNativeHistory struct {
	h         *nhHistory
	phase     *nhPhase
	old       nhOldEvidence
	migration nhPhaseResult
}

var nhActive *nhNativeHistory

func nativeHistoricalGuard(t *testing.T) *nhNativeHistory {
	t.Helper()
	if os.Getenv("MAIL_NATIVE_HISTORY_TEST") == "" && os.Getenv("MAIL_NATIVE_HISTORY_INPUT") == "" {
		return nil
	}
	h := nhLoad(t, "native39", 420*time.Second)
	prior, migration := nhPreNative(t, h)

	nhAssert(t, nhActive == nil, "another historical native fixture active")
	phase := nhBegin(t, h, "native39")
	history := &nhNativeHistory{h: h, phase: phase, old: prior, migration: migration}
	nhActive = history
	// Registered before the unchanged login helper: LIFO stops the original
	// servers/consumers, closes its DB, then records whole-fixture termination.
	t.Cleanup(func() { phase.finish(t); nhActive = nil })
	return history
}
func nativeHistorical(t *testing.T) *nhNativeHistory {
	t.Helper()
	if os.Getenv("MAIL_NATIVE_HISTORY_TEST") == "" && os.Getenv("MAIL_NATIVE_HISTORY_INPUT") == "" {
		return nil
	}
	nhAssert(t, nhActive != nil, "historical child lacks the original parent guard")
	return nhActive
}
func (v *nhNativeHistory) attach(db *sql.DB) {
	if v != nil {
		v.phase.db = db
	}
}
func (v *nhNativeHistory) validateResources(t *testing.T, resources []identity.MailboxResource) {
	t.Helper()
	if v == nil {
		return
	}
	nhAssert(t, reflect.DeepEqual(resources, nhResources(v.h.Input.Owner)), "original native resource tuple differs from prepared history")
}
func nhFixedTLS(t *testing.T, handler http.Handler, listen, certPath, keyPath string) *httptest.Server {
	t.Helper()
	certRaw, e := nhPrivateRead(certPath, 32<<10, 0600)
	nhAssert(t, e == nil, "fixed TLS certificate missing")
	keyRaw, e := nhPrivateRead(keyPath, 32<<10, 0600)
	nhAssert(t, e == nil, "fixed TLS key missing")
	certificate, e := tls.X509KeyPair(certRaw, keyRaw)
	clear(keyRaw)
	nhAssert(t, e == nil, "fixed TLS pair invalid")
	server := httptest.NewUnstartedServer(handler)
	nhAssert(t, server.Listener.Close() == nil, "default unstarted listener close failed")
	listener, e := net.Listen("tcp", listen)
	nhAssert(t, e == nil, "fixed historical port unavailable; never reroll")
	server.Listener = listener
	server.TLS = &tls.Config{Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS12}
	server.StartTLS()
	nhAssert(t, server.URL == "https://"+listen, "fixed source origin changed")
	return server
}
func (v *nhNativeHistory) prefixServer(t *testing.T, controlled http.Handler) *httptest.Server {
	t.Helper()
	s := v.h.Sources[0]
	ledger, e := cloudrelay.OpenRouteLedger(s.Config.Directory, s.Config.SourceID, s.Config.Generation, s.Config.Domains)
	nhAssert(t, e == nil, "actual historical prefix ledger unavailable")
	actual, e := ledger.Read()
	nhAssert(t, e == nil && reflect.DeepEqual(actual, v.old.Routes["prefix"]), "prefix old operation/revision/bindings not preserved")
	// The persistent service lock must already exist from the genuine old
	// runtime; no initializer or replacement source is allowed on this side.
	lock, e := unix.Open(s.Config.Directory+"/.service.lock", unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	nhAssert(t, e == nil, "old prefix service lock missing")
	var lockStat unix.Stat_t
	nhAssert(t, unix.Fstat(lock, &lockStat) == nil && lockStat.Mode&unix.S_IFMT == unix.S_IFREG && lockStat.Mode&0777 == 0600 && int(lockStat.Uid) == os.Geteuid() && lockStat.Nlink == 1 && unix.Flock(lock, unix.LOCK_EX|unix.LOCK_NB) == nil, "old prefix writer is not quiescent")
	originals, e := cloudrelay.OpenOriginalStore(ledger, s.Config.CapacityBytes, s.Config.DeliveredDays)
	nhAssert(t, e == nil, "actual historical prefix originals unavailable")
	production, e := cloudrelay.NewSourceHandler(originals, s.Config.Reader, s.Config.Control, nil)
	nhAssert(t, e == nil, "actual source route/status handler unavailable")
	mux := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/messages" || strings.HasPrefix(r.URL.Path, "/v1/messages/") {
			controlled.ServeHTTP(w, r)
			return
		}
		production.ServeHTTP(w, r)
	})
	server := nhFixedTLS(t, mux, s.Config.Listen, nhPaths["source_certificate"], nhPaths["source_key"])
	t.Cleanup(func() {
		server.Close()
		unlock := unix.Flock(lock, unix.LOCK_UN)
		closeErr := unix.Close(lock)
		v.phase.stops = append(v.phase.stops, nhStop{Name: "prefix-http", CancelRequested: true, Joined: unlock == nil && closeErr == nil, ReturnedError: unlock != nil || closeErr != nil, Finished: time.Now().UTC()})
		if unlock != nil || closeErr != nil {
			v.phase.unknown = true
			t.Error("historical prefix lock close unknown")
		}
	})
	return server
}
func (v *nhNativeHistory) notifyServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	return nhFixedTLS(t, handler, "127.0.0.1:8447", nhPaths["notify_certificate"], nhPaths["notify_key"])
}
func (v *nhNativeHistory) nativeVPSRoot(t *testing.T) string {
	t.Helper()
	path := nhRoot + "/native-vps"
	nhAssert(t, os.Mkdir(path, 0700) == nil, "exclusive current native work directory already exists")
	return path
}
func (v *nhNativeHistory) preservedVPS(t *testing.T, actual ingress.RouteState) {
	t.Helper()
	nhCheckRoutes(t, v.h, v.h.Sources[1], actual)
	nhAssert(t, reflect.DeepEqual(actual, v.old.Routes["vps"]), "current ordinary coordinator rewrote/replaced old actual route identity")
	v.phase.evidence["vps_original_route_readback_equal"] = true
}
func (v *nhNativeHistory) stopped(name string, joined bool, e error) {
	if v == nil {
		return
	}
	v.phase.stops = append(v.phase.stops, nhStop{Name: name, CancelRequested: true, Joined: joined, ReturnedError: e != nil, Finished: time.Now().UTC()})
	if !joined {
		v.phase.unknown = true
	}
}
