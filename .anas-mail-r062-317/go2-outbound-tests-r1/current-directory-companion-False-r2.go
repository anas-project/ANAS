// One original read-only Directory observation. No listener, supervisor,
// credential grant, LDAP mutation, source operation or message submission.
// This disabled source is built and dispatched only by the original root owner.
package main

import (
    "bytes"
    "context"
    "crypto/sha256"
    "crypto/tls"
    "crypto/x509"
    "database/sql"
    "encoding/base64"
    "encoding/hex"
    "encoding/json"
    "errors"
    "flag"
    "fmt"
    "io"
    "math"
    "os"
    "os/signal"
    "path/filepath"
    "reflect"
    "regexp"
    "sort"
    "strconv"
    "strings"
    "syscall"
    "time"

    "github.com/anas-project/ANAS/internal/application"
    "github.com/anas-project/ANAS/modules/mail/identity"
    "github.com/anas-project/ANAS/modules/mail/dms"
    "github.com/jackc/pgx/v5"
    "github.com/jackc/pgx/v5/stdlib"
    "golang.org/x/sys/unix"
)

const FINAL_INPUTS_FROZEN = false
const WHOLE_SCENARIO_BUDGET_APPROVED = false
const RUNTIME_AUTHORIZED = false
const normalCloseSeconds = 1945
const groupQuery = "SELECT role,anchor FROM mail.admission_group ORDER BY role"
const snapshotQuery = "SELECT pg_postmaster_start_time(),txid_current_snapshot()::text,clock_timestamp()"

type fileRef struct {
    Path string `json:"path"`
    SHA256 string `json:"sha256"`
    Bytes int64 `json:"bytes"`
}
type originalCopy struct {
    Original fileRef `json:"original"`
    Local fileRef `json:"local"`
}
type scopeBinding struct {
    RuntimeRoot string `json:"runtime_root"`
    VMID string `json:"vm_id"`
    PhysicalScope string `json:"physical_scope"`
    HardDeadlineUTC string `json:"hard_deadline_utc"`
    RequestOperationID string `json:"request_operation_id"`
    OriginalOwner fileRef `json:"original_owner_and_current_binding"`
    NormalClose fileRef `json:"normal_close_binding"`
}
type anchor struct {
    Address string `json:"address"`
    MailboxID string `json:"mailbox_id"`
    OwnerAnchor string `json:"owner_anchor"`
    ClaimVersion string `json:"claim_version"`
}
type inputRecord struct {
    Action string `json:"action"`
    PublicationRequests []application.MailPublicationBindingRequest `json:"publication_requests,omitempty"`
    PrivateWorkPackage fileRef `json:"private_work_package,omitempty"`
    VerificationAuthorization fileRef `json:"verification_authorization,omitempty"`
    Schema string `json:"schema"`
    Status string `json:"status"`
    Binding scopeBinding `json:"binding"`
    Phase string `json:"phase"`
    DriverInputs fileRef `json:"driver_inputs"`
    WholeBudgetReview fileRef `json:"whole_budget_review"`
    Fixture fileRef `json:"fixture"`
    OriginalInventory fileRef `json:"original_inventory"`
    OriginalContainerInspection fileRef `json:"original_container_inspection"`
    OriginalReady fileRef `json:"original_ready"`
    OriginalGuestClock fileRef `json:"original_guest_clock"`
    OriginalClockObservation fileRef `json:"original_clock_observation"`
    SourceBasis map[string]fileRef `json:"source_basis"`
    OriginalPrivateCopies []originalCopy `json:"original_private_copies"`
    OutputDirectory string `json:"output_directory"`
}
type admissionRecord struct {
    Action string `json:"action"`
    PrivateWorkPackage fileRef `json:"private_work_package,omitempty"`
    VerificationAuthorization fileRef `json:"verification_authorization,omitempty"`
    Schema string `json:"schema"`
    Issuer string `json:"issuer"`
    Passed bool `json:"passed"`
    SourceOnly bool `json:"source_only"`
    RuntimeAuthorized bool `json:"runtime_authorized"`
    Binding scopeBinding `json:"binding"`
    Phase string `json:"phase"`
    Inputs fileRef `json:"inputs"`
    Binary fileRef `json:"binary"`
    SourceManifest fileRef `json:"source_manifest"`
    SourceReview fileRef `json:"source_review"`
    OriginalBuildRecord fileRef `json:"original_build_record"`
    WholeBudgetReview fileRef `json:"whole_budget_review"`
    OriginalGuestClock fileRef `json:"original_guest_clock"`
    OriginalClockObservation fileRef `json:"original_clock_observation"`
    OriginalContainerInspection fileRef `json:"original_container_inspection"`
    OriginalPrivateCopies []originalCopy `json:"original_private_copies"`
    // The current leaf's future guest/MCP terminal is validated externally
    // by the original G/E/Q2 chain; it cannot be a frozen input FileRef here.
    WholeClockQualificationExternal bool `json:"whole_clock_qualification_external"`
}
type groupBinding struct { Role, DN string }
type loginConfiguration struct {
    Directory identity.DirectoryConfig
    CAFile string
    AdmissionGroups []groupBinding
    NativeInbound *dms.NativeInboundConfig
    AllowedDomains []string
}
type groupRow struct {
    Role string `json:"role"`
    Anchor string `json:"anchor"`
}
type groupObservation struct {
    Schema string `json:"schema"`
    Query string `json:"query"`
    SnapshotQuery string `json:"snapshot_query"`
    PGEpoch time.Time `json:"pg_epoch"`
    Snapshot string `json:"snapshot"`
    PGNow time.Time `json:"pg_now"`
    Rows []groupRow `json:"rows"`
    ReadOnly bool `json:"read_only"`
    Isolation string `json:"isolation"`
}
type mailboxReader interface {
    MailboxConfiguration(context.Context,string,string) (identity.MailboxResource,error)
}
type guestClock struct {
    AbsoluteCapMonotonic float64 `json:"absolute_cap_monotonic"`
    RemainingSeconds float64 `json:"remaining_seconds"`
    Domain map[string]any `json:"domain"`
    ClockRefs map[string]fileRef `json:"clock_refs"`
    Role string `json:"role"`
    WallDeadlineUnix float64 `json:"wall_deadline_unix"`
    WallClockUsedForAdmission bool `json:"wall_clock_used_for_admission"`
    CapOrOriginRefreshed bool `json:"cap_or_origin_refreshed"`
}
type copiedValue struct {
    Reference fileRef `json:"reference"`
    RawBase64 string `json:"original_bytes_base64"`
}
type guestCap struct {
    Schema string `json:"schema"`
    ScopeIdentity map[string]string `json:"scope_identity"`
    GuestDomain map[string]any `json:"guest_domain"`
    GuestLeaseCapMonotonic float64 `json:"guest_lease_cap_monotonic"`
    GuestSampleMonotonic float64 `json:"guest_sample_monotonic"`
    HardDeadlineUnix float64 `json:"hard_deadline_unix"`
    HardDeadlineUnixIsProvenanceOnly bool `json:"hard_deadline_unix_is_provenance_only"`
    UnconditionalProgressProved bool `json:"unconditional_progress_proved"`
}
var shaPattern = regexp.MustCompile("^[a-f0-9]{64}$")
var uuidPattern = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")
var sourceBasis = map[string]fileRef{
    "modules/mail/dms/native_admission_config.go": {Path: "/Users/whl/Documents/anas/modules/mail/dms/native_admission_config.go", SHA256: "b059dbd9876b831a313619fc1f0330d1fb2470a24007a197e2675a5f74665170", Bytes: 4378},
    "modules/mail/identity/directory.go": {Path: "/Users/whl/Documents/anas/modules/mail/identity/directory.go", SHA256: "cc372e8f660cef9d55930c1013f7e91158cca65df31fcb81dac5b9f3373c49c0", Bytes: 13341},
    "modules/mail/identity/mailbox.go": {Path: "/Users/whl/Documents/anas/modules/mail/identity/mailbox.go", SHA256: "d268678c4c18a659edde9ddcb81c24fcb9d7c4266aa45c9c81ff04405cd702c5", Bytes: 11267},
    "modules/mail/service/login_config.go": {Path: "/Users/whl/Documents/anas/modules/mail/service/login_config.go", SHA256: "0ec95d6e8da27d76df6613b5220b4290f0bd33c2b90bab166284e0e0ff91f30b", Bytes: 9598},
    "modules/mail/service/admission_group.go": {Path: "/Users/whl/Documents/anas/modules/mail/service/admission_group.go", SHA256: "09ac39489f55e01d0d4014dc0d6a4340cc0961f5b84c74b9983e69981804f93a", Bytes: 1693},
    "modules/mail/service/main.go": {Path: "/Users/whl/Documents/anas/modules/mail/service/main.go", SHA256: "c10a2dcb9b9a733406bedf7ec6597281a75cc0232e8034ba4ee7f33e6f1d8853", Bytes: 7761},
    "modules/mail/store/admission_group.go": {Path: "/Users/whl/Documents/anas/modules/mail/store/admission_group.go", SHA256: "d1179cdf66fbd5861c1c3c7e0d562b7374836f0bca011d1c4418b75c104503d7", Bytes: 1757},
    "internal/directorymail/resources.go": {Path: "/Users/whl/Documents/anas/internal/directorymail/resources.go", SHA256: "5dc060cf3e09e35924e974a94229940aaa2d01121fc32185e3d65c619edf5eb9", Bytes: 4301},
    "go.mod": {Path: "/Users/whl/Documents/anas/go.mod", SHA256: "744249b370fe976635cf90de3d372076e3df46a93f9d6d33dac6ea229f72fe4d", Bytes: 1078},
    "go.sum": {Path: "/Users/whl/Documents/anas/go.sum", SHA256: "b1da587d6d6e9ba483b8c7e23e4b349a06a3c7230a5bf888edcb5a32848b9cfe", Bytes: 8798},
    "modules/mail/service/setup_worker_install.go": {Path: "/Users/whl/Documents/anas/modules/mail/service/setup_worker_install.go", SHA256: "27307b2ae63fea774fc437ee713a1611c83350c94eb8fbccf2f62aa5fa835028", Bytes: 13795},
    "modules/mail/service/setup_publication_host.go": {Path: "/Users/whl/Documents/anas/modules/mail/service/setup_publication_host.go", SHA256: "bcd871da288a0a1e41f4bd51bcd676cb3311f8c199497745c52b24162f0bea4a", Bytes: 4899},
    "modules/mail/service/setup_verification_host.go": {Path: "/Users/whl/Documents/anas/modules/mail/service/setup_verification_host.go", SHA256: "0fb1fbc655ae5ff63c13ed1e771ea056ed417a5c5d894b328767ce38c62a36c7", Bytes: 5200},
    "internal/application/mail_publication_binding.go": {Path: "/Users/whl/Documents/anas/internal/application/mail_publication_binding.go", SHA256: "14ffebb13f7432a43596603b9b18bc19003c22460d6447e9b07417ce25eee84e", Bytes: 2460},
    "modules/mail/store/ingress_publication.go": {Path: "/Users/whl/Documents/anas/modules/mail/store/ingress_publication.go", SHA256: "7eff7c002e5f4b83693ba52b19f3512b60dbdb3c42c108dff7ae6befc8e41679", Bytes: 7938},
    "modules/mail/store/store.go": {Path: "/Users/whl/Documents/anas/modules/mail/store/store.go", SHA256: "30fee3e2da1a9e7ac20d25957bcf51c577bb2829890f1b3e1c372365ef68ca76", Bytes: 10075},
    "modules/mail/store/outbound_delivery_proof.go": {Path: "/Users/whl/Documents/anas/modules/mail/store/outbound_delivery_proof.go", SHA256: "79e6b9ef5685681980a8fd8fbfb5b74c76a5f980c15bf58f02ad1576351a8844", Bytes: 3608},
    "modules/mail/store/outbound_delivery.go": {Path: "/Users/whl/Documents/anas/modules/mail/store/outbound_delivery.go", SHA256: "c1f5c7628ab908c38afec99f0c86a58b0e5dbfeda24725d868aa4835be28c92b", Bytes: 16993},
    "modules/mail/store/submission.go": {Path: "/Users/whl/Documents/anas/modules/mail/store/submission.go", SHA256: "7d4da3b140813b1c686c09ec8f98ea5f1a902d1953b2ace430169d993b7f112d", Bytes: 3111},
    "modules/mail/store/credential.go": {Path: "/Users/whl/Documents/anas/modules/mail/store/credential.go", SHA256: "14464e213406b0109b4b06e95c6e4a8d1408f608e017b37c19e1405d090c9bf5", Bytes: 10754},
    "modules/mail/store/protocol_credentials.sql": {Path: "/Users/whl/Documents/anas/modules/mail/store/protocol_credentials.sql", SHA256: "a1846af00f4788fab6525ed6297f30ee923da021e725e20ed95432cb5556c025", Bytes: 1131},
    "modules/mail/service/protocol.go": {Path: "/Users/whl/Documents/anas/modules/mail/service/protocol.go", SHA256: "5912e93e5b654aa9196cd3329689770ce5e7258786a5532c193de40de952bf9d", Bytes: 13039},
}
func fail(reason string) error { return errors.New(reason) }
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v,0) }

func canonical(path string) bool {
    if !filepath.IsAbs(path) || filepath.Clean(path)!=path { return false }
    resolved,e:=filepath.EvalSymlinks(path)
    return e==nil && resolved==path
}
func privateMeta(info os.FileInfo) bool {
    s,ok:=info.Sys().(*syscall.Stat_t)
    return ok && info.Mode().IsRegular() && info.Mode().Perm()==0600 &&
        s.Uid==uint32(os.Geteuid()) && s.Nlink==1
}
func stableMeta(a,b os.FileInfo) bool {
    if !os.SameFile(a,b) || a.Mode()!=b.Mode() || a.Size()!=b.Size() || !a.ModTime().Equal(b.ModTime()) { return false }
    x,y:=a.Sys().(*syscall.Stat_t),b.Sys().(*syscall.Stat_t)
    if x.Uid!=y.Uid || x.Gid!=y.Gid || x.Nlink!=y.Nlink { return false }
    ax,by:=reflect.ValueOf(x).Elem(),reflect.ValueOf(y).Elem()
    for _,name:=range []string{"Ctim","Ctimespec"} {
        af,bf:=ax.FieldByName(name),by.FieldByName(name)
        if af.IsValid() && bf.IsValid() { return reflect.DeepEqual(af.Interface(),bf.Interface()) }
    }
    return false
}
func privateRead(path string,limit int64) ([]byte,error) {
    if !canonical(path) { return nil,fail("canonical-private-file-required") }
    before,e:=os.Lstat(path)
    if e!=nil || !privateMeta(before) || before.Size()<0 || before.Size()>limit { return nil,fail("bounded-private-file-required") }
    fd,e:=unix.Open(path,unix.O_RDONLY|unix.O_NOFOLLOW,0)
    if e!=nil { return nil,fail("private-original-open") }
    f:=os.NewFile(uintptr(fd),path);defer f.Close()
    opened,e:=f.Stat();if e!=nil || !stableMeta(before,opened) { return nil,fail("original-file-changed-before-read") }
    raw,e:=io.ReadAll(io.LimitReader(f,limit+1))
    after,aerr:=f.Stat();current,cerr:=os.Lstat(path)
    if e!=nil || aerr!=nil || cerr!=nil || int64(len(raw))!=before.Size() ||
        !stableMeta(before,after) || !stableMeta(before,current) { return nil,fail("original-file-changed-during-read") }
    return raw,nil
}

func boundedOriginalRead(path string,limit int64) ([]byte,error) {
    if !canonical(path){return nil,fail("canonical-original-file-required")}
    before,e:=os.Lstat(path)
    if e!=nil||!before.Mode().IsRegular()||before.Size()<1||before.Size()>limit{return nil,fail("bounded-original-file-required")}
    fd,e:=unix.Open(path,unix.O_RDONLY|unix.O_NOFOLLOW,0);if e!=nil{return nil,fail("original-file-open")}
    f:=os.NewFile(uintptr(fd),path);defer f.Close()
    opened,e:=f.Stat();if e!=nil||!stableMeta(before,opened){return nil,fail("original-file-changed-before-open")}
    raw,e:=io.ReadAll(io.LimitReader(f,limit+1))
    after,ae:=f.Stat();last,le:=os.Lstat(path)
    if e!=nil||ae!=nil||le!=nil||int64(len(raw))!=before.Size()||!stableMeta(before,after)||!stableMeta(before,last){return nil,fail("original-file-changed-during-read")}
    return raw,nil
}

func refValid(r fileRef) bool {
    return filepath.IsAbs(r.Path) && filepath.Clean(r.Path)==r.Path && shaPattern.MatchString(r.SHA256) && r.Bytes>=0 && r.Bytes<=64<<20
}
func refBytes(r fileRef,raw []byte) bool {
    h:=sha256.Sum256(raw)
    return refValid(r) && int64(len(raw))==r.Bytes && hex.EncodeToString(h[:])==r.SHA256
}
func localRef(r fileRef,copies []originalCopy) (fileRef,error) {
    if !refValid(r) || len(copies)>4096 { return fileRef{},fail("exact-original-fileref-required") }
    originals,locals:=map[string]bool{},map[string]bool{}
    out:=r
    for _,p:=range copies {
        if !refValid(p.Original)||!refValid(p.Local)||originals[p.Original.Path]||locals[p.Local.Path]||
            p.Original.SHA256!=p.Local.SHA256||p.Original.Bytes!=p.Local.Bytes { return fileRef{},fail("exact-unambiguous-original-private-copy-required") }
        originals[p.Original.Path],locals[p.Local.Path]=true,true
        if p.Original.Path==r.Path {
            if p.Original!=r { return fileRef{},fail("original-private-copy-ref-conflict") }
            out=p.Local
        }
    }
    return out,nil
}
func readRef(r fileRef,copies []originalCopy) ([]byte,error) {
    p,e:=localRef(r,copies);if e!=nil{return nil,e}
    raw,e:=privateRead(p.Path,64<<20)
    if e!=nil||!refBytes(r,raw){return nil,fail("original-private-copy-bytes-differ")}
    return raw,nil
}
func actualRef(path string,private bool) (fileRef,error) {
    var raw []byte;var e error
    if private {raw,e=privateRead(path,64<<20)} else {
        if !canonical(path){return fileRef{},fail("canonical-binary-required")}
        f,err:=os.Open(path);if err!=nil{return fileRef{},fail("binary-unavailable")};defer f.Close()
        before,err:=f.Stat();if err!=nil||!before.Mode().IsRegular()||before.Size()>64<<20{return fileRef{},fail("bounded-binary-required")}
        raw,e=io.ReadAll(io.LimitReader(f,64<<20+1))
        after,err:=f.Stat()
        if err!=nil||!stableMeta(before,after)||int64(len(raw))!=before.Size(){return fileRef{},fail("binary-changed-during-read")}
    }
    if e!=nil{return fileRef{},e}
    h:=sha256.Sum256(raw);return fileRef{path,hex.EncodeToString(h[:]),int64(len(raw))},nil
}
func uniqueJSON(raw []byte) error {
    d:=json.NewDecoder(bytes.NewReader(raw))
    var walk func(int) error
    walk=func(depth int) error {
        if depth>32{return fail("JSON-depth-limit")}
        t,e:=d.Token();if e!=nil{return fail("JSON-token")}
        delim,ok:=t.(json.Delim);if !ok{return nil}
        switch delim {
        case '{':
            seen:=map[string]bool{}
            for d.More() { k,e:=d.Token();s,ok:=k.(string);if e!=nil||!ok||seen[s]{return fail("JSON-duplicate-key")};seen[s]=true;if e=walk(depth+1);e!=nil{return e} }
        case '[':
            for d.More(){if e=walk(depth+1);e!=nil{return e}}
        default:return fail("JSON-container")
        }
        _,e=d.Token();return e
    }
    if e:=walk(0);e!=nil{return e}
    if _,e:=d.Token();e!=io.EOF{return fail("JSON-extra-value")}
    return nil
}
func decode(raw []byte,target any,strict bool) error {
    if e:=uniqueJSON(raw);e!=nil{return e}
    d:=json.NewDecoder(bytes.NewReader(raw));if strict{d.DisallowUnknownFields()}
    if e:=d.Decode(target);e!=nil{return fail("JSON-schema")}
    var extra any;if e:=d.Decode(&extra);e!=io.EOF{return fail("JSON-extra-value")}
    return nil
}
func decodeRef(r fileRef,copies []originalCopy,target any,strict bool) error {
    raw,e:=readRef(r,copies);if e!=nil{return e};return decode(raw,target,strict)
}
func bindGroups(cfg loginConfiguration,pins []groupRow) (identity.DirectoryConfig,error) {
    d:=cfg.Directory
    validRole:=func(s string)bool{return s=="application"||s=="all"||s=="administrator"}
    byRole,anchors:=map[string]string{},map[string]bool{}
    for _,p:=range pins {
        if !validRole(p.Role)||!uuidPattern.MatchString(p.Anchor)||byRole[p.Role]!=""{return d,fail("actual-persisted-admission-pin-invalid")}
        byRole[p.Role]=p.Anchor
    }
    if len(cfg.AdmissionGroups)==0 {
        if len(d.AllowGroups)==0{return d,fail("original-directory-group-binding-missing")}
        return d,nil
    }
    if len(d.AllowGroups)!=0||len(cfg.AdmissionGroups)>3||d.GroupsDN==""{return d,fail("original-directory-group-binding-invalid")}
    roles:=map[string]bool{}
    for _,b:=range cfg.AdmissionGroups {
        a,ok:=byRole[b.Role]
        if !validRole(b.Role)||roles[b.Role]||b.DN==""||!ok||anchors[a]{return d,fail("original-persisted-admission-pin-required")}
        roles[b.Role],anchors[a]=true,true
        d.AllowGroups=append(d.AllowGroups,identity.Group{DN:b.DN,Anchor:a})
    }
    return d,nil
}
func validateSelection(selected,controls []anchor) ([]anchor,error) {
    if len(selected)<1||len(controls)<1||len(selected)>5000||len(controls)>5000{return nil,fail("frozen-directory-selection-required")}
    all:=append(append([]anchor{},selected...),controls...)
    seen:=map[string]bool{};owners:=map[string]string{}
    for _,a:=range all {
        if a.Address==""||len(a.Address)>320||strings.ContainsAny(a.Address,"\x00\r\n\t")||!strings.Contains(a.Address,"@")||
            !uuidPattern.MatchString(a.MailboxID)||!uuidPattern.MatchString(a.OwnerAnchor)||!uuidPattern.MatchString(a.ClaimVersion)||seen[a.Address]{
            return nil,fail("frozen-directory-address-identity-invalid")
        }
        if old:=owners[a.MailboxID];old!=""&&old!=a.OwnerAnchor{return nil,fail("frozen-mailbox-owner-conflict")}
        seen[a.Address]=true;owners[a.MailboxID]=a.OwnerAnchor
    }
    sort.Slice(all,func(i,j int)bool{return all[i].Address<all[j].Address})
    return all,nil
}
func observeMailboxes(ctx context.Context,d mailboxReader,all []anchor) ([]identity.MailboxResource,error) {
    targets:=map[string]string{}
    for _,a:=range all {targets[a.MailboxID]=a.OwnerAnchor}
    ids:=make([]string,0,len(targets));for id:=range targets{ids=append(ids,id)};sort.Strings(ids)
    result:=make([]identity.MailboxResource,0,len(ids))
    for _,id:=range ids {
        box,e:=d.MailboxConfiguration(ctx,targets[id],id)
        if e!=nil||ctx.Err()!=nil{return nil,fail("current-directory-read-unavailable")}
        if box.ID!=id||box.OwnerAnchor!=targets[id]||box.State!="active"||box.OperationState!="complete"{return nil,fail("current-directory-mailbox-changed")}
        seen:=map[string]identity.AddressResource{}
        for _,a:=range box.Addresses {
            if _,exists:=seen[a.Address];exists{return nil,fail("current-directory-duplicate-claim")}
            seen[a.Address]=a
        }
        for _,frozen:=range all {
            if frozen.MailboxID!=id{continue}
            claim,ok:=seen[frozen.Address]
            if !ok||claim.State!="active"||claim.OperationState!="complete"||claim.Version!=frozen.ClaimVersion{return nil,fail("current-directory-claim-changed")}
        }
        result=append(result,box)
    }
    return result,nil
}
func nativeInboundProjection(cfg loginConfiguration) (map[string]any,error) {
    // Nil is no configured native admission authority, never proof that a
    // public listener is absent. Outbound routing does not decide this mode.
    var raw []byte
    if cfg.NativeInbound != nil {
        var e error
        raw,e=json.Marshal(cfg.NativeInbound)
        if e!=nil{return nil,fail("original-native-inbound-configuration")}
    }
    parsed,e:=dms.ParseNativeInbound(string(raw),cfg.AllowedDomains)
    if e!=nil||!reflect.DeepEqual(parsed,cfg.NativeInbound){return nil,fail("original-native-inbound-configuration")}
    return map[string]any{"parsed":parsed,"allowed_domains":cfg.AllowedDomains,
        "source":"MAIL_IDENTITY_CONFIG.NativeInbound","production_parser":"dms.ParseNativeInbound",
        "public_listener_or_reachability_proved":false},nil
}

func databaseFromOriginalEnvironment() (*sql.DB,error) {
    for _,name:=range []string{"HOST","PORT","NAME","USERNAME","PASSWORD"}{if os.Getenv("MAIL_DB_"+name)==""{return nil,fail("original-mail-database-binding-missing")}}
    port,e:=strconv.Atoi(os.Getenv("MAIL_DB_PORT"));if e!=nil||port<1||port>65535{return nil,fail("original-mail-database-port")}
    cfg,e:=pgx.ParseConfig("sslmode=disable");if e!=nil{return nil,fail("original-mail-database-config")}
    cfg.Host=os.Getenv("MAIL_DB_HOST");cfg.Port=uint16(port);cfg.Database=os.Getenv("MAIL_DB_NAME");cfg.User=os.Getenv("MAIL_DB_USERNAME");cfg.Password=os.Getenv("MAIL_DB_PASSWORD")
    cfg.ConnectTimeout=5*time.Second;cfg.RuntimeParams=map[string]string{"application_name":"anas-mail"}
    db:=stdlib.OpenDB(*cfg);db.SetMaxOpenConns(1);db.SetMaxIdleConns(0);return db,nil
}
func observeGroups(ctx context.Context,db *sql.DB) (groupObservation,error) {
    out:=groupObservation{Schema:"anas.mail-R062-original-admission-group-observation/v1",Query:groupQuery,SnapshotQuery:snapshotQuery,Rows:[]groupRow{},ReadOnly:true,Isolation:"repeatable-read"}
    tx,e:=db.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelRepeatableRead,ReadOnly:true})
    if e!=nil{return out,fail("original-readonly-PG-transaction")};defer tx.Rollback()
    if e=tx.QueryRowContext(ctx,snapshotQuery).Scan(&out.PGEpoch,&out.Snapshot,&out.PGNow);e!=nil||out.Snapshot==""{return out,fail("original-PG-epoch-and-snapshot")}
    rows,e:=tx.QueryContext(ctx,groupQuery);if e!=nil{return out,fail("original-PG-admission-pin-read")}
    defer rows.Close()
    for rows.Next(){
        var p groupRow
        if e=rows.Scan(&p.Role,&p.Anchor);e!=nil||len(out.Rows)>=3{return out,fail("bounded-original-PG-admission-pins")}
        out.Rows=append(out.Rows,p)
    }
    if e=rows.Err();e!=nil{return out,fail("original-PG-admission-pin-read")}
    // Rollback is the original read-only transaction's terminal, no Pin/DDL.
    if e=rows.Close();e!=nil{return out,fail("original-PG-row-close")}
    if e=tx.Rollback();e!=nil{return out,fail("original-PG-readonly-rollback")}
    return out,nil
}
func copyValue(raw json.RawMessage,target any) (fileRef,error) {
    var v copiedValue
    if e:=decode(raw,&v,true);e!=nil{return fileRef{},e}
    data,e:=base64.StdEncoding.Strict().DecodeString(v.RawBase64)
    if e!=nil||!refBytes(v.Reference,data){return fileRef{},fail("original-clock-copy-bytes")}
    return v.Reference,decode(data,target,false)
}
func clockFromOriginal(in inputRecord) (guestClock,guestCap,error) {
    var c guestClock;var cap guestCap
    if e:=decodeRef(in.OriginalClockObservation,in.OriginalPrivateCopies,&c,true);e!=nil{return c,cap,e}
    var packet map[string]json.RawMessage
    if e:=decodeRef(in.OriginalGuestClock,in.OriginalPrivateCopies,&packet,false);e!=nil{return c,cap,e}
    var schema string;_ = json.Unmarshal(packet["schema"],&schema)
    var scope map[string]string;_ = json.Unmarshal(packet["scope_identity"],&scope)
    expected:=map[string]string{"runtime_root":in.Binding.RuntimeRoot,"physical_scope":in.Binding.PhysicalScope,"vm_id":in.Binding.VMID,
        "guest_scope":"/var/lib/anas-mail-go-test-"+strings.TrimPrefix(in.Binding.VMID,"anas-mail-lab-")}
    if schema!="anas.mail-normal40-original-clock-input/v1"||!reflect.DeepEqual(scope,expected){return c,cap,fail("original-clock-scope")}
    capRef,e:=copyValue(packet["original_guest_cap"],&cap);if e!=nil{return c,cap,e}
    var ready map[string]json.RawMessage
    readyRef,e:=copyValue(packet["ready"],&ready);if e!=nil{return c,cap,e}
    if readyRef!=in.OriginalReady||readyRef.Path!=filepath.Join(in.Binding.RuntimeRoot,"ready.json")||
        capRef!=c.ClockRefs["original_guest_cap"]||readyRef!=c.ClockRefs["ready"]||
        !reflect.DeepEqual(cap.ScopeIdentity,expected)||!reflect.DeepEqual(cap.GuestDomain,c.Domain)||
        cap.Schema!="anas.original-physical-lease-guest-cap/v1"||!cap.HardDeadlineUnixIsProvenanceOnly||cap.UnconditionalProgressProved||
        c.Role!="guest"||c.WallClockUsedForAdmission||c.CapOrOriginRefreshed||
        !finite(c.AbsoluteCapMonotonic)||c.AbsoluteCapMonotonic!=cap.GuestLeaseCapMonotonic||c.WallDeadlineUnix!=cap.HardDeadlineUnix{
        return c,cap,fail("original-guest-cap-and-observation-join")
    }
    deadline,e:=time.Parse(time.RFC3339Nano,in.Binding.HardDeadlineUTC)
    if e!=nil||math.Abs(float64(deadline.UnixNano())/1e9-cap.HardDeadlineUnix)>0.00001{return c,cap,fail("wall-deadline-provenance-only")}
    return c,cap,nil
}
func within(path,root string) bool {
    r,e:=filepath.Rel(root,path);return e==nil&&r!=".."&&!strings.HasPrefix(r,".."+string(filepath.Separator))&&!filepath.IsAbs(r)
}
func inspectOriginalContainer(in inputRecord) error {
    var fixture struct{ VMID string `json:"vm_id"`; Scope string `json:"scope"`; Workspace string `json:"workspace"`; Images map[string]string `json:"images"` }
    if e:=decodeRef(in.Fixture,in.OriginalPrivateCopies,&fixture,false);e!=nil{return e}
    var row struct{
        ID string `json:"Id"`;Image string `json:"Image"`
        Config struct{Hostname string;Env []string}
        Mounts []struct{Type,Source,Destination string}
        State struct{Running bool}
    }
    if e:=decodeRef(in.OriginalContainerInspection,in.OriginalPrivateCopies,&row,false);e!=nil{return e}
    hostname,e:=os.Hostname()
    scope:="/var/lib/anas-mail-go-test-"+strings.TrimPrefix(in.Binding.VMID,"anas-mail-lab-")
    if e!=nil||hostname!=row.Config.Hostname||!shaPattern.MatchString(row.ID)||row.Image!=fixture.Images["mail"]||
        !row.State.Running||fixture.VMID!=in.Binding.VMID||fixture.Scope!=scope||!within(fixture.Workspace,scope){
        return fail("same-original-Mail-container-required")
    }
    env:=map[string]string{}
    for _,v:=range row.Config.Env{
        k,value,ok:=strings.Cut(v,"=");if !ok{continue}
        if _,exists:=env[k];exists{return fail("original-container-environment-ambiguous")}
        env[k]=value
    }
    for _,k:=range []string{"MAIL_IDENTITY_CONFIG","MAIL_DB_HOST","MAIL_DB_PORT","MAIL_DB_NAME","MAIL_DB_USERNAME","MAIL_DB_PASSWORD"}{
        if env[k]==""||env[k]!=os.Getenv(k){return fail("original-Mail-container-environment-changed")}
    }
    if in.Action=="publication"{
        for _,k:=range []string{"MAIL_SERVICE_API_URL","MAIL_SERVICE_API_WORKSPACE","MAIL_SERVICE_API_TOKEN_FILE","MAIL_SERVICE_API_SOCKET_FILE"}{
            if env[k]!=os.Getenv(k)||(k!="MAIL_SERVICE_API_SOCKET_FILE"&&env[k]==""){
                return fail("original-Core-service-container-environment-changed")
            }
        }
    }
    configPath:=os.Getenv("MAIL_IDENTITY_CONFIG");matched:=0
    for _,m:=range row.Mounts{
        if m.Type=="bind"&&within(configPath,m.Destination)&&within(m.Source,fixture.Workspace){matched++}
    }
    if matched!=1{return fail("original-identity-configuration-mount-required")}
    return nil
}
func writeOnce(dir,name string,value any) (fileRef,error) {
    p:=filepath.Join(dir,name);raw,e:=json.MarshalIndent(value,"","  ");if e!=nil{return fileRef{},fail("observation-encoding")}
    raw=append(raw,'\n')
    f,e:=os.OpenFile(p,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600);if e!=nil{return fileRef{},fail("fresh-original-output-required")}
    if _,e=f.Write(raw);e==nil{e=f.Sync()};closeErr:=f.Close()
    if e!=nil||closeErr!=nil{return fileRef{},fail("original-output-publication")}
    return actualRef(p,true)
}
func observedBudget(in inputRecord) (float64,error) {
    var budget struct{
        ClockOnly bool `json:"clock_only"`
        LeaseContainedBound float64 `json:"lease_contained_bound_seconds"`
        Passed bool `json:"passed"`
        CompleteOriginalWholeBound bool `json:"complete_original_whole_bound"`
        UnknownTerms []json.RawMessage `json:"unknown_terms"`
        NormalCloseSeconds int `json:"normal_close_seconds"`
        PostReleaseSeconds int `json:"separate_post_release_seconds"`
        ProducerWindows map[string]struct{
            Binding scopeBinding `json:"binding"`
            WallBudgetSeconds float64 `json:"wall_budget_seconds"`
            CompleteOriginalWallBound bool `json:"complete_original_wall_bound"`
            UnknownTerms []json.RawMessage `json:"unknown_terms"`
            SourceBasis map[string]fileRef `json:"source_basis"`
        } `json:"producer_capture_windows"`
    }
    if e:=decodeRef(in.WholeBudgetReview,in.OriginalPrivateCopies,&budget,false);e!=nil{return 0,e}
    key:=map[string]string{"directory":"current_directory","publication":"current_publication","outbound_lookup":"outbound_lookup"}[in.Action]
    w,ok:=budget.ProducerWindows[key+"."+in.Phase]
    if !ok||budget.ClockOnly||!finite(budget.LeaseContainedBound)||budget.LeaseContainedBound<=0||budget.LeaseContainedBound>14400||
        !budget.Passed||!budget.CompleteOriginalWholeBound||budget.UnknownTerms==nil||len(budget.UnknownTerms)!=0||
        budget.NormalCloseSeconds!=1945||budget.PostReleaseSeconds!=450||w.Binding!=in.Binding||
        !w.CompleteOriginalWallBound||w.UnknownTerms==nil||len(w.UnknownTerms)!=0||!finite(w.WallBudgetSeconds)||w.WallBudgetSeconds<=0||
        !reflect.DeepEqual(w.SourceBasis,sourceBasis){return 0,fail("same-complete-original-directory-budget-required")}
    return w.WallBudgetSeconds,nil
}
func run(args []string) error {
    if !FINAL_INPUTS_FROZEN||!WHOLE_SCENARIO_BUDGET_APPROVED||!RUNTIME_AUTHORIZED{return fail("SOURCE_ONLY_FALSE_RUNTIME_BLOCKED")}
    flags:=flag.NewFlagSet("original-directory-observer",flag.ContinueOnError);flags.SetOutput(io.Discard)
    inputPath:=flags.String("inputs","","");inputSHA:=flags.String("inputs-sha256","","")
    admissionPath:=flags.String("admission","","");admissionSHA:=flags.String("admission-sha256","","")
    if flags.Parse(args)!=nil||flags.NArg()!=0{return fail("exact-original-arguments-required")}
    inputRef,e:=actualRef(*inputPath,true);if e!=nil||inputRef.SHA256!=*inputSHA{return fail("original-input-pin")}
    admissionRef,e:=actualRef(*admissionPath,true);if e!=nil||admissionRef.SHA256!=*admissionSHA{return fail("original-admission-pin")}
    var in inputRecord;var adm admissionRecord
    if e=decodeRef(inputRef,nil,&in,true);e!=nil{return e}
    if e=decodeRef(admissionRef,nil,&adm,true);e!=nil{return e}
    if (in.Action!="directory"&&in.Action!="publication"&&in.Action!="outbound_lookup")||in.Schema!="anas.mail-R062-current-directory-input/v1"||in.Status!="ACTUAL_BOUND"||
        (in.Phase!="before"&&in.Phase!="after")||!reflect.DeepEqual(in.SourceBasis,sourceBasis){return fail("actual-original-directory-input")}
    for _,p:=range in.OriginalPrivateCopies{if _,e=readRef(p.Original,in.OriginalPrivateCopies);e!=nil{return e}}
    exe,e:=os.Executable();if e!=nil{return fail("original-binary-unavailable")};exe,e=filepath.EvalSymlinks(exe);if e!=nil{return fail("original-binary-unavailable")}
    binary,e:=actualRef(exe,false);if e!=nil{return e}
    if adm.Schema!="anas.root-R062-current-directory-admission/v1"||adm.Issuer!="/root"||!adm.Passed||adm.SourceOnly||!adm.RuntimeAuthorized||
        adm.Action!=in.Action||adm.Binding!=in.Binding||adm.Phase!=in.Phase||adm.Inputs!=inputRef||adm.Binary!=binary||
        adm.PrivateWorkPackage!=in.PrivateWorkPackage||adm.VerificationAuthorization!=in.VerificationAuthorization||
        adm.WholeBudgetReview!=in.WholeBudgetReview||adm.OriginalGuestClock!=in.OriginalGuestClock||
        adm.OriginalClockObservation!=in.OriginalClockObservation||adm.OriginalContainerInspection!=in.OriginalContainerInspection||
        !reflect.DeepEqual(adm.OriginalPrivateCopies,in.OriginalPrivateCopies)||!adm.WholeClockQualificationExternal{
        return fail("actual-root-original-directory-admission")
    }
    for _,r:=range []fileRef{adm.SourceManifest,adm.SourceReview,adm.OriginalBuildRecord,in.Binding.OriginalOwner,in.Binding.NormalClose}{
        if _,e=readRef(r,in.OriginalPrivateCopies);e!=nil{return e}
    }
    var driver map[string]json.RawMessage
    if e=decodeRef(in.DriverInputs,in.OriginalPrivateCopies,&driver,false);e!=nil{return e}
    var driverSchema,driverStatus string
    var lease,closeSeconds,post int
    if json.Unmarshal(driver["schema"],&driverSchema)!=nil||driverSchema!="anas.mail-R062-complete-switch-input/v1"||
        json.Unmarshal(driver["status"],&driverStatus)!=nil||driverStatus!="ACTUAL_BOUND"||
        json.Unmarshal(driver["lease_seconds"],&lease)!=nil||lease!=14400||
        json.Unmarshal(driver["normal_close_seconds"],&closeSeconds)!=nil||closeSeconds!=1945||
        json.Unmarshal(driver["post_release_seconds"],&post)!=nil||post!=450{return fail("original-driver-caps-and-status")}
    bindingRaw,_:=json.Marshal(in.Binding);var bindingMap map[string]json.RawMessage;_ =json.Unmarshal(bindingRaw,&bindingMap)
    for k,want:=range bindingMap{
        var a,b any
        if json.Unmarshal(want,&a)!=nil||json.Unmarshal(driver[k],&b)!=nil||!reflect.DeepEqual(a,b){return fail("original-driver-directory-binding")}
    }
    var selected,controls []anchor
    if decode(driver["selected"],&selected,true)!=nil||decode(driver["unselected_controls"],&controls,true)!=nil{return fail("original-driver-address-selection")}
    all,e:=validateSelection(selected,controls);if e!=nil{return e}
    if e=inspectOriginalContainer(in);e!=nil{return e}
    c,cap,e:=clockFromOriginal(in);if e!=nil{return e}
    wall,e:=observedBudget(in);if e!=nil{return e}
    started,e:=currentGuestMonotonic(cap.GuestDomain);if e!=nil{return e}
    if started<cap.GuestSampleMonotonic||!finite(wall)||cap.GuestLeaseCapMonotonic-started<=wall+1945{return fail("original-guest-complete-window-unavailable")}
    ctx,cancel:=signal.NotifyContext(context.Background(),syscall.SIGTERM,syscall.SIGINT);defer cancel()
    // Ordinary command bound, contained within the unchanged original lease.
    ctx,stop:=context.WithTimeout(ctx,time.Duration(math.Floor(wall*1e9)));defer stop()
    if in.Action=="outbound_lookup"{return observeOutboundLookup(ctx,in,inputRef,admissionRef,driver,all,c,cap,started,wall)}
    configPath:=os.Getenv("MAIL_IDENTITY_CONFIG")
    configRaw,e:=privateRead(configPath,65536);if e!=nil{return e};defer clear(configRaw)
    var cfg loginConfiguration
    if e=decode(configRaw,&cfg,false);e!=nil{return e}
    nativeInbound,e:=nativeInboundProjection(cfg);if e!=nil{return e}
    caRaw,e:=boundedOriginalRead(cfg.CAFile,4<<20);if e!=nil||len(caRaw)>4<<20{return fail("original-Mail-CA-unavailable")}
    roots:=x509.NewCertPool();if !roots.AppendCertsFromPEM(caRaw){return fail("original-Mail-CA-invalid")}
    trust:=&tls.Config{MinVersion:tls.VersionTLS12,RootCAs:roots}
    stableConfiguration:=func()error{
        finalConfig,e:=privateRead(configPath,65536)
        if e!=nil||!bytes.Equal(finalConfig,configRaw){return fail("original-Mail-identity-configuration-changed")};clear(finalConfig)
        finalCA,e:=boundedOriginalRead(cfg.CAFile,4<<20)
        if e!=nil||!bytes.Equal(finalCA,caRaw){return fail("original-Mail-CA-changed")};clear(finalCA)
        return nil
    }
    if in.Action=="publication"{return observePublications(ctx,in,inputRef,admissionRef,cfg,trust,cap,started,wall,stableConfiguration)}
    db,e:=databaseFromOriginalEnvironment();if e!=nil{return e};defer db.Close()
    groups,e:=observeGroups(ctx,db);if e!=nil{return e}
    var inventory struct{PGEpoch time.Time `json:"pg_epoch"`;Binding scopeBinding `json:"binding"`;Phase string `json:"phase"`}
    if e=decodeRef(in.OriginalInventory,in.OriginalPrivateCopies,&inventory,false);e!=nil{return e}
    if inventory.Binding!=in.Binding||inventory.Phase!=in.Phase||!inventory.PGEpoch.Equal(groups.PGEpoch){return fail("original-PG-inventory-and-group-epoch")}
    directoryConfig,e:=bindGroups(cfg,groups.Rows);if e!=nil{return e}
    directory,e:=identity.NewDirectory(directoryConfig,trust);if e!=nil{return fail("current-production-Directory-constructor")}
    if !canonical(filepath.Dir(in.OutputDirectory)){return fail("canonical-output-parent-required")}
    parent,e:=os.Stat(filepath.Dir(in.OutputDirectory))
    if e!=nil||!parent.IsDir()||parent.Mode().Perm()!=0700{return fail("private-output-parent-required")}
    if e=os.Mkdir(in.OutputDirectory,0700);e!=nil{return fail("fresh-original-output-directory-required")}
    groupRef,e:=writeOnce(in.OutputDirectory,"original-PG-admission-groups.json",groups);if e!=nil{return e}
    beganUTC:=time.Now().UTC()
    boxes,e:=observeMailboxes(ctx,directory,all);if e!=nil{return e}
    finishedUTC:=time.Now().UTC()
    if e=stableConfiguration();e!=nil{return e}
    finish:=func()error{
        now,e:=currentGuestMonotonic(cap.GuestDomain)
        if e!=nil||ctx.Err()!=nil||now<started||now-started>wall||cap.GuestLeaseCapMonotonic-now<=1945{return fail("original-directory-window-exhausted")}
        return nil
    }
    if e=finish();e!=nil{return e}
    output:=map[string]any{
        "schema":"anas.mail-R062-current-directory-observation/v1","binding":in.Binding,"phase":in.Phase,"inputs":inputRef,
        "source_basis":sourceBasis,"driver_inputs":in.DriverInputs,"mailboxes":boxes,"observed_started_utc":beganUTC,"observed_finished_utc":finishedUTC,
        "receiving_configuration_only":true,"administrator_or_session_authorized":false,"configuration_stable":true,
        "native_inbound":nativeInbound,
        "original_PG_admission_groups":groupRef,"original_inventory":in.OriginalInventory,"original_container_inspection":in.OriginalContainerInspection,
        "whole_budget_review":in.WholeBudgetReview,"original_root_admission":admissionRef,
        "original_guest_clock":in.OriginalGuestClock,"original_clock_observation":in.OriginalClockObservation,
        "original_ready":in.OriginalReady,"original_clock_refs":c.ClockRefs,"absolute_cap_monotonic":cap.GuestLeaseCapMonotonic,
        "source_only":false,"runtime_observation_only":true,"whole_clock_qualification_external":true,
        "root_qualification_created":false,"whole_R062_passed":nil,
    }
    ref,e:=writeOnce(in.OutputDirectory,"directory-observation.json",output);if e!=nil{return e}
    if e=finish();e!=nil{return e}
    if e=json.NewEncoder(os.Stdout).Encode(map[string]any{"observation":ref,"root_qualification_created":false,"whole_R062_passed":nil});e!=nil{return fail("original-directory-stdout-publication")}
    return finish()
}
func main(){
    if e:=run(os.Args[1:]);e!=nil{
        // Closed reasons only: never emit LDAP/PG/provider errors or secrets.
        fmt.Fprintln(os.Stderr,e.Error());os.Exit(2)
    }
}
