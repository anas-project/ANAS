package main

import (
    "bytes"
    "context"
    "crypto/sha256"
    "database/sql"
    "encoding/json"
    "fmt"
    "os"
    "path/filepath"
    "reflect"
    "regexp"
    "time"

    "github.com/anas-project/ANAS/modules/mail/store"
    "github.com/anas-project/ANAS/modules/mail/dms"
)

// RequestID is deliberately absent from the private work package. It is read
// from the one committed submission for this dedicated credential, never
// supplied by a client, inferred from a reply, or searched by header/time.
type outboundCredentialWorkPackage struct {
    Schema string `json:"schema"`
    Status string `json:"status"`
    Binding scopeBinding `json:"binding"`
    DriverInputs fileRef `json:"driver_inputs"`
    Phase string `json:"phase"`
    Purpose string `json:"purpose"`
    MessageID string `json:"message_id"`
    OriginalMessage fileRef `json:"original_message"`
    CredentialID string `json:"credential_id"`
    SessionID string `json:"session_id"`
    MailboxID string `json:"mailbox_id"`
    OwnerAnchor string `json:"owner_anchor"`
    AuthorizationEpoch int64 `json:"authorization_epoch"`
    SMTPLogin string `json:"smtp_login"`
    EnvelopeFrom string `json:"envelope_from"`
    HeaderFrom string `json:"header_from"`
    RecipientAddress string `json:"recipient_address"`
    OriginalCredentials fileRef `json:"original_credentials"`
    OriginalCredentialIssuance fileRef `json:"original_credential_issuance"`
    OriginalConsent fileRef `json:"original_consent"`
    SingleSubmission bool `json:"single_submission"`
    AutomaticRetry bool `json:"automatic_retry"`
}
type outboundLookupItem struct {
    CredentialWorkPackage fileRef `json:"credential_work_package"`
    OriginalAPIObservation fileRef `json:"original_API_observation"`
}
type outboundPrivateWorkPackage struct {
    Schema string `json:"schema"`
    Status string `json:"status"`
    Binding scopeBinding `json:"binding"`
    DriverInputs fileRef `json:"driver_inputs"`
    Phase string `json:"phase"`
    Purpose string `json:"purpose"`
    OutboundMessagesManifest fileRef `json:"outbound_messages_manifest"`
    Messages []outboundLookupItem `json:"messages"`
}
type outboundReadAuthorization struct {
    Schema string `json:"schema"`
    Issuer string `json:"issuer"`
    Binding scopeBinding `json:"binding"`
    DriverInputs fileRef `json:"driver_inputs"`
    Phase string `json:"phase"`
    Purpose string `json:"purpose"`
    ReadOnly bool `json:"read_only"`
    CredentialWorkPackages []fileRef `json:"credential_work_packages"`
    OriginalAdministratorEvidence fileRef `json:"original_administrator_evidence"`
}
type outboundFrozenMessage struct {
    MessageID string `json:"message_id"`
    Phase string `json:"phase"`
    MailboxID string `json:"mailbox_id"`
    OwnerAnchor string `json:"owner_anchor"`
    EnvelopeFrom string `json:"envelope_from"`
    HeaderFrom string `json:"header_from"`
    RecipientAddress string `json:"recipient_address"`
    OriginalSHA256 string `json:"original_sha256"`
    OriginalBytes int64 `json:"original_bytes"`
}
type outboundLoadedWork struct {
    Item outboundLookupItem
    Work outboundCredentialWorkPackage
    Credentials store.Credentials
}
type outboundLookupWire struct {
    CredentialID string `json:"credential_id"`
    RequestID string `json:"request_id"`
    OwnerAnchor string `json:"owner_anchor"`
    MailboxID string `json:"mailbox_id"`
    SessionID string `json:"session_id"`
    AuthorizationEpoch int64 `json:"authorization_epoch"`
    Envelope string `json:"envelope"`
    VisibleFrom string `json:"visible_from"`
    Recipient string `json:"recipient"`
}
func (v outboundLookupWire) production() store.OutboundDeliveryProofLookup {
    return store.OutboundDeliveryProofLookup{CredentialID:v.CredentialID,RequestID:v.RequestID,
        OwnerAnchor:v.OwnerAnchor,MailboxID:v.MailboxID,SessionID:v.SessionID,
        AuthorizationEpoch:v.AuthorizationEpoch,Envelope:v.Envelope,VisibleFrom:v.VisibleFrom,Recipient:v.Recipient}
}
type outboundProofWire struct {
    Found bool `json:"found"`
    Association string `json:"association"`
    SourceID string `json:"source_id"`
    OccurrenceID string `json:"occurrence_id"`
    Coverage string `json:"coverage"`
    Reason string `json:"reason"`
    NativeAcceptedAt *time.Time `json:"native_accepted_at"`
    NativeRemovedAt *time.Time `json:"native_removed_at"`
    BounceCreatedAt *time.Time `json:"bounce_created_at"`
    Recipient store.OutboundDeliveryRecipient `json:"recipient"`
}
func privateProofProjection(v store.OutboundDeliveryProof) outboundProofWire {
    return outboundProofWire{v.Found,v.Association,v.SourceID,v.OccurrenceID,v.Coverage,v.Reason,
        v.NativeAcceptedAt,v.NativeRemovedAt,v.BounceCreatedAt,v.Recipient}
}
type smtpSubmissionProjection struct {
    RequestID string `json:"request_id"`
    QueueID string `json:"queue_id"`
    CredentialID string `json:"credential_id"`
    MailboxID string `json:"mailbox_id"`
    SessionID string `json:"session_id"`
    Envelope string `json:"envelope"`
    VisibleFrom string `json:"visible_from"`
    AcceptedAt time.Time `json:"accepted_at"`
}
type committedOutboundProjection struct {
    ID string `json:"id"`
    RequestID string `json:"request_id"`
    CredentialID string `json:"credential_id"`
    OwnerAnchor string `json:"owner_anchor"`
    MailboxID string `json:"mailbox_id"`
    SessionID string `json:"session_id"`
    AuthorizationEpoch int64 `json:"authorization_epoch"`
    SMTPLogin string `json:"smtp_login"`
    QueueID string `json:"queue_id"`
    Envelope string `json:"envelope"`
    VisibleFrom string `json:"visible_from"`
    Recipients []string `json:"recipients"`
    AuthorizedAt time.Time `json:"authorized_at"`
    Binding store.OutboundDeliveryBinding `json:"binding"`
}
type credentialProjection struct {
    ID string `json:"id"`
    SessionID string `json:"session_id"`
    MailboxID string `json:"mailbox_id"`
    AuthorizationEpoch int64 `json:"authorization_epoch"`
    SMTPLogin string `json:"smtp_login"`
    CreatedAt time.Time `json:"created_at"`
}
type outboundAuthorizationProjection struct {
    PGStartedAt time.Time `json:"pg_started_at"`
    PGObservedAt time.Time `json:"pg_observed_at"`
    Snapshot string `json:"snapshot"`
    CredentialSubmissionCount int64 `json:"credential_submission_count"`
    CredentialDeliveryCount int64 `json:"credential_delivery_count"`
    Credential credentialProjection `json:"credential"`
    SMTPSubmission smtpSubmissionProjection `json:"smtp_submission"`
    OutboundDeliveryMessage committedOutboundProjection `json:"outbound_delivery_message"`
}
type outboundAuthorizationCapture struct { Raw []byte; Row outboundAuthorizationProjection }
type outboundAuthorizationReader interface {
    Capture(context.Context,outboundLoadedWork) (outboundAuthorizationCapture,error)
}
type outboundProofReader interface {
    OutboundDeliveryProofForSubmission(context.Context,store.OutboundDeliveryProofLookup) (store.OutboundDeliveryProof,error)
}

// No request-id, queue-id, Message-ID or time predicate is supplied. This fixed
// read consumes the committed dedicated credential and checks the complete
// frozen eight-field purpose. Cardinality is checked both over all uses of
// that credential and over the joined rows. smtp_hash is compared in PostgreSQL
// as a private parameter and is never selected, logged, or published.
const outboundAuthorizationQuery = `SELECT json_build_object(
 'pg_started_at',pg_postmaster_start_time(),'pg_observed_at',clock_timestamp(),
 'snapshot',txid_current_snapshot()::text,
 'credential_submission_count',(SELECT count(*) FROM mail.smtp_submission x WHERE x.credential_id=c.id),
 'credential_delivery_count',(SELECT count(*) FROM mail.outbound_delivery_message x WHERE x.credential_id=c.id),
 'credential',json_build_object('id',c.id,'session_id',c.session_id,'mailbox_id',c.mailbox_id,
   'authorization_epoch',c.authorization_epoch,'smtp_login',c.smtp_login,'created_at',c.created_at),
 'smtp_submission',to_jsonb(s),
 'outbound_delivery_message',json_build_object('id',m.id,'request_id',m.request_id,
   'credential_id',m.credential_id,'owner_anchor',m.owner_anchor,'mailbox_id',m.mailbox_id,
   'session_id',m.session_id,'authorization_epoch',m.authorization_epoch,'smtp_login',m.smtp_login,
   'queue_id',m.queue_id,'envelope',m.envelope,'visible_from',m.visible_from,'recipients',m.recipients,
   'authorized_at',m.authorized_at,'binding',m.binding))
 FROM mail.protocol_credential c
 JOIN mail.smtp_submission s ON s.credential_id=c.id
 JOIN mail.outbound_delivery_message m ON m.request_id=s.request_id AND m.credential_id=s.credential_id
 WHERE c.id=$1 AND m.owner_anchor=$2 AND c.mailbox_id=$3 AND c.session_id=$4
 AND c.authorization_epoch=$5 AND m.envelope=$6 AND m.visible_from=$7
 AND m.recipients=jsonb_build_array($8::text) AND c.smtp_login=$9 AND c.smtp_hash=$10
 AND m.mailbox_id=c.mailbox_id AND m.session_id=c.session_id AND m.authorization_epoch=c.authorization_epoch
 AND m.smtp_login=c.smtp_login AND s.mailbox_id=c.mailbox_id AND s.session_id=c.session_id
 AND s.queue_id=m.queue_id AND s.envelope=m.envelope AND s.visible_from=m.visible_from`
type outboundSQLReader struct { db *sql.DB }
func (r outboundSQLReader) Capture(ctx context.Context,v outboundLoadedWork) (outboundAuthorizationCapture,error) {
    var out outboundAuthorizationCapture
    w:=v.Work;digest:=sha256.Sum256([]byte(v.Credentials.SMTPToken));defer clear(digest[:])
    tx,e:=r.db.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelRepeatableRead,ReadOnly:true})
    if e!=nil{return out,fail("original-outbound-readonly-transaction")};defer tx.Rollback()
    rows,e:=tx.QueryContext(ctx,outboundAuthorizationQuery,w.CredentialID,w.OwnerAnchor,w.MailboxID,w.SessionID,
        w.AuthorizationEpoch,w.EnvelopeFrom,w.HeaderFrom,w.RecipientAddress,w.SMTPLogin,digest[:])
    if e!=nil{return out,fail("original-outbound-authorization-read")};defer rows.Close()
    count:=0
    for rows.Next(){
        count++;if count>1{return out,fail("dedicated-credential-has-multiple-original-submissions")}
        if e=rows.Scan(&out.Raw);e!=nil||len(out.Raw)==0||len(out.Raw)>65536{return out,fail("bounded-original-outbound-authorization-row")}
    }
    if e=rows.Err();e!=nil||count!=1{return out,fail("one-committed-original-outbound-submission-required")}
    if e=rows.Close();e!=nil{return out,fail("original-outbound-authorization-close")}
    if e=decode(out.Raw,&out.Row,true);e!=nil{return out,e}
    if _,e=lookupFromOriginalAuthorization(v,out.Row);e!=nil{return out,e}
    if e=tx.Commit();e!=nil{return out,fail("original-outbound-readonly-terminal")}
    return out,nil
}
var outboundRequestPattern=regexp.MustCompile("^[a-f0-9]{32}$")
var outboundSMTPLoginPattern=regexp.MustCompile("^sub_[a-f0-9]{32}$")
var outboundSMTPSecretPattern=regexp.MustCompile("^smt_[a-f0-9]{64}$")
var outboundQueuePattern=regexp.MustCompile("^[A-Za-z0-9]{5,64}$")
func lookupFromOriginalAuthorization(v outboundLoadedWork,p outboundAuthorizationProjection) (outboundLookupWire,error) {
    w,c,s,m:=v.Work,p.Credential,p.SMTPSubmission,p.OutboundDeliveryMessage
    b:=m.Binding
    if p.CredentialSubmissionCount!=1||p.CredentialDeliveryCount!=1||p.Snapshot==""||p.PGStartedAt.IsZero()||p.PGObservedAt.IsZero()||
        c.ID!=w.CredentialID||c.SessionID!=w.SessionID||c.MailboxID!=w.MailboxID||c.AuthorizationEpoch!=w.AuthorizationEpoch||
        c.SMTPLogin!=w.SMTPLogin||c.CreatedAt.IsZero()||s.AcceptedAt.IsZero()||!m.AuthorizedAt.Equal(s.AcceptedAt)||
        !outboundRequestPattern.MatchString(s.RequestID)||s.RequestID!=m.RequestID||s.CredentialID!=w.CredentialID||
        s.MailboxID!=w.MailboxID||s.SessionID!=w.SessionID||s.Envelope!=w.EnvelopeFrom||s.VisibleFrom!=w.HeaderFrom||
        !outboundQueuePattern.MatchString(s.QueueID)||s.QueueID=="NOQUEUE"||s.QueueID!=m.QueueID||
        !uuidPattern.MatchString(m.ID)||m.CredentialID!=w.CredentialID||m.OwnerAnchor!=w.OwnerAnchor||
        m.MailboxID!=w.MailboxID||m.SessionID!=w.SessionID||m.AuthorizationEpoch!=w.AuthorizationEpoch||m.SMTPLogin!=w.SMTPLogin||
        m.Envelope!=w.EnvelopeFrom||m.VisibleFrom!=w.HeaderFrom||!reflect.DeepEqual(m.Recipients,[]string{w.RecipientAddress})||
        b.Schema!="anas.mail-native-delivery-binding/v1"||b.RequestID!=s.RequestID||b.QueueID!=s.QueueID||
        b.SMTPLogin!=w.SMTPLogin||b.Envelope!=w.EnvelopeFrom||!reflect.DeepEqual(b.Recipients,m.Recipients)||
        !uuidPattern.MatchString(b.SourceID)||b.CheckedAt.IsZero(){
        return outboundLookupWire{},fail("exact-dedicated-original-authorization-join")
    }
    return outboundLookupWire{w.CredentialID,s.RequestID,w.OwnerAnchor,w.MailboxID,w.SessionID,
        w.AuthorizationEpoch,w.EnvelopeFrom,w.HeaderFrom,w.RecipientAddress},nil
}
func sameCommittedAuthorization(a,b outboundAuthorizationProjection) bool {
    return a.PGStartedAt.Equal(b.PGStartedAt)&&a.CredentialSubmissionCount==b.CredentialSubmissionCount&&
        a.CredentialDeliveryCount==b.CredentialDeliveryCount&&reflect.DeepEqual(a.Credential,b.Credential)&&
        reflect.DeepEqual(a.SMTPSubmission,b.SMTPSubmission)&&reflect.DeepEqual(a.OutboundDeliveryMessage,b.OutboundDeliveryMessage)
}
func exactOutboundPurpose(w outboundCredentialWorkPackage,in inputRecord,f outboundFrozenMessage,selected map[string]string) error {
    if w.Schema!="anas.mail-R062-original-outbound-credential-work-package/v1"||w.Status!="ACTUAL_BOUND"||
        w.Binding!=in.Binding||w.DriverInputs!=in.DriverInputs||w.Phase!=in.Phase||
        w.Purpose!="R062-outbound-single-submission"||!w.SingleSubmission||w.AutomaticRetry||
        !uuidPattern.MatchString(w.CredentialID)||!uuidPattern.MatchString(w.SessionID)||
        w.AuthorizationEpoch<1||!outboundSMTPLoginPattern.MatchString(w.SMTPLogin)||
        w.MessageID!=f.MessageID||w.MailboxID!=f.MailboxID||w.OwnerAnchor!=f.OwnerAnchor||
        selected[w.MailboxID]!=w.OwnerAnchor||w.EnvelopeFrom!=f.EnvelopeFrom||w.HeaderFrom!=f.HeaderFrom||
        w.RecipientAddress!=f.RecipientAddress||w.OriginalMessage.SHA256!=f.OriginalSHA256||
        w.OriginalMessage.Bytes!=f.OriginalBytes||f.OriginalBytes<1||f.OriginalBytes>26<<20{
        return fail("same-original-outbound-single-submission-purpose")
    }
    return nil
}
func validateOutboundCredential(w outboundCredentialWorkPackage,c store.Credentials) error {
    addresses:=map[string]bool{};for _,a:=range c.Addresses{addresses[a]=true}
    // The production service wireCredentials adds this exact DMS realm. The
    // stored immutable SMTP login remains bare and is checked by the SQL read.
    if !outboundSMTPSecretPattern.MatchString(c.SMTPToken)||c.SMTPUsername!=w.SMTPLogin+"@"+dms.ProtocolRealm||
        c.SessionID!=w.SessionID||c.MailboxID!=w.MailboxID||!addresses[w.EnvelopeFrom]||!addresses[w.HeaderFrom]{
        return fail("same-original-dedicated-SMTP-credential")}
    return nil
}
func loadOutboundWork(in inputRecord,driver map[string]json.RawMessage,all []anchor) ([]outboundLoadedWork,error) {
    var work outboundPrivateWorkPackage;var authorization outboundReadAuthorization;var manifestRef fileRef
    if e:=decode(driver["outbound_messages_manifest"],&manifestRef,true);e!=nil{return nil,e}
    if e:=decodeRef(in.PrivateWorkPackage,in.OriginalPrivateCopies,&work,true);e!=nil{return nil,e}
    if e:=decodeRef(in.VerificationAuthorization,in.OriginalPrivateCopies,&authorization,true);e!=nil{return nil,e}
    if work.Schema!="anas.mail-R062-original-outbound-private-work-package/v1"||work.Status!="ACTUAL_BOUND"||
        work.Binding!=in.Binding||work.DriverInputs!=in.DriverInputs||work.Phase!=in.Phase||
        work.Purpose!="R062-original-outbound-terminal-read"||work.OutboundMessagesManifest!=manifestRef||
        len(work.Messages)<1||len(work.Messages)>5000||authorization.Schema!="anas.root-R062-outbound-private-read-authorization/v1"||
        authorization.Issuer!="/root"||!authorization.ReadOnly||authorization.Binding!=in.Binding||
        authorization.DriverInputs!=in.DriverInputs||authorization.Phase!=in.Phase||authorization.Purpose!=work.Purpose||
        len(authorization.CredentialWorkPackages)!=len(work.Messages){return nil,fail("original-outbound-private-read-authorization")}
    if _,e:=readRef(authorization.OriginalAdministratorEvidence,in.OriginalPrivateCopies);e!=nil{return nil,e}
    var manifest struct {Schema string `json:"schema"`;Kind string `json:"kind"`;Messages []outboundFrozenMessage `json:"messages"`}
    if e:=decodeRef(manifestRef,in.OriginalPrivateCopies,&manifest,false);e!=nil{return nil,e}
    if manifest.Schema!="anas.mail-R062-frozen-message-manifest/v1"||manifest.Kind!="outbound-before-after"{
        return nil,fail("frozen-original-outbound-manifest")}
    selected:=map[string]string{};for _,a:=range all{selected[a.MailboxID]=a.OwnerAnchor}
    frozen:=map[string]outboundFrozenMessage{}
    for _,f:=range manifest.Messages{
        if f.Phase!=in.Phase{continue};key:=f.MessageID+"\x00"+f.RecipientAddress
        if _,ok:=frozen[key];ok{return nil,fail("duplicate-frozen-outbound-message")};frozen[key]=f
    }
    if len(frozen)!=len(work.Messages){return nil,fail("complete-frozen-outbound-private-work")}
    result:=make([]outboundLoadedWork,0,len(work.Messages));credentials,seen:=map[string]bool{},map[string]bool{}
    for i,item:=range work.Messages{
        if item.CredentialWorkPackage!=authorization.CredentialWorkPackages[i]{return nil,fail("exact-private-read-purpose-work-package")}
        var w outboundCredentialWorkPackage
        if e:=decodeRef(item.CredentialWorkPackage,in.OriginalPrivateCopies,&w,true);e!=nil{return nil,e}
        key:=w.MessageID+"\x00"+w.RecipientAddress;f,ok:=frozen[key]
        if !ok||seen[key]||credentials[w.CredentialID]{return nil,fail("one-dedicated-credential-per-original-message")}
        if e:=exactOutboundPurpose(w,in,f,selected);e!=nil{return nil,e}
        for _,r:=range []fileRef{w.OriginalMessage,w.OriginalCredentialIssuance,w.OriginalConsent,item.OriginalAPIObservation}{
            if _,e:=readRef(r,in.OriginalPrivateCopies);e!=nil{return nil,e}
        }
        var c store.Credentials
        raw,e:=readRef(w.OriginalCredentials,in.OriginalPrivateCopies);if e!=nil{return nil,e}
        e=decode(raw,&c,true);clear(raw);if e!=nil{return nil,e}
        if e=validateOutboundCredential(w,c);e!=nil{return nil,e}
        // A later expiry/revocation does not erase immutable authorization-time
        // evidence. This observer neither authenticates SMTP nor grants access.
        seen[key],credentials[w.CredentialID]=true,true
        result=append(result,outboundLoadedWork{item,w,c})
    }
    return result,nil
}
func captureOutboundProof(ctx context.Context,v outboundLoadedWork,authorizer func()error,
    original outboundAuthorizationReader,production outboundProofReader) (outboundLookupWire,outboundProofWire,outboundAuthorizationCapture,outboundAuthorizationCapture,error) {
    var lookup outboundLookupWire;var proof outboundProofWire;var before,after outboundAuthorizationCapture
    if e:=authorizer();e!=nil{return lookup,proof,before,after,e}
    var e error;before,e=original.Capture(ctx,v);if e!=nil{return lookup,proof,before,after,e}
    lookup,e=lookupFromOriginalAuthorization(v,before.Row);if e!=nil{return lookup,proof,before,after,e}
    actual,e:=production.OutboundDeliveryProofForSubmission(ctx,lookup.production())
    if e!=nil{return lookup,proof,before,after,fail("original-private-outbound-proof-read")}
    proof=privateProofProjection(actual)
    after,e=original.Capture(ctx,v);if e!=nil{return lookup,proof,before,after,e}
    if !sameCommittedAuthorization(before.Row,after.Row){return lookup,proof,before,after,fail("original-committed-outbound-authorization-changed")}
    if e=authorizer();e!=nil{return lookup,proof,before,after,e}
    if ctx.Err()!=nil{return lookup,proof,before,after,fail("original-outbound-proof-context-ended")}
    return lookup,proof,before,after,nil
}
func writeRawOutbound(dir,name string,raw []byte) (fileRef,error) {
    if len(raw)==0||len(raw)>65536||uniqueJSON(raw)!=nil{return fileRef{},fail("bounded-original-PG-projection")}
    path:=filepath.Join(dir,name);f,e:=os.OpenFile(path,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600)
    if e!=nil{return fileRef{},fail("fresh-original-PG-output-required")}
    if _,e=f.Write(raw);e==nil{e=f.Sync()};ce:=f.Close()
    if e!=nil||ce!=nil{return fileRef{},fail("original-PG-output-publication")}
    return actualRef(path,true)
}
func observeOutboundLookup(ctx context.Context,in inputRecord,inputRef,admissionRef fileRef,driver map[string]json.RawMessage,
    all []anchor,c guestClock,cap guestCap,started,wall float64) error {
    original,e:=loadOutboundWork(in,driver,all);if e!=nil{return e}
    expectedDriver,_:=json.Marshal(driver)
    authorize:=func()error{
        currentDriver,e:=readRef(in.DriverInputs,in.OriginalPrivateCopies)
        if e!=nil{return e};var current map[string]json.RawMessage
        if e=decode(currentDriver,&current,false);e!=nil{return e};encoded,_:=json.Marshal(current)
        if !bytes.Equal(encoded,expectedDriver){return fail("original-outbound-driver-changed")}
        again,e:=loadOutboundWork(in,current,all)
        if e!=nil||!reflect.DeepEqual(again,original){return fail("original-outbound-work-purpose-or-credential-changed")}
        now,e:=currentGuestMonotonic(cap.GuestDomain)
        if e!=nil||ctx.Err()!=nil||now<started||now-started>wall||cap.GuestLeaseCapMonotonic-now<=1945{
            return fail("original-outbound-lookup-window-exhausted")}
        return inspectOriginalContainer(in)
    }
    if e=authorize();e!=nil{return e}
    parent:=filepath.Dir(in.OutputDirectory);info,e:=os.Stat(parent)
    if !canonical(parent)||e!=nil||!info.IsDir()||info.Mode().Perm()!=0700{return fail("private-original-outbound-output-parent")}
    if e=os.Mkdir(in.OutputDirectory,0700);e!=nil{return fail("fresh-original-outbound-output-required")}
    db,e:=databaseFromOriginalEnvironment();if e!=nil{return e};defer db.Close()
    messages:=[]map[string]any{}
    for index,v:=range original{
        lookup,proof,before,after,e:=captureOutboundProof(ctx,v,authorize,outboundSQLReader{db},store.Store{DB:db})
        if e!=nil{return e}
        beforeRef,e:=writeRawOutbound(in.OutputDirectory,fmt.Sprintf("%04d-authorization-before.json",index),before.Raw);if e!=nil{return e}
        afterRef,e:=writeRawOutbound(in.OutputDirectory,fmt.Sprintf("%04d-authorization-after.json",index),after.Raw);if e!=nil{return e}
        authorizationRef,e:=writeOnce(in.OutputDirectory,fmt.Sprintf("%04d-original-authorization.json",index),map[string]any{
            "schema":"anas.mail-R062-original-outbound-authorization/v1","binding":in.Binding,"phase":in.Phase,
            "driver_inputs":in.DriverInputs,"credential_work_package":v.Item.CredentialWorkPackage,
            "private_work_package":in.PrivateWorkPackage,"verification_authorization":in.VerificationAuthorization,
            "query":outboundAuthorizationQuery,"read_only":true,"isolation":"repeatable-read",
            "original_before":beforeRef,"original_after":afterRef,"lookup":lookup,
            "request_id_from_original_committed_rows":true,"single_submission":true,
            "credential_token_hash_compared_privately":true,"current_access_or_readiness_granted":false});if e!=nil{return e}
        nativeRef,e:=writeOnce(in.OutputDirectory,fmt.Sprintf("%04d-native-submission.json",index),map[string]any{
            "schema":"anas.mail-R062-original-outbound-submission-binding/v1","binding":in.Binding,"phase":in.Phase,
            "driver_inputs":in.DriverInputs,"original_message":v.Work.OriginalMessage,
            "original_API_observation":v.Item.OriginalAPIObservation,"lookup":lookup,
            "credential_work_package":v.Item.CredentialWorkPackage,"original_authorization":authorizationRef,
            "queue_id":before.Row.SMTPSubmission.QueueID,"native_binding":before.Row.OutboundDeliveryMessage.Binding,
            "private_reader":"exact-original-smtp_submission-and-outbound_delivery_message",
            "sender_reply_and_complete_message_join_external":true});if e!=nil{return e}
        deliveryRef,e:=writeOnce(in.OutputDirectory,fmt.Sprintf("%04d-private-delivery-proof.json",index),map[string]any{
            "schema":"anas.mail-R062-original-outbound-private-proof/v1","lookup":lookup,
            "production_reader":"store.OutboundDeliveryProofForSubmission","proof":proof,
            "credential_work_package":v.Item.CredentialWorkPackage,"original_authorization":authorizationRef,
            "verification_authorization":in.VerificationAuthorization,
            "public_DTO":false,"current_access_or_readiness_granted":false});if e!=nil{return e}
        messages=append(messages,map[string]any{"message_id":v.Work.MessageID,"recipient_address":v.Work.RecipientAddress,
            "credential_work_package":v.Item.CredentialWorkPackage,"original_API_observation":v.Item.OriginalAPIObservation,
            "native_submission":nativeRef,"delivery":deliveryRef,"original_authorization":authorizationRef})
        if e=authorize();e!=nil{return e}
    }
    output:=map[string]any{"schema":"anas.mail-R062-original-outbound-native-observation/v1","binding":in.Binding,
        "phase":in.Phase,"driver_inputs":in.DriverInputs,"capture_inputs":inputRef,"private_work_package":in.PrivateWorkPackage,
        "verification_authorization":in.VerificationAuthorization,"messages":messages,
        "original_root_admission":admissionRef,"whole_budget_review":in.WholeBudgetReview,
        "original_guest_clock":in.OriginalGuestClock,"original_clock_observation":in.OriginalClockObservation,
        "original_ready":in.OriginalReady,"original_clock_refs":c.ClockRefs,"absolute_cap_monotonic":cap.GuestLeaseCapMonotonic,
        "source_basis":sourceBasis,"source_only":false,"runtime_observation_only":true,
        "whole_clock_qualification_external":true,"root_qualification_created":false,"whole_R062_passed":nil}
    ref,e:=writeOnce(in.OutputDirectory,"outbound-native-observation.json",output);if e!=nil{return e}
    if e=authorize();e!=nil{return e}
    if e=json.NewEncoder(os.Stdout).Encode(map[string]any{"observation":ref,"root_qualification_created":false,"whole_R062_passed":nil});e!=nil{
        return fail("original-outbound-stdout-publication")}
    return authorize()
}

