package main

import (
    "context"
    "crypto/sha256"
    "encoding/base64"
    "encoding/hex"
    "encoding/json"
    "os"
    "path/filepath"
    "reflect"
    "testing"

    "github.com/anas-project/ANAS/modules/mail/identity"
    "github.com/anas-project/ANAS/modules/mail/dms"
)

const testOwner = "11111111-1111-4111-8111-111111111111"
const testBox = "22222222-2222-4222-8222-222222222222"
const testClaimA = "33333333-3333-4333-8333-333333333333"
const testClaimB = "44444444-4444-4444-8444-444444444444"
const testGroup = "55555555-5555-4555-8555-555555555555"

type frozenDirectory struct { boxes map[string]identity.MailboxResource; calls []string; err error }
func (f *frozenDirectory) MailboxConfiguration(_ context.Context, owner,id string) (identity.MailboxResource,error) {
    f.calls=append(f.calls,owner+"/"+id)
    return f.boxes[id],f.err
}
func testSelection() ([]anchor,[]anchor) {
    return []anchor{{"a@example.test",testBox,testOwner,testClaimA}},[]anchor{{"b@example.test",testBox,testOwner,testClaimB}}
}
func testDirectory() *frozenDirectory {
    return &frozenDirectory{boxes:map[string]identity.MailboxResource{testBox:{
        ID:testBox,OwnerAnchor:testOwner,State:"active",Version:testGroup,OperationState:"complete",
        Addresses:[]identity.AddressResource{
            {Address:"a@example.test",Kind:"primary",State:"active",Version:testClaimA,OperationState:"complete"},
            {Address:"b@example.test",Kind:"alias",State:"active",Version:testClaimB,OperationState:"complete"},
            {Address:"retired@example.test",Kind:"alias",State:"retained",Version:testOwner,OperationState:"complete"},
        },
    }}}
}
func exactTestRef(path string,raw []byte) fileRef {
    h:=sha256.Sum256(raw);return fileRef{path,hex.EncodeToString(h[:]),int64(len(raw))}
}
func originalFile(t *testing.T,dir,name string,value any) fileRef {
    t.Helper();raw,e:=json.Marshal(value);if e!=nil{t.Fatal(e)}
    path:=filepath.Join(dir,name);if e=os.WriteFile(path,raw,0600);e!=nil{t.Fatal(e)}
    return exactTestRef(path,raw)
}
func privateTestDir(t *testing.T) string {
    t.Helper();dir:=t.TempDir();dir,e:=filepath.EvalSymlinks(dir);if e!=nil{t.Fatal(e)}
    if e=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
    return dir
}
func TestDirectoryPreservesActualPerClaimVersionsAndRetainedRawDTO(t *testing.T) {
    s,c:=testSelection();all,e:=validateSelection(s,c);if e!=nil{t.Fatal(e)}
    d:=testDirectory();boxes,e:=observeMailboxes(context.Background(),d,all)
    if e!=nil{t.Fatal(e)}
    if len(d.calls)!=1||len(boxes)!=1||len(boxes[0].Addresses)!=3{t.Fatalf("original MailboxConfiguration result not preserved: %#v",boxes)}
    if boxes[0].Addresses[0].Version==boxes[0].Version||boxes[0].Addresses[1].Version==boxes[0].Version||
        boxes[0].Addresses[0].Version==boxes[0].Addresses[1].Version{t.Fatal("per-claim versions were replaced by aggregate version")}
    if boxes[0].Addresses[2].State!="retained"{t.Fatal("retained original was discarded")}
}
func TestDirectoryRejectsChangedClaimDespiteUnchangedMailboxVersion(t *testing.T) {
    s,c:=testSelection();all,_:=validateSelection(s,c);d:=testDirectory()
    box:=d.boxes[testBox];box.Addresses[1].Version=testClaimA;d.boxes[testBox]=box
    if _,e:=observeMailboxes(context.Background(),d,all);e==nil{t.Fatal("stale claim accepted")}
}
func TestDirectoryRejectsRetiredSelectedClaimAndDifferentOwner(t *testing.T) {
    s,c:=testSelection();all,_:=validateSelection(s,c)
    for _,change:=range []func(*identity.MailboxResource){
        func(b *identity.MailboxResource){b.Addresses[0].State="retained"},
        func(b *identity.MailboxResource){b.OwnerAnchor=testGroup},
        func(b *identity.MailboxResource){b.OperationState="pending"},
    } {
        d:=testDirectory();b:=d.boxes[testBox];change(&b);d.boxes[testBox]=b
        if _,e:=observeMailboxes(context.Background(),d,all);e==nil{t.Fatal("changed receiving authority accepted")}
    }
}
func TestDirectoryRequiresPersistedGroupPinAndNeverRebindsDN(t *testing.T) {
    cfg:=loginConfiguration{Directory:identity.DirectoryConfig{GroupsDN:"OU=Groups,DC=example,DC=test"},AdmissionGroups:[]groupBinding{{Role:"administrator",DN:"CN=Original,OU=Groups,DC=example,DC=test"}}}
    if _,e:=bindGroups(cfg,nil);e==nil{t.Fatal("missing durable pin accepted")}
    actual,e:=bindGroups(cfg,[]groupRow{{Role:"administrator",Anchor:testGroup}})
    if e!=nil{t.Fatal(e)}
    if !reflect.DeepEqual(actual.AllowGroups,[]identity.Group{{DN:cfg.AdmissionGroups[0].DN,Anchor:testGroup}}){t.Fatal("saved anchor changed")}
    if len(cfg.Directory.AllowGroups)!=0{t.Fatal("input configuration mutated")}
}
func TestDirectoryRejectsConflictingPersistedPinsAndMixedGroupInputs(t *testing.T) {
    cfg:=loginConfiguration{Directory:identity.DirectoryConfig{GroupsDN:"OU=Groups,DC=example,DC=test"},AdmissionGroups:[]groupBinding{{Role:"administrator",DN:"CN=Admin,OU=Groups,DC=example,DC=test"}}}
    for _,pins:=range [][]groupRow{
        {{Role:"administrator",Anchor:testGroup},{Role:"administrator",Anchor:testOwner}},
        {{Role:"unknown",Anchor:testGroup}},
    }{if _,e:=bindGroups(cfg,pins);e==nil{t.Fatal("ambiguous group pin accepted")}}
    cfg.Directory.AllowGroups=[]identity.Group{{DN:"CN=Other,OU=Groups,DC=example,DC=test",Anchor:testOwner}}
    if _,e:=bindGroups(cfg,[]groupRow{{Role:"administrator",Anchor:testGroup}});e==nil{t.Fatal("two sources of group binding accepted")}
}
func TestDirectorySelectionRejectsDuplicateCrossRoleAndMailboxOwnerConflict(t *testing.T) {
    s,c:=testSelection();c[0].Address=s[0].Address
    if _,e:=validateSelection(s,c);e==nil{t.Fatal("duplicate selected/control accepted")}
    s,c=testSelection();c[0].OwnerAnchor=testGroup
    if _,e:=validateSelection(s,c);e==nil{t.Fatal("mailbox owner conflict accepted")}
}
func TestDirectoryPrivateCopyPreservesOriginalRefAndRejectsConflict(t *testing.T) {
    dir:=privateTestDir(t);local:=originalFile(t,dir,"copy.json",map[string]any{"actual":"original"})
    original:=local;original.Path="/original/other-machine/observation.json"
    copies:=[]originalCopy{{Original:original,Local:local}}
    saved:=original;raw,e:=readRef(original,copies);if e!=nil{t.Fatal(e)}
    if original!=saved||!refBytes(saved,raw){t.Fatal("original FileRef was rewritten")}
    bad:=original;bad.SHA256=string(make([]byte,64))
    if _,e=readRef(bad,copies);e==nil{t.Fatal("unjoined reference accepted")}
    if _,e=readRef(original,append(copies,copies[0]));e==nil{t.Fatal("ambiguous transfer accepted")}
}
func TestDirectoryPrivateCopyRejectsPermissionsAndSymlinks(t *testing.T) {
    dir:=privateTestDir(t);local:=originalFile(t,dir,"copy.json",map[string]any{"actual":true})
    original:=local;original.Path="/original/observation.json"
    copies:=[]originalCopy{{Original:original,Local:local}}
    if e:=os.Chmod(local.Path,0644);e!=nil{t.Fatal(e)}
    if _,e:=readRef(original,copies);e==nil{t.Fatal("public private copy accepted")}
    if e:=os.Chmod(local.Path,0600);e!=nil{t.Fatal(e)}
    link:=filepath.Join(dir,"alias.json");if e:=os.Symlink(local.Path,link);e!=nil{t.Fatal(e)}
    copies[0].Local.Path=link
    if _,e:=readRef(original,copies);e==nil{t.Fatal("symlink private copy accepted")}
}
func TestDirectoryRejectsDuplicateJSONAndUnreviewedInputFields(t *testing.T) {
    var in inputRecord
    if decode([]byte("{\"schema\":\"x\",\"schema\":\"y\"}"),&in,true)==nil{t.Fatal("duplicate JSON accepted")}
    if decode([]byte("{\"schema\":\"x\",\"runtime_override\":true}"),&in,true)==nil{t.Fatal("extra input accepted")}
}
func TestDirectoryOriginalClockCapJoinsExactCopiedBytes(t *testing.T) {
    dir:=privateTestDir(t)
    scope:=map[string]string{"runtime_root":"/original/mac/runtime","physical_scope":"/original/physical","vm_id":"anas-mail-lab-123456789abc","guest_scope":"/var/lib/anas-mail-go-test-123456789abc"}
    domain:=map[string]any{"platform":"linux","test_fixture_only":true}
    cap:=guestCap{Schema:"anas.original-physical-lease-guest-cap/v1",ScopeIdentity:scope,GuestDomain:domain,
        GuestLeaseCapMonotonic:9000,GuestSampleMonotonic:100,HardDeadlineUnix:1795305600,HardDeadlineUnixIsProvenanceOnly:true}
    raw,_:=json.Marshal(cap);capRef:=exactTestRef("/original/guest-cap.json",raw)
    readyRaw:=[]byte("{}");readyRef:=exactTestRef("/original/mac/runtime/ready.json",readyRaw)
    packet:=map[string]any{"schema":"anas.mail-normal40-original-clock-input/v1","scope_identity":scope,
        "original_guest_cap":copiedValue{capRef,base64.StdEncoding.EncodeToString(raw)},
        "ready":copiedValue{readyRef,base64.StdEncoding.EncodeToString(readyRaw)}}
    packetRef:=originalFile(t,dir,"clock-packet.json",packet)
    clock:=guestClock{AbsoluteCapMonotonic:9000,Domain:domain,ClockRefs:map[string]fileRef{"original_guest_cap":capRef,"ready":readyRef},Role:"guest",WallDeadlineUnix:1795305600}
    clockRef:=originalFile(t,dir,"clock-observation.json",clock)
    in:=inputRecord{Binding:scopeBinding{RuntimeRoot:scope["runtime_root"],PhysicalScope:scope["physical_scope"],VMID:scope["vm_id"],HardDeadlineUTC:"2026-11-22T00:00:00Z"},OriginalReady:readyRef,OriginalGuestClock:packetRef,OriginalClockObservation:clockRef}
    if _,_,e:=clockFromOriginal(in);e!=nil{t.Fatal(e)}
    clock.AbsoluteCapMonotonic=9001;in.OriginalClockObservation=originalFile(t,dir,"bad-clock.json",clock)
    if _,_,e:=clockFromOriginal(in);e==nil{t.Fatal("refreshed cap accepted")}
    // This pure join fixture is not a current-domain or outer qualification.
}
func TestDirectoryDisabledCLIStopsBeforeArgumentOrCredentialRead(t *testing.T) {
    if FINAL_INPUTS_FROZEN||WHOLE_SCENARIO_BUDGET_APPROVED||RUNTIME_AUTHORIZED{t.Fatal("review source enabled")}
    if e:=run([]string{"--inputs","/does/not/exist"});e==nil||e.Error()!="SOURCE_ONLY_FALSE_RUNTIME_BLOCKED"{t.Fatalf("disabled runtime guard did not run first: %v",e)}
}

func TestDirectoryNativeInboundNilMeansNoAuthorityNotNoListener(t *testing.T) {
    projection,e:=nativeInboundProjection(loginConfiguration{AllowedDomains:[]string{"example.test"}})
    if e!=nil{t.Fatal(e)}
    if projection["public_listener_or_reachability_proved"]!=false{t.Fatal("nil native authority promoted to public listener proof")}
    parsed,ok:=projection["parsed"].(*dms.NativeInboundConfig)
    if !ok||parsed!=nil{t.Fatal("nil configuration changed")}
    if projection["source"]!="MAIL_IDENTITY_CONFIG.NativeInbound"{t.Fatal("outbound config substituted for native inbound")}
}
func TestDirectoryNativeInboundUsesProductionParserAndExactDomains(t *testing.T) {
    actual:=&dms.NativeInboundConfig{Schema:"anas.mail-native-admission-runtime/v1",Generation:testGroup,
        SMTPHost:"mail.example.test",SMTPDServices:[]string{"smtp/inet"},QueueRouteVersion:"protocol-login-target/v1",
        AdmissionVersion:"rcpt-eom-atomic/v1",MaxAdmissions:10,Domains:[]string{"example.test"}}
    cfg:=loginConfiguration{NativeInbound:actual,AllowedDomains:[]string{"example.test"}}
    projection,e:=nativeInboundProjection(cfg)
    if e!=nil{t.Fatal(e)}
    if !reflect.DeepEqual(projection["parsed"],actual){t.Fatal("protected NativeInbound DTO changed")}
    cfg.AllowedDomains=[]string{"other.test"}
    if _,e=nativeInboundProjection(cfg);e==nil{t.Fatal("native policy/domain mismatch accepted")}
}
