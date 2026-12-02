package main

import (
    "context"
    "encoding/json"
    "errors"
    "os"
    "path/filepath"
    "reflect"
    "strings"
    "testing"
    "time"

    "github.com/anas-project/ANAS/modules/mail/store"
)

const outboundTestOwner="11111111-1111-4111-8111-111111111111"
const outboundTestBox="22222222-2222-4222-8222-222222222222"
const outboundTestSession="33333333-3333-4333-8333-333333333333"
const outboundTestCredential="44444444-4444-4444-8444-444444444444"
const outboundTestSource="55555555-5555-4555-8555-555555555555"
const outboundTestMessage="66666666-6666-4666-8666-666666666666"
func outboundTestWork() outboundLoadedWork {
    return outboundLoadedWork{Work:outboundCredentialWorkPackage{
        Schema:"anas.mail-R062-original-outbound-credential-work-package/v1",Status:"ACTUAL_BOUND",
        Phase:"before",Purpose:"R062-outbound-single-submission",MessageID:"probe-one",
        CredentialID:outboundTestCredential,SessionID:outboundTestSession,MailboxID:outboundTestBox,
        OwnerAnchor:outboundTestOwner,AuthorizationEpoch:9,SMTPLogin:"sub_"+strings.Repeat("a",32),
        EnvelopeFrom:"sender@example.test",HeaderFrom:"sender@example.test",RecipientAddress:"receiver@example.test",
        SingleSubmission:true,AutomaticRetry:false,
    },Credentials:store.Credentials{SMTPToken:"smt_"+strings.Repeat("b",64),SMTPUsername:"sub_"+strings.Repeat("a",32)+"@mailboxes.anas.invalid",
        SessionID:outboundTestSession,MailboxID:outboundTestBox,Addresses:[]string{"sender@example.test"}}}
}
func outboundTestProjection() outboundAuthorizationProjection {
    w:=outboundTestWork().Work;now:=time.Date(2026,11,22,0,0,0,0,time.UTC)
    request:=strings.Repeat("c",32);queue:="ABCDEF12345"
    return outboundAuthorizationProjection{
        PGStartedAt:now.Add(-time.Hour),PGObservedAt:now,Snapshot:"100:101:",
        CredentialSubmissionCount:1,CredentialDeliveryCount:1,
        Credential:credentialProjection{w.CredentialID,w.SessionID,w.MailboxID,w.AuthorizationEpoch,w.SMTPLogin,now.Add(-time.Minute)},
        SMTPSubmission:smtpSubmissionProjection{request,queue,w.CredentialID,w.MailboxID,w.SessionID,w.EnvelopeFrom,w.HeaderFrom,now.Add(-time.Second)},
        OutboundDeliveryMessage:committedOutboundProjection{
            ID:outboundTestMessage,RequestID:request,CredentialID:w.CredentialID,OwnerAnchor:w.OwnerAnchor,
            MailboxID:w.MailboxID,SessionID:w.SessionID,AuthorizationEpoch:w.AuthorizationEpoch,SMTPLogin:w.SMTPLogin,
            QueueID:queue,Envelope:w.EnvelopeFrom,VisibleFrom:w.HeaderFrom,Recipients:[]string{w.RecipientAddress},
            AuthorizedAt:now.Add(-time.Second),Binding:store.OutboundDeliveryBinding{
                Schema:"anas.mail-native-delivery-binding/v1",SourceID:outboundTestSource,RequestID:request,
                QueueID:queue,SMTPLogin:w.SMTPLogin,Envelope:w.EnvelopeFrom,Recipients:[]string{w.RecipientAddress},CheckedAt:now,
            },
        },
    }
}
type outboundFakeAuthorization struct { values []outboundAuthorizationProjection; calls int }
func (f *outboundFakeAuthorization) Capture(_ context.Context,_ outboundLoadedWork) (outboundAuthorizationCapture,error) {
    if f.calls>=len(f.values){return outboundAuthorizationCapture{},errors.New("unexpected capture")}
    v:=f.values[f.calls];f.calls++;raw,_:=json.Marshal(v)
    return outboundAuthorizationCapture{raw,v},nil
}
type outboundFakeProof struct { lookups []store.OutboundDeliveryProofLookup; value store.OutboundDeliveryProof; err error }
func (f *outboundFakeProof) OutboundDeliveryProofForSubmission(_ context.Context,v store.OutboundDeliveryProofLookup) (store.OutboundDeliveryProof,error) {
    f.lookups=append(f.lookups,v);return f.value,f.err
}
func TestOutboundRequestIDComesFromUniqueCommittedRowAndExactProductionCall(t *testing.T) {
    w,row:=outboundTestWork(),outboundTestProjection()
    auth:=&outboundFakeAuthorization{values:[]outboundAuthorizationProjection{row,row}}
    p:=&outboundFakeProof{value:store.OutboundDeliveryProof{Found:true,Association:"bound",SourceID:outboundTestSource}}
    calls:=0
    lookup,proof,before,after,e:=captureOutboundProof(context.Background(),w,func()error{calls++;return nil},auth,p)
    if e!=nil{t.Fatal(e)}
    if calls!=2||auth.calls!=2||len(p.lookups)!=1||p.lookups[0]!=lookup.production()||
        lookup.RequestID!=row.SMTPSubmission.RequestID||lookup.CredentialID!=w.Work.CredentialID||
        !proof.Found||!reflect.DeepEqual(before.Raw,after.Raw){t.Fatal("original tuple/call/purpose boundaries changed")}
}
func TestOutboundRejectsZeroOrMultipleDedicatedCredentialUseBeforeProof(t *testing.T) {
    for _,change:=range []func(*outboundAuthorizationProjection){
        func(v *outboundAuthorizationProjection){v.CredentialSubmissionCount=0},
        func(v *outboundAuthorizationProjection){v.CredentialSubmissionCount=2},
        func(v *outboundAuthorizationProjection){v.CredentialDeliveryCount=0},
        func(v *outboundAuthorizationProjection){v.CredentialDeliveryCount=2},
    }{
        row:=outboundTestProjection();change(&row);a:=&outboundFakeAuthorization{values:[]outboundAuthorizationProjection{row}}
        p:=&outboundFakeProof{}
        if _,_,_,_,e:=captureOutboundProof(context.Background(),outboundTestWork(),func()error{return nil},a,p);e==nil{t.Fatal("non-single credential accepted")}
        if len(p.lookups)!=0{t.Fatal("proof read after non-single original submission")}
    }
}
func TestOutboundRejectsChangedServerRequestTupleWithoutQueueOrHeaderFallback(t *testing.T) {
    for _,change:=range []func(*outboundAuthorizationProjection){
        func(v *outboundAuthorizationProjection){v.SMTPSubmission.RequestID=strings.Repeat("d",32)},
        func(v *outboundAuthorizationProjection){v.OutboundDeliveryMessage.SessionID=outboundTestOwner},
        func(v *outboundAuthorizationProjection){v.OutboundDeliveryMessage.Binding.RequestID=strings.Repeat("d",32)},
        func(v *outboundAuthorizationProjection){v.Credential.SMTPLogin="sub_"+strings.Repeat("e",32)},
        func(v *outboundAuthorizationProjection){v.OutboundDeliveryMessage.Recipients=append(v.OutboundDeliveryMessage.Recipients,"another@example.test")},
    }{
        row:=outboundTestProjection();change(&row)
        if _,e:=lookupFromOriginalAuthorization(outboundTestWork(),row);e==nil{t.Fatal("different original identity accepted")}
    }
    row:=outboundTestProjection();row.SMTPSubmission.QueueID=strings.Repeat("A",64)
    row.OutboundDeliveryMessage.QueueID=row.SMTPSubmission.QueueID
    row.OutboundDeliveryMessage.Binding.QueueID=row.SMTPSubmission.QueueID
    if _,e:=lookupFromOriginalAuthorization(outboundTestWork(),row);e!=nil{t.Fatal("original 64-character queue cap shortened",e)}
}
func TestOutboundRefusesPostReadPurposeOrAuthorizationChange(t *testing.T) {
    before,after:=outboundTestProjection(),outboundTestProjection()
    after.OutboundDeliveryMessage.Binding.SourceID=outboundTestOwner
    a:=&outboundFakeAuthorization{values:[]outboundAuthorizationProjection{before,after}}
    p:=&outboundFakeProof{}
    if _,_,_,_,e:=captureOutboundProof(context.Background(),outboundTestWork(),func()error{return nil},a,p);e==nil{
        t.Fatal("changed committed authority accepted")}
    a=&outboundFakeAuthorization{values:[]outboundAuthorizationProjection{before,before}}
    calls:=0
    if _,_,_,_,e:=captureOutboundProof(context.Background(),outboundTestWork(),func()error{calls++;if calls==2{return errors.New("purpose revoked")};return nil},a,p);e==nil{
        t.Fatal("post-read purpose change accepted")}
}
func TestOutboundPrivateProjectionPreservesOriginalTerminalAndNoSecretDTO(t *testing.T) {
    now:=time.Date(2026,11,22,1,2,3,0,time.UTC);code:=250
    original:=store.OutboundDeliveryProof{Found:true,Association:"bound",SourceID:outboundTestSource,
        OccurrenceID:outboundTestMessage,Coverage:"continuous",NativeAcceptedAt:&now,
        Recipient:store.OutboundDeliveryRecipient{Ordinal:0,Address:"receiver@example.test",State:"upstream-accepted",
            SMTPCode:&code,NativeAt:&now}}
    raw,e:=json.Marshal(privateProofProjection(original));if e!=nil{t.Fatal(e)}
    var wire map[string]json.RawMessage;if e=json.Unmarshal(raw,&wire);e!=nil{t.Fatal(e)}
    if string(wire["found"])!="true"||len(wire["recipient"])==0||string(wire["native_accepted_at"])=="null"{t.Fatal("json:- fields lost")}
    for _,s:=range []string{"smtp_token","smtp_hash","access_token","refresh_token","smt_"}{
        if strings.Contains(string(raw),s){t.Fatal("private credential value published")}
    }
    zero:=privateProofProjection(store.OutboundDeliveryProof{})
    if zero.Found||zero.Association!=""||zero.NativeAcceptedAt!=nil{t.Fatal("not-found rewritten as success")}
}
func TestOutboundExactPurposeRejectsPhaseScopeAndRetryAndNeverAcceptsRequestIDInput(t *testing.T) {
    w:=outboundTestWork().Work;w.OriginalMessage=fileRef{"/original/frozen.eml",strings.Repeat("f",64),20}
    in:=inputRecord{Binding:w.Binding,DriverInputs:w.DriverInputs,Phase:"before"}
    f:=outboundFrozenMessage{MessageID:w.MessageID,Phase:w.Phase,MailboxID:w.MailboxID,OwnerAnchor:w.OwnerAnchor,
        EnvelopeFrom:w.EnvelopeFrom,HeaderFrom:w.HeaderFrom,RecipientAddress:w.RecipientAddress,OriginalSHA256:w.OriginalMessage.SHA256,OriginalBytes:20}
    selection:=map[string]string{w.MailboxID:w.OwnerAnchor}
    if e:=exactOutboundPurpose(w,in,f,selection);e!=nil{t.Fatal(e)}
    for _,size:=range []int64{(25<<20)+1,26<<20}{
        full,original:=f,w;full.OriginalBytes=size;original.OriginalMessage.Bytes=size
        if e:=exactOutboundPurpose(original,in,full,selection);e!=nil{t.Fatal("existing full MIME cap shortened",e)}
    }
    for _,change:=range []func(*outboundCredentialWorkPackage){
        func(v *outboundCredentialWorkPackage){v.Phase="after"},
        func(v *outboundCredentialWorkPackage){v.AutomaticRetry=true},
        func(v *outboundCredentialWorkPackage){v.SingleSubmission=false},
        func(v *outboundCredentialWorkPackage){v.OwnerAnchor=outboundTestSource},
        func(v *outboundCredentialWorkPackage){v.Purpose="reusable-send"},
    }{v:=w;change(&v);if exactOutboundPurpose(v,in,f,selection)==nil{t.Fatal("changed purpose accepted")}}
    var v outboundCredentialWorkPackage
    if decode([]byte("{\"request_id\":\""+strings.Repeat("c",32)+"\"}"),&v,true)==nil{t.Fatal("client supplied native request identifier accepted")}
}
func TestOutboundOriginalPGBytesArePreservedAndCannotOverwrite(t *testing.T) {
    dir:=t.TempDir();dir,e:=filepath.EvalSymlinks(dir);if e!=nil{t.Fatal(e)}
    if e=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
    raw:=[]byte("{ \"pg_original\" : [1,2] }")
    ref,e:=writeRawOutbound(dir,"original.json",raw);if e!=nil{t.Fatal(e)}
    actual,e:=os.ReadFile(ref.Path);if e!=nil||string(actual)!=string(raw){t.Fatal("original PG bytes rewritten")}
    if _,e=writeRawOutbound(dir,"original.json",raw);e==nil{t.Fatal("original overwritten")}
    if st,e:=os.Stat(ref.Path);e!=nil||st.Mode().Perm()!=0600{t.Fatal("private original permissions")}
}
func TestOutboundProofErrorsStayFailureAndHistoricSnapshotTimesDoNotBecomeNewLease(t *testing.T) {
    row:=outboundTestProjection();later:=row;later.PGObservedAt=row.PGObservedAt.Add(time.Minute);later.Snapshot="200:201:"
    if !sameCommittedAuthorization(row,later){t.Fatal("observation time incorrectly replaced immutable authority")}
    a:=&outboundFakeAuthorization{values:[]outboundAuthorizationProjection{row}}
    p:=&outboundFakeProof{err:errors.New("secret database URI")}
    _,_,_,_,e:=captureOutboundProof(context.Background(),outboundTestWork(),func()error{return nil},a,p)
    if e==nil||strings.Contains(e.Error(),"secret")||e.Error()!="original-private-outbound-proof-read"{t.Fatal("raw provider error or false success")}
    if e=run([]string{"--inputs","/does/not/exist"});e==nil||e.Error()!="SOURCE_ONLY_FALSE_RUNTIME_BLOCKED"{t.Fatal("disabled source performed work")}
}
func TestOutboundUsesActualServiceCredentialRealmAndDoesNotGrantCurrentAccess(t *testing.T) {
    value:=outboundTestWork()
    value.Credentials.Expires=time.Date(2025,1,1,0,0,0,0,time.UTC)
    if e:=validateOutboundCredential(value.Work,value.Credentials);e!=nil{t.Fatal("original immutable historic credential refused",e)}
    for _,change:=range []func(*store.Credentials){
        func(c *store.Credentials){c.SMTPUsername=value.Work.SMTPLogin},
        func(c *store.Credentials){c.SMTPUsername=value.Work.SMTPLogin+"@other.example"},
        func(c *store.Credentials){c.SessionID=outboundTestOwner},
        func(c *store.Credentials){c.SMTPToken="not-a-production-secret"},
    }{c:=value.Credentials;change(&c);if validateOutboundCredential(value.Work,c)==nil{t.Fatal("unrelated credential accepted")}}
}

