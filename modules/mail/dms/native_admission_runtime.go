package dms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type nativeHookSeal struct {
	Schema              string `json:"schema"`
	ConfigSHA256        string `json:"config_sha256"`
	Instance            string `json:"instance"`
	Rspamd              string `json:"rspamd"`
	ConfigurationSHA256 string `json:"configuration_sha256"`
	BootTick            uint64 `json:"boot_tick"`
}
type nativeAdmissionRuntime struct {
	ready atomic.Bool
	file  os.FileInfo
}
type nativeCommand func(context.Context, string, ...string) (string, error)

func nativeContainerInstance() (string, error) {
	namespace, err := os.Readlink("/proc/1/ns/pid")
	if err != nil || !strings.HasPrefix(namespace, "pid:[") {
		return "", ErrNativeAdmission
	}
	raw, err := os.ReadFile("/proc/1/stat")
	if err != nil || len(raw) > 4096 {
		return "", ErrNativeAdmission
	}
	end := strings.LastIndex(string(raw), ") ")
	if end < 0 {
		return "", ErrNativeAdmission
	}
	fields := strings.Fields(string(raw[end+2:]))
	if len(fields) < 20 {
		return "", ErrNativeAdmission
	}
	ticks, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil || ticks == 0 {
		return "", ErrNativeAdmission
	}
	return namespace + ":" + fields[19], nil
}
func nativeServiceSet(raw string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 8 {
			return nil, ErrNativeAdmission
		}
		program := filepath.Base(fields[7])
		if strings.Contains(fields[7], "/") && !filepath.IsAbs(fields[7]) {
			return nil, ErrNativeAdmission
		}
		if program != "smtpd" {
			// No second inet receiver may silently escape the complete set.
			// postscreen hands its accepted connections to the covered smtpd/pass.
			if fields[1] == "inet" && program != "postscreen" {
				return nil, ErrNativeAdmission
			}
			continue
		}
		id := fields[0] + "/" + fields[1]
		if id == "127.0.0.1:2525/inet" {
			continue
		}
		if !nativeServiceID.MatchString(id) || seen[id] {
			return nil, ErrNativeAdmission
		}
		seen[id] = true
		out = append(out, id)
	}
	slices.Sort(out)
	return out, nil
}
func nativeParameterMap(raw string) (map[string]string, error) {
	out := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(raw), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || key == "" {
			return nil, ErrNativeAdmission
		}
		if _, duplicate := out[key]; duplicate {
			return nil, ErrNativeAdmission
		}
		out[key] = value
	}
	return out, nil
}
func nativeGlobalConfiguration(ctx context.Context, c *NativeInboundConfig, run nativeCommand) (string, error) {
	keys := []string{"smtpd_milters", "anas_intake_native_milters", "content_filter",
		"recipient_canonical_maps", "canonical_maps", "recipient_bcc_maps", "sender_bcc_maps", "always_bcc",
		"virtual_alias_maps", "mydestination", "relay_domains", "myhostname", "enable_long_queue_ids",
		"virtual_alias_domains", "virtual_mailbox_domains", "queue_directory", "enable_original_recipient"}
	if c.ReceivingMode == "direct" {
		keys = append(keys, nativeDirectPeerParameters...)
	}
	raw, err := run(ctx, "/usr/sbin/postconf", append([]string{"-x"}, keys...)...)
	values, parseErr := nativeParameterMap(raw)
	if err != nil || parseErr != nil || len(values) != len(keys) {
		return "", ErrNativeAdmission
	}
	for _, key := range keys {
		if _, ok := values[key]; !ok {
			return "", ErrNativeAdmission
		}
	}
	// A load-dependent expression must not expand to an empty route only in
	// this observer while a stressed/older SMTP worker uses another target.
	staticKeys := []string{"content_filter", "recipient_canonical_maps", "canonical_maps", "recipient_bcc_maps", "sender_bcc_maps", "always_bcc", "virtual_alias_maps", "virtual_alias_domains", "virtual_mailbox_domains"}
	if c.ReceivingMode == "direct" {
		staticKeys = append(staticKeys, nativeDirectPeerParameters...)
	}
	unexpanded, err := run(ctx, "/usr/sbin/postconf", staticKeys...)
	if err != nil {
		return "", ErrNativeAdmission
	}
	rawValues, err := nativeParameterMap(unexpanded)
	if err != nil || len(rawValues) != len(staticKeys) {
		return "", ErrNativeAdmission
	}
	for _, key := range staticKeys {
		value, ok := rawValues[key]
		if !ok || strings.Contains(value, "$") || value != values[key] {
			return "", ErrNativeAdmission
		}
	}
	filters := values["smtpd_milters"]
	if !nativeRspamdEndpoint.MatchString(filters) || values["anas_intake_native_milters"] != filters ||
		values["virtual_alias_maps"] != "texthash:/etc/postfix/virtual" ||
		values["myhostname"] != c.SMTPHost || values["enable_long_queue_ids"] != "yes" ||
		values["virtual_alias_domains"] != "" || values["virtual_mailbox_domains"] != "/etc/postfix/vhost" ||
		values["queue_directory"] != "/var/spool/postfix" || values["enable_original_recipient"] != "yes" {
		return "", ErrNativeAdmission
	}
	for _, key := range []string{"content_filter", "recipient_canonical_maps", "canonical_maps", "recipient_bcc_maps", "sender_bcc_maps", "always_bcc"} {
		if values[key] != "" {
			return "", ErrNativeAdmission
		}
	}
	if c.ReceivingMode == "direct" {
		for _, name := range nativeDirectPeerParameters {
			if values[name] != "" {
				return "", ErrNativeAdmission
			}
		}
	}
	local := map[string]bool{c.SMTPHost: true, "localhost": true, "localhost.localdomain": true}
	if _, parent, ok := strings.Cut(c.SMTPHost, "."); ok {
		local["localhost."+parent] = true
	}
	for _, key := range []string{"mydestination", "relay_domains"} {
		for _, domain := range strings.Fields(strings.ReplaceAll(values[key], ",", " ")) {
			if !local[domain] {
				return "", ErrNativeAdmission
			}
		}
	}
	return filters, nil
}
func nativeServiceParameters(c *NativeInboundConfig) map[string]string {
	out := map[string]string{"cleanup/unix/milter_macro_daemon_name": nativeCleanupDaemon}
	if c.ReceivingMode == "direct" {
		for _, name := range nativeDirectPeerParameters {
			out["smtp/inet/"+name] = ""
		}
	}
	for index, service := range c.SMTPDServices {
		prefix := service + "/"
		out[prefix+"smtpd_milters"] = "unix:" + nativeAdmissionSocket
		out[prefix+"milter_protocol"] = "6"
		out[prefix+"milter_default_action"] = "tempfail"
		out[prefix+"receive_override_options"] = ""
		out[prefix+"content_filter"] = ""
		out[prefix+"cleanup_service_name"] = "cleanup"
		out[prefix+"milter_macro_daemon_name"] = "anas-native-" + strconv.Itoa(index)
	}
	return out
}

// Preserve all upstream macros; add only the trusted message/daemon binding.
func nativeMacroList(value string, required ...string) (string, error) {
	fields := strings.Fields(value)
	seen := map[string]bool{}
	for _, field := range fields {
		if field == "" || strings.Trim(field, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_{}") != "" || seen[field] {
			return "", ErrNativeAdmission
		}
		seen[field] = true
	}
	for _, field := range required {
		if !seen[field] {
			fields = append(fields, field)
			seen[field] = true
		}
	}
	return strings.Join(fields, " "), nil
}
func nativeHookOverrides(c *NativeInboundConfig, values map[string]string) error {
	for key, value := range values {
		i := strings.LastIndexByte(key, '/')
		if i < 1 {
			return ErrNativeAdmission
		}
		name := key[i+1:]
		// Every cleanup and SMTP override participates, including a custom
		// cleanup service. A global empty map cannot hide a per-service route.
		switch name {
		case "recipient_canonical_maps", "canonical_maps", "recipient_bcc_maps", "sender_bcc_maps", "always_bcc", "content_filter":
			if value != "" {
				return ErrNativeAdmission
			}
		case "virtual_alias_maps":
			if value != "texthash:/etc/postfix/virtual" {
				return ErrNativeAdmission
			}
		case "virtual_alias_domains":
			if value != "" {
				return ErrNativeAdmission
			}
		case "virtual_mailbox_domains":
			if value != "/etc/postfix/vhost" {
				return ErrNativeAdmission
			}
		case "enable_original_recipient":
			if value != "yes" {
				return ErrNativeAdmission
			}
		case "mydestination", "relay_domains", "canonical_classes", "recipient_canonical_classes":
			return ErrNativeAdmission
		}
	}
	for name, required := range nativeAdmissionMacros(c) {
		for _, service := range nativeMacroServices(c, name) {
			value, ok := values[service+"/"+name]
			if !ok {
				return ErrNativeAdmission
			}
			canonical, err := nativeMacroList(value, required...)
			if err != nil || value != canonical {
				return ErrNativeAdmission
			}
		}
	}
	return nil
}
func nativeVerifyHooks(ctx context.Context, c *NativeInboundConfig, run nativeCommand) (string, error) {
	if c == nil || c.Validate() != nil {
		return "", ErrNativeAdmission
	}
	raw, err := run(ctx, "/usr/sbin/postconf", "-M")
	services, parseErr := nativeServiceSet(raw)
	if err != nil || parseErr != nil || !slices.Equal(services, c.SMTPDServices) {
		return "", ErrNativeAdmission
	}
	rspamd, err := nativeGlobalConfiguration(ctx, c, run)
	if err != nil {
		return "", err
	}
	raw, err = run(ctx, "/usr/sbin/postconf", "-P")
	values, parseErr := nativeParameterMap(raw)
	if err != nil || parseErr != nil || nativeHookOverrides(c, values) != nil {
		return "", ErrNativeAdmission
	}
	if _, err = nativeRoutingCheckFiles(ctx, run, values); err != nil {
		return "", err
	}
	for key, want := range nativeServiceParameters(c) {
		if got, ok := values[key]; !ok || got != want {
			return "", ErrNativeAdmission
		}
	}
	if values["127.0.0.1:2525/inet/smtpd_milters"] != "unix:"+proofMilterSocket ||
		values["127.0.0.1:2525/inet/milter_default_action"] != "tempfail" {
		return "", ErrNativeAdmission
	}
	return rspamd, nil
}

// The fixed user-patches command invokes this before native Postfix. Observers
// never repair a missing seal. The seal is not an actual queue contract proof.
func ConfigureNativeAdmission(ctx context.Context, c *NativeInboundConfig) (installErr error) {
	stage := "descriptor"
	defer func() {
		if installErr != nil {
			installErr = fmt.Errorf("%w: install stage %s", installErr, stage)
		}
	}()
	if c == nil || c.Validate() != nil {
		return ErrNativeAdmission
	}
	stage = "previous-seal"
	if info, err := os.Lstat(nativeAdmissionSeal); err == nil {
		if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || os.Remove(nativeAdmissionSeal) != nil {
			return ErrNativeAdmission
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return ErrNativeAdmission
	}
	stage = "postfix-stopped-status"
	check := exec.CommandContext(ctx, "/usr/sbin/postfix", "status")
	if err := check.Run(); err == nil {
		return ErrNativeAdmission
	} else {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 {
			return ErrNativeAdmission
		}
	}
	stage = "postfix-stopped-processes"
	// Startup helpers may still be exiting. Require a complete clean
	// process scan before changing any Postfix configuration.
	for attempt := 0; nativePostfixStopped() != nil; attempt++ {
		if attempt >= 10 {
			return ErrNativeAdmission
		}
		select {
		case <-ctx.Done():
			return ErrNativeAdmission
		case <-time.After(100 * time.Millisecond):
		}
	}
	stage = "direct-services"
	run := nativeCommand(command)
	raw, err := run(ctx, "/usr/sbin/postconf", "-M")
	if err == nil {
		raw, err = nativePrepareDirectSMTP(ctx, c, raw, run)
	}
	services, parseErr := nativeServiceSet(raw)
	if err != nil || parseErr != nil || !slices.Equal(services, c.SMTPDServices) {
		return ErrNativeAdmission
	}
	// Preserve global Rspamd and the private2525 proxy; only the complete,
	// explicitly configured non-private smtpd service set gets this override.
	stage = "global-milter"
	global, err := run(ctx, "/usr/sbin/postconf", "-xh", "smtpd_milters")
	if err != nil || !nativeRspamdEndpoint.MatchString(strings.TrimSpace(global)) {
		return ErrNativeAdmission
	}
	stage = "global-settings"
	if c.ReceivingMode == "direct" {
		for _, name := range nativeDirectPeerParameters {
			if _, err = run(ctx, "/usr/sbin/postconf", "-e", name+"="); err != nil {
				return ErrNativeAdmission
			}
		}
	}
	// Alias rewrites remain enabled through virtual_alias_maps. Hosted domains
	// come exclusively from vhost, rather than the default alias-map domain list.
	for _, setting := range []string{"myhostname=" + c.SMTPHost, "enable_long_queue_ids=yes", "virtual_alias_domains="} {
		if _, err = run(ctx, "/usr/sbin/postconf", "-e", setting); err != nil {
			return ErrNativeAdmission
		}
	}
	stage = "macro-inputs"
	original, err := run(ctx, "/usr/sbin/postconf", "-P")
	overrides, parseErr := nativeParameterMap(original)
	if err != nil || parseErr != nil {
		return ErrNativeAdmission
	}
	settings := nativeServiceParameters(c)
	for name, required := range nativeAdmissionMacros(c) {
		inherited, err := run(ctx, "/usr/sbin/postconf", "-xh", name)
		if err != nil {
			return ErrNativeAdmission
		}
		for _, service := range nativeMacroServices(c, name) {
			value, ok := overrides[service+"/"+name]
			if !ok {
				value = strings.TrimSpace(inherited)
			}
			value, err = nativeMacroList(value, required...)
			if err != nil {
				return ErrNativeAdmission
			}
			settings[service+"/"+name] = value
		}
	}
	keys := make([]string, 0, len(settings))
	for key := range settings {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	stage = "service-settings"
	for _, key := range keys {
		if err = nativeWriteServiceParameter(ctx, run, key, settings[key]); err != nil {
			return ErrNativeAdmission
		}
	}
	stage = "hook-readback"
	rspamd, err := nativeVerifyHooks(ctx, c, run)
	instance, instanceErr := nativeContainerInstance()
	if err != nil || instanceErr != nil {
		return ErrNativeAdmission
	}
	stage = "static-configuration"
	configuration, err := nativeStaticConfiguration(ctx, run)
	if err != nil {
		return err
	}
	stage = "stopped-before-seal"
	if nativePostfixStopped() != nil {
		return ErrNativeAdmission
	}
	stage = "boot-fence"
	tick, err := nativeBootFence()
	if err != nil {
		return err
	}
	seal := nativeHookSeal{Schema: "anas.native-admission-hook-installation/v2", ConfigSHA256: nativeConfigDigest(c), Instance: instance, Rspamd: rspamd, ConfigurationSHA256: configuration, BootTick: tick}
	body, err := json.Marshal(seal)
	if err != nil {
		return ErrNativeAdmission
	}
	stage = "seal-write"
	return atomicFile(nativeAdmissionSeal, body, 0600)
}

// postconf -P rejects whitespace even inside braces. Use the master.cf
// argument form for macro lists, retaining every other service option.
func nativeWriteServiceParameter(ctx context.Context, run nativeCommand, key, value string) error {
	if !strings.ContainsAny(value, " \t\r\n") {
		_, err := run(ctx, "/usr/sbin/postconf", "-P", key+"="+value)
		return err
	}
	i := strings.LastIndexByte(key, '/')
	if i < 1 || strings.ContainsAny(value, "\r\n\x00") {
		return ErrNativeAdmission
	}
	service, name := key[:i], key[i+1:]
	if _, err := run(ctx, "/usr/sbin/postconf", "-PX", key); err != nil {
		return err
	}
	raw, err := run(ctx, "/usr/sbin/postconf", "-M", service)
	entries, parseErr := nativeDirectMasterEntries(raw)
	entry, ok := entries[service]
	if err != nil || parseErr != nil || !ok || len(entries) != 1 {
		return ErrNativeAdmission
	}
	_, err = run(ctx, "/usr/sbin/postconf", "-M", service+"="+entry+" -o {"+name+"="+value+"}")
	return err
}
func nativeReadSeal(c *NativeInboundConfig) (nativeHookSeal, error) {
	var seal nativeHookSeal
	body, _, err := nativeProtectedFile(nativeAdmissionSeal, 4096)
	if err != nil || !nativeUniqueJSON(body) {
		return seal, ErrNativeAdmission
	}
	d := json.NewDecoder(strings.NewReader(string(body)))
	d.DisallowUnknownFields()
	if d.Decode(&seal) != nil {
		return seal, ErrNativeAdmission
	}
	instance, err := nativeContainerInstance()
	if err != nil || seal.Schema != "anas.native-admission-hook-installation/v2" || seal.BootTick == 0 || !serviceKey.MatchString(seal.ConfigurationSHA256) ||
		seal.ConfigSHA256 != nativeConfigDigest(c) || seal.Instance != instance ||
		!nativeRspamdEndpoint.MatchString(seal.Rspamd) {
		return nativeHookSeal{}, ErrNativeAdmission
	}
	return seal, nil
}
func (a *Adapter) nativeRouteCoverage() error {
	state, err := a.load()
	if err != nil || state.NativeAdmission == nil {
		return ErrNativeAdmission
	}
	raw, err := os.ReadFile("/etc/postfix/virtual")
	if err != nil || len(raw) > 32<<20 {
		return ErrNativeAdmission
	}
	want, err := nativeDesired(state, a.NativeInbound.Generation)
	if err != nil {
		return err
	}
	found := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return ErrNativeAdmission
		}
		pin, ok := want[fields[0]]
		if !ok || fields[1] != nativeTarget(pin) {
			return ErrNativeAdmission
		}
		if _, duplicate := found[fields[0]]; duplicate {
			return ErrNativeAdmission
		}
		found[fields[0]] = fields[1]
	}
	if len(found) != len(want) {
		return ErrNativeAdmission
	}
	vhost, err := os.ReadFile("/etc/postfix/vhost")
	if err != nil || len(vhost) > 1<<20 {
		return ErrNativeAdmission
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(vhost), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if seen[line] || line != ProtocolRealm && !slices.Contains(a.NativeInbound.Domains, line) {
			return ErrNativeAdmission
		}
		seen[line] = true
	}
	if !seen[ProtocolRealm] {
		return ErrNativeAdmission
	}
	return nil
}
func (a *Adapter) nativeCoverage(ctx context.Context) (string, error) {
	if a.NativeInbound == nil || a.nativeRuntime == nil || !a.nativeRuntime.ready.Load() {
		return "", ErrNativeAdmission
	}
	seal, err := nativeReadSeal(a.NativeInbound)
	if err != nil {
		return "", err
	}
	work, done := context.WithTimeout(ctx, 15*time.Second)
	defer done()
	rspamd, err := nativeVerifyHooks(work, a.NativeInbound, nativeCommand(command))
	configuration, configurationErr := nativeStaticConfiguration(work, nativeCommand(command))
	info, fileErr := os.Lstat(nativeAdmissionSocket)
	if err != nil || configurationErr != nil || configuration != seal.ConfigurationSHA256 || fileErr != nil || !os.SameFile(info, a.nativeRuntime.file) ||
		rspamd != seal.Rspamd || a.nativeRouteCoverage() != nil || !a.nativeRuntime.ready.Load() {
		return "", ErrNativeAdmission
	}
	return rspamd, nil
}
func (a *Adapter) PrepareNativeStartup() error {
	if a.NativeInbound == nil {
		return nil
	}
	path := filepath.Join(a.ConfigDir, "user-patches.sh")
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) > 1<<20 {
		return ErrNativeAdmission
	}
	raw = append(raw, []byte("\n/usr/local/bin/anas-mail-dms install-native-admission\n")...)
	return atomicFile(path, raw, 0700)
}

// docker-mailserver writes this marker after its first setup. A restarted
// container keeps the modified Postfix files but skips user-patches.sh, so the
// seal bound to the previous container instance must be rewritten here.
var dmsRestartMarker = "/CONTAINER_START"
var configureNativeAdmission = ConfigureNativeAdmission

// ReinstallNativeAdmissionAfterRestart runs from the entrypoint, before
// supervisord starts Postfix. A new container (no marker) is left to the
// user-patches command, which runs after docker-mailserver's own setup.
func (a *Adapter) ReinstallNativeAdmissionAfterRestart(ctx context.Context) error {
	if a.NativeInbound == nil {
		return nil
	}
	if _, err := os.Lstat(dmsRestartMarker); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return ErrNativeAdmission
	}
	return configureNativeAdmission(ctx, a.NativeInbound)
}
func (a *Adapter) startNativeAdmission(ctx context.Context, postfixUID, postfixGID int) func() {
	if a.NativeInbound == nil {
		return func() {}
	}
	state := &nativeAdmissionRuntime{}
	a.nativeRuntime = state
	ctx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	var listenerMu sync.Mutex
	var listener *net.UnixListener
	wg.Add(1)
	go func() {
		// Release finished admissions so the bounded list never fills up.
		defer wg.Done()
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			_ = a.ReleaseFinishedNativeAdmissions(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			if ctx.Err() != nil {
				return
			}
			if a.nativeProof != nil && a.nativeProof.ready() {
				if _, err := nativeReadSeal(a.NativeInbound); err == nil {
					break
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
		if _, err := nativeVerifyHooks(ctx, a.NativeInbound, nativeCommand(command)); err != nil {
			return
		}
		listenerMu.Lock()
		if ctx.Err() != nil {
			listenerMu.Unlock()
			return
		}
		if info, err := os.Lstat(nativeAdmissionSocket); err == nil {
			if info.Mode()&os.ModeSocket == 0 || os.Remove(nativeAdmissionSocket) != nil {
				listenerMu.Unlock()
				return
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			listenerMu.Unlock()
			return
		}
		var err error
		listener, err = net.ListenUnix("unix", &net.UnixAddr{Name: nativeAdmissionSocket, Net: "unix"})
		if err != nil {
			listenerMu.Unlock()
			return
		}
		if os.Chown(nativeAdmissionSocket, 0, postfixGID) != nil || os.Chmod(nativeAdmissionSocket, 0660) != nil {
			listener.Close()
			listenerMu.Unlock()
			return
		}
		state.file, err = os.Lstat(nativeAdmissionSocket)
		if err != nil {
			listener.Close()
			listenerMu.Unlock()
			return
		}
		state.ready.Store(true)
		listenerMu.Unlock()
		slots := make(chan struct{}, 8)
		for {
			conn, err := listener.AcceptUnix()
			if err != nil {
				return
			}
			select {
			case slots <- struct{}{}:
				wg.Add(1)
				go func() { defer wg.Done(); defer func() { <-slots }(); a.nativeMilter(ctx, conn, postfixUID) }()
			default:
				conn.Close()
			}
		}
	}()
	return func() {
		state.ready.Store(false)
		cancel()
		listenerMu.Lock()
		if listener != nil {
			listener.Close()
		}
		listenerMu.Unlock()
		wg.Wait()
	}
}
