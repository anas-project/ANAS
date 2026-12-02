package dms

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/netip"
	"reflect"
	"strconv"
	"time"

	"github.com/anas-project/ANAS/modules/mail/sourceproof"
)

func nativeAdmissionMacros(c *NativeInboundConfig) map[string][]string {
	m := map[string][]string{"milter_connect_macros": {"j", "{daemon_name}", "v"}, "milter_end_of_data_macros": {"i", "{daemon_name}"}}
	if c != nil && c.ReceivingMode == "direct" {
		m["milter_end_of_data_macros"] = append(m["milter_end_of_data_macros"], "{tls_version}", "{cipher}", "{cipher_bits}")
	}
	return m
}

func nativeMacroServices(c *NativeInboundConfig, name string) []string {
	if name == "milter_end_of_data_macros" {
		return append(append([]string{}, c.SMTPDServices...), "cleanup/unix")
	}
	return c.SMTPDServices
}
func nativeDirectPeerAllowed(ip netip.Addr) bool {
	if !sourceproof.GloballyRoutable(ip) {
		return false
	}
	local, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range local {
		p, e := netip.ParsePrefix(a.String())
		if e != nil {
			return false
		}
		if p.Addr().Unmap() == ip.Unmap() {
			return false
		}
	}
	return true
}

// CONNECT is read only from the existing verified UNIX smtpd peer. The client
// host string is not evidence; numeric family/address/port are parsed exactly.
func parseNativeDirectConnect(data []byte, now time.Time) *sourceproof.DirectSMTP {
	end := bytes.IndexByte(data, 0)
	if end < 1 || end > 255 || len(data) < end+6 {
		return nil
	}
	rest := data[end+1:]
	family := rest[0]
	port := binary.BigEndian.Uint16(rest[1:3])
	address := rest[3:]
	if len(address) < 2 || address[len(address)-1] != 0 || bytes.IndexByte(address[:len(address)-1], 0) >= 0 || port == 0 {
		return nil
	}
	ip, e := netip.ParseAddr(string(address[:len(address)-1]))
	if e != nil || family != '4' && family != '6' || family == '4' && !ip.Is4() || family == '6' && !ip.Is6() || !nativeDirectPeerAllowed(ip) {
		return nil
	}
	return &sourceproof.DirectSMTP{Peer: ip.String(), PeerPort: port, ConnectedAt: now}
}
func nativeDirectSMTPAtEOM(s *nativeMilterMessage, now time.Time) *sourceproof.DirectSMTP {
	if s.directConnect == nil {
		return nil
	}
	v := *s.directConnect
	bits, e := strconv.Atoi(s.directCipherBits)
	if e != nil || strconv.Itoa(bits) != s.directCipherBits {
		return nil
	}
	v.TLSVersion, v.Cipher, v.CipherBits, v.ReceivedAt = s.directTLSVersion, s.directCipher, bits, now
	if !v.Valid() {
		return nil
	}
	return &v
}
func nativeDirectStateRecord(state diskState, q sourceproof.DirectQuery) (entry, nativeAdmission, error) {
	var zero nativeAdmission
	n := state.NativeAdmission
	if n == nil || !nativeStateValid(state) || n.Config.ReceivingMode != "direct" || n.Config.Generation != q.Policy.Generation || n.Config.SMTPHost != q.Policy.SMTPHost || nativeConfigDigest(&n.Config) != q.Policy.ConfigurationSHA256 {
		return entry{}, zero, ErrNativeAdmission
	}
	box, ok := state.Boxes[q.Pin.MailboxID]
	if !ok || !box.Applied || box.Projection.Mailbox.State != "active" || box.Projection.Resource.OperationState != "complete" || box.Projection.Resource.State != "active" || nativePin(box.Projection, q.Pin.Address, q.Pin.ClaimVersion, n.Config.Generation) != q.Pin {
		return entry{}, zero, ErrNativeAdmission
	}
	found := false
	for _, address := range box.Projection.Resource.Addresses {
		if address.Address == q.Pin.Address && address.Version == q.Pin.ClaimVersion && address.State == "active" && address.OperationState == "complete" {
			found = true
		}
	}
	if !found {
		return entry{}, zero, ErrNativeAdmission
	}
	body, e := sourceproof.DirectBody(q.Raw)
	if e != nil {
		return entry{}, zero, ErrNativeAdmission
	}
	defer clear(body)
	count := 0
	var chosen nativeAdmission
	for _, record := range n.Admissions {
		if record.Queue == nil || record.Queue.Input.FilteredBodySHA256 != proofDigest(body) {
			continue
		}
		// Count every matching canary reservation before eligibility: a duplicate or
		// uncertain second admission cannot be hidden by selecting only a good one.
		count++
		chosen = record
	}
	if count != 1 || len(chosen.Recipients) != 1 || chosen.Recipients[0] != q.Pin || chosen.Queue.Input.Direct == nil || !chosen.Queue.Input.Direct.Valid() || chosen.Queue.Input.Direct.ReceivedAt.Before(q.CreatedAt) || !chosen.Queue.Input.Direct.ReceivedAt.Before(q.ExpiresAt) {
		return entry{}, zero, ErrNativeAdmission
	}
	return box, chosen, nil
}
func directUniqueGUID(raw string) (string, error) {
	rows, e := decodeDoveadm(raw)
	if e != nil || len(rows) != 1 {
		return "", ErrNativeAdmission
	}
	guid := doveString(rows[0], "guid")
	if !accessGUID(guid) {
		return "", ErrNativeAdmission
	}
	return guid, nil
}

// This narrow read accepts only the original private canary. It can neither
// submit mail, change recipients, alter a mailbox, nor import a success report.
// The R068 transfer query and its Address!=RemainingDefault guard are unchanged.
func (a *Adapter) ReadNativeDirectCanary(ctx context.Context, q sourceproof.DirectQuery) (sourceproof.DirectReceipt, error) {
	var out sourceproof.DirectReceipt
	if !q.Valid() || !time.Now().UTC().Before(q.ExpiresAt) || a.NativeInbound == nil || a.NativeInbound.ReceivingMode != "direct" {
		return out, ErrNativeAdmission
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	if _, e := a.nativeCoverage(ctx); e != nil {
		return out, ErrNativeAdmission
	}
	master, runtimeHash, e := a.nativeRuntimeFingerprint(ctx)
	if e != nil {
		return out, ErrNativeAdmission
	}
	instance, e := nativeContainerInstance()
	if e != nil {
		return out, ErrNativeAdmission
	}
	a.mu.Lock()
	state, e := a.load()
	var box entry
	var record nativeAdmission
	if e == nil {
		box, record, e = nativeDirectStateRecord(state, q)
	}
	a.mu.Unlock()
	if e != nil || record.Queue.Input.Peer.Master != master || record.Queue.Input.Peer.RuntimeSHA256 != runtimeHash || record.Queue.Input.Peer.Instance != instance || record.Queue.Input.Peer.Service != "smtp/inet" {
		return out, ErrNativeAdmission
	}
	user := q.Pin.ProtocolLogin + "@" + ProtocolRealm
	lookup := func() (string, error) {
		raw, e := a.accessRun(ctx, "/usr/bin/doveadm", "-f", "json", "fetch", "-u", user, "guid", "HEADER", nativeAdmissionHeader, record.Queue.Nonce)
		if e != nil {
			return "", e
		}
		return directUniqueGUID(raw)
	}
	guid, e := lookup()
	if e != nil {
		return out, ErrNativeAdmission
	}
	file, e := a.openNativeAccessMessage(ctx, box, user, guid)
	if e != nil {
		return out, ErrNativeAdmission
	}
	raw, e := io.ReadAll(io.LimitReader(file, sourceproof.DirectMaximumMessage+1))
	closeErr := file.Close()
	defer clear(raw)
	if e != nil || closeErr != nil || len(raw) > sourceproof.DirectMaximumMessage || !sourceproof.DirectMessageMatches(q.Raw, raw) {
		return out, ErrNativeAdmission
	}
	if _, e = nativeQueueMessage(raw, record); e != nil {
		return out, ErrNativeAdmission
	}
	again, e := lookup()
	if e != nil || again != guid {
		return out, ErrNativeAdmission
	}
	if _, e = a.nativeCoverage(ctx); e != nil {
		return out, ErrNativeAdmission
	}
	afterMaster, afterRuntime, e := a.nativeRuntimeFingerprint(ctx)
	if e != nil || afterMaster != master || afterRuntime != runtimeHash {
		return out, ErrNativeAdmission
	}
	a.mu.Lock()
	state, e = a.load()
	var after nativeAdmission
	if e == nil {
		_, after, e = nativeDirectStateRecord(state, q)
	}
	a.mu.Unlock()
	if e != nil || !reflect.DeepEqual(record, after) {
		return out, ErrNativeAdmission
	}
	out = sourceproof.DirectReceipt{Schema: "anas.native-direct-stored-receipt/v1", Query: q, QueueID: record.QueueID, Sequence: record.Sequence, AdmissionNonceSHA256: proofDigest([]byte(record.Queue.Nonce)), WireSHA256: record.WireSHA256, Peer: record.Queue.Input.Peer, ServerTLS: *record.Queue.Input.Direct, GUID: guid, Raw: bytes.Clone(raw), RawSHA256: proofDigest(raw), CheckedAt: time.Now().UTC()}
	if !out.ValidAt(time.Now().UTC()) {
		return sourceproof.DirectReceipt{}, ErrNativeAdmission
	}
	return out, nil
}
func (h Handler) serveNativeDirectCanary(w http.ResponseWriter, r *http.Request) {
	var q sourceproof.DirectQuery
	if !decode(w, r, &q) || !q.Valid() {
		reply(w, 400, map[string]string{"error": "invalid-native-direct-read"})
		return
	}
	out, e := h.Adapter.ReadNativeDirectCanary(r.Context(), q)
	if e != nil {
		reply(w, 503, map[string]string{"error": "native-direct-unverified"})
		return
	}
	reply(w, 200, out)
}
func (c *Client) ReadNativeDirectCanary(ctx context.Context, q sourceproof.DirectQuery) (sourceproof.DirectReceipt, error) {
	var out sourceproof.DirectReceipt
	if c == nil || !q.Valid() {
		return out, ErrNativeAdmission
	}
	body, e := json.Marshal(q)
	if e != nil {
		return out, ErrNativeAdmission
	}
	defer clear(body)
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/native-direct/canary/read", bytes.NewReader(body))
	if e != nil {
		return out, ErrNativeAdmission
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	response, e := c.http.Do(req)
	if e != nil {
		return out, ErrNativeAdmission
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return out, ErrNativeAdmission
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, 200001))
	if e != nil || len(raw) > 200000 || !nativeUniqueJSON(raw) {
		return out, ErrNativeAdmission
	}
	defer clear(raw)
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var extra any
	if d.Decode(&out) != nil || d.Decode(&extra) != io.EOF || !reflect.DeepEqual(out.Query, q) || !out.ValidAt(time.Now().UTC()) {
		return sourceproof.DirectReceipt{}, ErrNativeAdmission
	}
	return out, nil
}

// No error includes a host, canary, SMTP banner, process detail or MIME bytes.
var nativeDirectPeerParameters = []string{"smtpd_authorized_xclient_hosts", "smtpd_authorized_xforward_hosts", "smtpd_upstream_proxy_protocol"}

func nativeDirectRuntimeRecord(state diskState, q sourceproof.DirectRuntimeQuery) (nativeAdmission, error) {
	_, r, e := nativeDirectStateRecord(state, q.Query)
	if e != nil || r.QueueID != q.QueueID || r.Sequence != q.Sequence || proofDigest([]byte(r.Queue.Nonce)) != q.AdmissionNonceSHA256 || r.WireSHA256 != q.WireSHA256 || r.Queue.Input.Peer != q.Peer {
		return nativeAdmission{}, ErrNativeAdmission
	}
	return r, nil
}

// Only the protected original admission can be re-observed. Expiry of the
// one-time message stimulus does not mint a second receipt or an extra send.
func (a *Adapter) ReadNativeDirectRuntime(ctx context.Context, q sourceproof.DirectRuntimeQuery) (sourceproof.DirectRuntimeObservation, error) {
	var out sourceproof.DirectRuntimeObservation
	if !q.Valid() || a.NativeInbound == nil || a.NativeInbound.ReceivingMode != "direct" {
		return out, ErrNativeAdmission
	}
	ctx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	if _, e := a.nativeCoverage(ctx); e != nil {
		return out, ErrNativeAdmission
	}
	master, runtimeHash, e := a.nativeRuntimeFingerprint(ctx)
	if e != nil {
		return out, ErrNativeAdmission
	}
	instance, e := nativeContainerInstance()
	if e != nil {
		return out, ErrNativeAdmission
	}
	if master != q.Peer.Master || runtimeHash != q.Peer.RuntimeSHA256 || instance != q.Peer.Instance {
		return out, ErrNativeAdmission
	}
	a.mu.Lock()
	state, e := a.load()
	if e == nil {
		_, e = nativeDirectRuntimeRecord(state, q)
	}
	a.mu.Unlock()
	if e != nil {
		return out, ErrNativeAdmission
	}
	if _, e = a.nativeCoverage(ctx); e != nil {
		return out, ErrNativeAdmission
	}
	afterMaster, afterHash, e := a.nativeRuntimeFingerprint(ctx)
	if e != nil || afterMaster != master || afterHash != runtimeHash {
		return out, ErrNativeAdmission
	}
	afterInstance, e := nativeContainerInstance()
	if e != nil || afterInstance != instance {
		return out, ErrNativeAdmission
	}
	a.mu.Lock()
	state, e = a.load()
	if e == nil {
		_, e = nativeDirectRuntimeRecord(state, q)
	}
	a.mu.Unlock()
	if e != nil {
		return out, ErrNativeAdmission
	}
	out = sourceproof.DirectRuntimeObservation{Schema: "anas.native-direct-runtime-observation/v1", Query: q, CheckedAt: time.Now().UTC()}
	if !out.ValidAt(q, time.Now().UTC()) {
		return sourceproof.DirectRuntimeObservation{}, ErrNativeAdmission
	}
	return out, nil
}
func (h Handler) serveNativeDirectRuntime(w http.ResponseWriter, r *http.Request) {
	var q sourceproof.DirectRuntimeQuery
	if !decode(w, r, &q) || !q.Valid() {
		reply(w, 400, map[string]string{"error": "invalid-native-direct-runtime-read"})
		return
	}
	out, e := h.Adapter.ReadNativeDirectRuntime(r.Context(), q)
	if e != nil {
		reply(w, 503, map[string]string{"error": "native-direct-runtime-unverified"})
		return
	}
	reply(w, 200, out)
}
func (c *Client) ReadNativeDirectRuntime(ctx context.Context, q sourceproof.DirectRuntimeQuery) (sourceproof.DirectRuntimeObservation, error) {
	var out sourceproof.DirectRuntimeObservation
	if c == nil || !q.Valid() {
		return out, ErrNativeAdmission
	}
	body, e := json.Marshal(q)
	if e != nil {
		return out, ErrNativeAdmission
	}
	defer clear(body)
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1/native-direct/runtime/read", bytes.NewReader(body))
	if e != nil {
		return out, ErrNativeAdmission
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	response, e := c.http.Do(req)
	if e != nil {
		return out, ErrNativeAdmission
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return out, ErrNativeAdmission
	}
	raw, e := io.ReadAll(io.LimitReader(response.Body, 30001))
	if e != nil || len(raw) > 30000 || !nativeUniqueJSON(raw) {
		return out, ErrNativeAdmission
	}
	defer clear(raw)
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var extra any
	if d.Decode(&out) != nil || d.Decode(&extra) != io.EOF || !out.ValidAt(q, time.Now().UTC()) {
		return sourceproof.DirectRuntimeObservation{}, ErrNativeAdmission
	}
	return out, nil
}
