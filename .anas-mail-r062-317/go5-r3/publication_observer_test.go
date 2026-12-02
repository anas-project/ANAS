package main

import (
 "bytes"
 "context"
 "crypto/tls"
 "crypto/x509"
 "encoding/json"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "strings"
 "testing"
 "time"
 "github.com/anas-project/ANAS/internal/application"
)
type captureRoundTripper func(*http.Request)(*http.Response,error)
func (f captureRoundTripper) RoundTrip(r *http.Request)(*http.Response,error){return f(r)}
func publication317Fixture()(application.MailPublicationBindingRequest,application.MailPublicationBindingResult){
 now:=time.Now().UTC();until:=now.Add(time.Minute)
 source:=application.MailVerificationSource{ID:"11111111-1111-1111-1111-111111111111",
   Generation:"22222222-2222-2222-2222-222222222222",Provider:"worker-r2",Mode:"active",
   Origin:"https://source.example.test",Domains:[]string{"example.test"},CapacityBytes:1024,DeliveredDays:7}
 input:=application.MailPublicationBindingRequest{Action:"observe",OperationID:"verify-"+strings.Repeat("a",32),
   SourceID:source.ID,Generation:source.Generation,Handle:"mpb-"+strings.Repeat("c",64)}
 binding:=&application.MailVerificationPublicBinding{DesiredConfigVersion:"cfgv-"+strings.Repeat("a",64),
   DeploymentID:"deploy-fixture",MailArtifactID:"deploy-fixture",MailVersion:"0.1.0",MailRevision:1,
   MailOrigin:"https://mail.example.test",WebmailOrigin:"https://webmail.example.test",
   Limits:application.MailVerificationLimits{Domains:[]string{"example.test"},CapacityBytes:1024,SendPerMinute:10},
   IngressCapacityBytes:1024,Sources:[]application.MailVerificationSource{source},
   Outbound:application.MailVerificationOutbound{Default:"direct",Domains:map[string]string{},
     Profiles:[]application.MailVerificationOutboundProfile{{ID:"direct",Provider:"direct"}}}}
 return input,application.MailPublicationBindingResult{Schema:"anas.mail-publication-binding/v1",
   State:"complete",Reason:"bound",Handle:input.Handle,Binding:binding,CheckedAt:now,ExpiresAt:&until}
}
func capture317(t *testing.T,raw []byte,status int)(*publicationCapture,*hostWorkerInstaller,*int){
 t.Helper()
 input,_:=publication317Fixture()
 dir,e:=filepath.EvalSymlinks(t.TempDir());if e!=nil{t.Fatal(e)}
 if e=os.Chmod(dir,0700);e!=nil{t.Fatal(e)}
 token:=filepath.Join(t.TempDir(),"token");if e:=os.WriteFile(token,[]byte("private-synthetic-token"),0600);e!=nil{t.Fatal(e)}
 count:=0;clock:=100.0
 recorder:=&publicationCapture{directory:dir,expected:[]application.MailPublicationBindingRequest{input},rows:[]map[string]any{},
   clock:func()(float64,error){clock+=1;return clock,nil}}
 recorder.base=captureRoundTripper(func(req *http.Request)(*http.Response,error){
   count++
   if req.Header.Get("Authorization")!="Bearer private-synthetic-token"{t.Fatal("original private auth changed")}
   if until,ok:=req.Context().Deadline();!ok||time.Until(until)>25*time.Second{t.Fatal("original25 context missing")}
   return &http.Response{StatusCode:status,Header:http.Header{},Body:io.NopCloser(bytes.NewReader(raw))},nil
 })
 client:=&hostWorkerInstaller{origin:"https://core.example.test",workspace:"main",tokenFile:token,
   client:&http.Client{Transport:recorder}}
 return recorder,client,&count
}
func Test317PublicationCaptureOriginalObserveWritesOnlyPrivateOriginals(t *testing.T){
 input,result:=publication317Fixture();raw,_:=json.Marshal(result)
 p,c,count:=capture317(t,raw,200)
 if _,e:=c.ObserveMailPublicationBinding(context.Background(),input);e!=nil{t.Fatal(e)}
 if *count!=1||p.next!=1||len(p.rows)!=1{t.Fatal("one original observe required")}
 files,e:=os.ReadDir(p.directory);if e!=nil{t.Fatal(e)}
 for _,f:=range files{
   path:=filepath.Join(p.directory,f.Name());raw,e:=os.ReadFile(path);if e!=nil{t.Fatal(e)}
   if bytes.Contains(raw,[]byte("private-synthetic-token"))||bytes.Contains(raw,[]byte("Authorization")){t.Fatal("secret escaped")}
   st,_:=os.Stat(path);if st.Mode().Perm()!=0600{t.Fatal("public original file")}
 }
 if _,e:=c.ObserveMailPublicationBinding(context.Background(),input);e==nil||*count!=1{t.Fatal("same request replay dispatched")}
}
func Test317PublicationCaptureForbidsBindBeforeOriginalTransport(t *testing.T){
 input,result:=publication317Fixture();raw,_:=json.Marshal(result);p,_,count:=capture317(t,raw,200)
 input.Action="bind";input.Actor=input.SourceID;input.Receipt="mvr-"+strings.Repeat("b",64);input.Handle=""
 wire,_:=json.Marshal(input);req,_:=http.NewRequest("POST","https://core.example.test",bytes.NewReader(wire))
 if _,e:=p.RoundTrip(req);e==nil||*count!=0{t.Fatal("bind dispatched")}
}
func Test317PublicationCaptureRejectsStaleUnknownAndRedirectWithoutFollowup(t *testing.T){
 for _,mode:=range []string{"stale","unknown","redirect","duplicate","oversize"}{
  t.Run(mode,func(t *testing.T){
   input,result:=publication317Fixture();status:=200
   if mode=="stale"{result.CheckedAt=result.CheckedAt.Add(-6*time.Second)}
   if mode=="unknown"{result.State="unknown";result.Reason="runtime_not_observed";result.Handle="";result.Binding=nil;result.ExpiresAt=nil}
   if mode=="redirect"{status=302}
   raw,_:=json.Marshal(result)
   if mode=="duplicate"{raw=[]byte(strings.Replace(string(raw), "\"state\":","\"state\":\"complete\",\"state\":",1))}
   if mode=="oversize"{raw=bytes.Repeat([]byte("x"),65537)}
   p,c,count:=capture317(t,raw,status)
   if _,e:=c.ObserveMailPublicationBinding(context.Background(),input);e==nil||*count!=1||len(p.rows)!=0{t.Fatal("failed observation promoted")}
  })
 }
}
func Test317PublicationCaptureSameOriginal25CannotRestartOnPublication(t *testing.T){
 input,result:=publication317Fixture();raw,_:=json.Marshal(result);p,c,count:=capture317(t,raw,200)
 samples:=[]float64{100,126};p.clock=func()(float64,error){v:=samples[0];samples=samples[1:];return v,nil}
 if _,e:=c.ObserveMailPublicationBinding(context.Background(),input);e==nil||*count!=1||len(p.rows)!=0{t.Fatal("late publication promoted")}
}
func Test317PublicationConfiguredTransportKeepsOriginalTLSNoProxyNoRedirect(t *testing.T){
 token:=filepath.Join(t.TempDir(),"token");os.WriteFile(token,[]byte("synthetic"),0600)
 t.Setenv("MAIL_SERVICE_API_URL","https://core.example.test");t.Setenv("MAIL_SERVICE_API_WORKSPACE","main")
 t.Setenv("MAIL_SERVICE_API_TOKEN_FILE",token);t.Setenv("MAIL_SERVICE_API_SOCKET_FILE","")
 trust:=&tls.Config{MinVersion:tls.VersionTLS12,RootCAs:x509.NewCertPool()}
 value,e:=configuredMailInstaller([]string{"example.test"},trust);if e!=nil{t.Fatal(e)}
 c:=value.(*hostWorkerInstaller);transport:=c.client.Transport.(*http.Transport)
 if transport.Proxy!=nil||transport.TLSClientConfig.InsecureSkipVerify||transport.TLSClientConfig==trust||
    c.client.CheckRedirect(nil,nil)!=http.ErrUseLastResponse{t.Fatal("original protected transport changed")}
}
func Test317PublicationOriginalPrivateTokenRejectsPublicMode(t *testing.T){
 p:=filepath.Join(t.TempDir(),"token");os.WriteFile(p,[]byte("synthetic"),0644)
 if e:=os.Chmod(p,0644);e!=nil{t.Fatal(e)}
 if _,e:=installToken(p);e==nil{t.Fatal("public token allowed")}
}
func Test317PublicationOriginalPublicBindingCannotUseDraftOrEmptyMap(t *testing.T){
 input,result:=publication317Fixture()
 if !publicationHostResultValid(result,input,time.Now().UTC()){t.Fatal("actual DTO fixture invalid")}
 result.Binding=&application.MailVerificationPublicBinding{}
 if publicationHostResultValid(result,input,time.Now().UTC()){t.Fatal("empty current binding promoted")}
}

