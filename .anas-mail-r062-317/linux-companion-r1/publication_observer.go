// Finite read-only publication capture. Production host transport, token,
// request/result validators and JSON shape checker are copied byte-for-byte
// below from the pinned service sources; only the capture transport is added.
package main
import (
 "bytes"
 "context"
 "crypto/tls"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "net/url"
 "os"
 "path/filepath"
 "reflect"
 "regexp"
 "strings"
 "time"
 "github.com/anas-project/ANAS/internal/application"
 "github.com/anas-project/ANAS/internal/directorymail"
 "github.com/anas-project/ANAS/modules/mail/store"
 "golang.org/x/sys/unix"
)
var installWorkspace = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$")
var installSourceID = regexp.MustCompile("^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$")
var errInstall = errors.New("mail installation unavailable")
var errPublicationHost = errors.New("mail publication runtime unavailable")
var publicationHandlePattern = regexp.MustCompile("^mpb-[a-f0-9]{64}$")
var publicationReceiptPattern = regexp.MustCompile("^mvr-[a-f0-9]{64}$")
type workerInstaller interface { Domains() []string }
type hostWorkerInstaller struct {
 origin, workspace, tokenFile string
 domains []string
 client *http.Client
}
func (c *hostWorkerInstaller) Domains() []string { return append([]string(nil), c.domains...) }
func configuredMailInstaller(domains []string, trust *tls.Config) (workerInstaller, error) {
	origin, workspace, tokenFile, socketFile := os.Getenv("MAIL_SERVICE_API_URL"), os.Getenv("MAIL_SERVICE_API_WORKSPACE"), os.Getenv("MAIL_SERVICE_API_TOKEN_FILE"), os.Getenv("MAIL_SERVICE_API_SOCKET_FILE")
	if origin == "" && workspace == "" && socketFile == "" {
		return nil, nil
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.ContainsAny(origin, "\x00\r\n") || !installWorkspace.MatchString(workspace) || !filepath.IsAbs(tokenFile) || trust == nil || len(domains) == 0 || len(domains) > 20 {
		return nil, errInstall
	}
	seen := map[string]bool{}
	for _, domain := range domains {
		canonical, err := directorymail.Domain(domain, "")
		if err != nil || canonical != domain || seen[domain] {
			return nil, errInstall
		}
		seen[domain] = true
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = trust.Clone()
	transport.Proxy = nil
	if socketFile != "" {
		if !filepath.IsAbs(socketFile) || filepath.Clean(socketFile) != socketFile || strings.ContainsAny(socketFile, "\x00\r\n") || len(socketFile) >= 100 {
			return nil, errInstall
		}
		dialer := &net.Dialer{Timeout: 10 * time.Second}
		transport.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socketFile)
		}
	}
	return &hostWorkerInstaller{origin: origin, workspace: workspace, tokenFile: tokenFile, domains: append([]string(nil), domains...), client: &http.Client{Transport: transport, Timeout: 3*time.Minute + 15*time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func installToken(path string) (string, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return "", errInstall
	}
	f := os.NewFile(uintptr(fd), "service-token")
	defer f.Close()
	var stat unix.Stat_t
	if unix.Fstat(fd, &stat) != nil || stat.Uid != uint32(os.Geteuid()) || stat.Mode&0077 != 0 || stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Nlink != 1 {
		return "", errInstall
	}
	raw, err := io.ReadAll(io.LimitReader(f, 4097))
	token := strings.TrimSuffix(string(raw), "\n")
	clear(raw)
	if err != nil || len(token) == 0 || len(token) > 128 || strings.ContainsAny(token, " \t\r\n,") {
		return "", errInstall
	}
	return token, nil
}

func publicationHostRequestValid(input application.MailPublicationBindingRequest) bool {
	if !store.VerificationOperationValid(input.OperationID) || !installSourceID.MatchString(input.SourceID) || !installSourceID.MatchString(input.Generation) {
		return false
	}
	if input.Action == "bind" {
		return installSourceID.MatchString(input.Actor) && publicationReceiptPattern.MatchString(input.Receipt) && input.Handle == ""
	}
	return input.Action == "observe" && input.Actor == "" && input.Receipt == "" && publicationHandlePattern.MatchString(input.Handle)
}

func publicationHostResultValid(result application.MailPublicationBindingResult, input application.MailPublicationBindingRequest, now time.Time) bool {
	if result.Schema != "anas.mail-publication-binding/v1" || !application.MailPublicationBindingReason(result.Reason) ||
		result.CheckedAt.IsZero() || result.CheckedAt.After(now.Add(2*time.Second)) || now.Sub(result.CheckedAt) > 5*time.Second {
		return false
	}
	if result.State == "unknown" || result.State == "mismatch" {
		return result.Reason != "bound" && result.Handle == "" && result.ExpiresAt == nil && result.Binding == nil && result.Verification == nil
	}
	if result.State != "complete" || result.Reason != "bound" || !publicationHandlePattern.MatchString(result.Handle) ||
		result.ExpiresAt == nil || !result.ExpiresAt.Equal(result.CheckedAt.Add(60*time.Second)) || !result.ExpiresAt.After(now) || result.Binding == nil {
		return false
	}
	count, matches := 0, 0
	for _, source := range result.Binding.Sources {
		if source.ID == input.SourceID {
			count++
			if source.Generation == input.Generation {
				matches++
			}
		}
	}
	if count != 1 || matches != 1 || !store.ValidateSetupVerificationBinding(result.Binding) {
		return false
	}
	if input.Action == "observe" {
		return result.Handle == input.Handle && result.Verification == nil
	}
	v := result.Verification
	return input.Action == "bind" && v != nil && store.SetupVerificationBindingResultValid(*v, now) &&
		v.State == "complete" && v.Reason == "bound" && v.Receipt == input.Receipt &&
		reflect.DeepEqual(v.Binding, result.Binding) && !v.CheckedAt.After(result.CheckedAt) && result.CheckedAt.Sub(v.CheckedAt) <= 5*time.Second
}

func (c *hostWorkerInstaller) ObserveMailPublicationBinding(ctx context.Context, input application.MailPublicationBindingRequest) (application.MailPublicationBindingResult, error) {
	var empty application.MailPublicationBindingResult
	if c == nil || c.client == nil || !publicationHostRequestValid(input) {
		return empty, errPublicationHost
	}
	token, err := installToken(c.tokenFile)
	if err != nil {
		return empty, errPublicationHost
	}
	raw, err := json.Marshal(input)
	if err != nil || len(raw) > 2048 {
		return empty, errPublicationHost
	}
	defer clear(raw)
	work, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	endpoint := c.origin + "/api/v1/service/workspaces/" + url.PathEscape(c.workspace) + "/applications/mail/mail-publication-binding"
	req, err := http.NewRequestWithContext(work, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return empty, errPublicationHost
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	client := *c.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(req)
	if err != nil {
		return empty, errPublicationHost
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return empty, errPublicationHost
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 65537))
	if err != nil || len(body) > 65536 {
		return empty, errPublicationHost
	}
	defer clear(body)
	var result application.MailPublicationBindingResult
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var extra any
	if decoder.Decode(&result) != nil || decoder.Decode(&extra) != io.EOF || !verificationHostJSON(body, result) || !publicationHostResultValid(result, input, time.Now().UTC()) {
		return empty, errPublicationHost
	}
	return result, nil
}

func verificationHostJSON(raw []byte, typed any) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var walk func(int) bool
	walk = func(depth int) bool {
		if depth > 8 {
			return false
		}
		token, e := decoder.Token()
		if e != nil {
			return false
		}
		delimiter, ok := token.(json.Delim)
		if !ok {
			return true
		}
		switch delimiter {
		case '{':
			seen := map[string]bool{}
			for decoder.More() {
				key, e := decoder.Token()
				name, ok := key.(string)
				lower := strings.ToLower(name)
				if e != nil || !ok || seen[lower] {
					return false
				}
				seen[lower] = true
				if !walk(depth + 1) {
					return false
				}
			}
			end, e := decoder.Token()
			return e == nil && end == json.Delim('}')
		case '[':
			for decoder.More() {
				if !walk(depth + 1) {
					return false
				}
			}
			end, e := decoder.Token()
			return e == nil && end == json.Delim(']')
		default:
			return false
		}
	}
	if !walk(0) {
		return false
	}
	if _, e := decoder.Token(); e != io.EOF {
		return false
	}
	canonical, e := json.Marshal(typed)
	if e != nil {
		return false
	}
	var actual, expected any
	if json.Unmarshal(raw, &actual) != nil || json.Unmarshal(canonical, &expected) != nil {
		return false
	}
	var shape func(any, any) bool
	shape = func(a, b any) bool {
		if a == nil || b == nil {
			return a == nil && b == nil
		}
		switch x := a.(type) {
		case map[string]any:
			y, ok := b.(map[string]any)
			if !ok || len(x) != len(y) {
				return false
			}
			for k, v := range x {
				other, ok := y[k]
				if !ok || !shape(v, other) {
					return false
				}
			}
			return true
		case []any:
			y, ok := b.([]any)
			if !ok || len(x) != len(y) {
				return false
			}
			for i := range x {
				if !shape(x[i], y[i]) {
					return false
				}
			}
			return true
		default:
			switch b.(type) {
			case map[string]any, []any:
				return false
			}
			return true
		}
	}
	return shape(actual, expected)
}

// Request and response bytes are captured privately by this finite transport.
// The underlying configured Mail transport and its original 25-second request
// context are unchanged. No Authorization header or token digest is recorded.
type publicationCapture struct {
    base http.RoundTripper
    directory string
    domain map[string]any
    expected []application.MailPublicationBindingRequest
    rows []map[string]any
    next int
    clock func() (float64,error)
}
func rawOnce(dir,name string,raw []byte) (fileRef,error) {
    p:=filepath.Join(dir,name)
    f,e:=os.OpenFile(p,os.O_WRONLY|os.O_CREATE|os.O_EXCL,0600)
    if e!=nil{return fileRef{},fail("fresh-original-publication-output")}
    if _,e=f.Write(raw);e==nil{e=f.Sync()};closeErr:=f.Close()
    if e!=nil||closeErr!=nil{return fileRef{},fail("original-publication-output-failed")}
    return actualRef(p,true)
}
func (p *publicationCapture) RoundTrip(req *http.Request) (*http.Response,error) {
    if p.next>=len(p.expected)||req.Method!="POST"||req.GetBody==nil||req.Context().Err()!=nil {
        return nil,fail("finite-original-observe-request")
    }
    index:=p.next
    p.next++ // This original request is never retried, including an unknown result.
    body,e:=req.GetBody();if e!=nil{return nil,fail("original-observe-body")}
    raw,e:=io.ReadAll(io.LimitReader(body,2049));closeErr:=body.Close()
    var input application.MailPublicationBindingRequest
    if e!=nil||closeErr!=nil||len(raw)>2048||decode(raw,&input,true)!=nil||
        input.Action!="observe"||input.Actor!=""||input.Receipt!=""||
        !reflect.DeepEqual(input,p.expected[index]) {
        return nil,fail("only-original-frozen-observe-action")
    }
    requestRef,e:=rawOnce(p.directory,fmt.Sprintf("observe-%d.request.json",index),raw)
    if e!=nil{return nil,e}
    start,e:=p.clock();if e!=nil{return nil,e}
    response,e:=p.base.RoundTrip(req)
    if e!=nil {
        _,_ = writeOnce(p.directory,fmt.Sprintf("observe-%d.failed.json",index),
            map[string]any{"request":requestRef,"outcome":"UNKNOWN_READ","automatic_retry":false,
                "credential_material_recorded":false,"began_monotonic":start})
        return nil,fail("original-publication-transport-unavailable")
    }
    original:=response.Body
    raw,e=io.ReadAll(io.LimitReader(original,65537));closeErr=original.Close()
    if e!=nil||closeErr!=nil||len(raw)>65536||req.Context().Err()!=nil {
        return nil,fail("original-publication-response-unavailable")
    }
    responseRef,e:=rawOnce(p.directory,fmt.Sprintf("observe-%d.response.json",index),raw)
    if e!=nil{return nil,e}
    var observed application.MailPublicationBindingResult
    if decode(raw,&observed,true)!=nil||!verificationHostJSON(raw,observed)||
        !publicationHostResultValid(observed,input,time.Now().UTC())||
        response.StatusCode!=200||observed.State!="complete"||observed.Verification!=nil {
        return nil,fail("original-current-publication-unavailable")
    }
    bindingRef,e:=writeOnce(p.directory,fmt.Sprintf("observe-%d.public-binding.json",index),observed.Binding)
    if e!=nil{return nil,e}
    returned,e:=p.clock()
    if e!=nil||returned<start||returned-start>25||req.Context().Err()!=nil{
        return nil,fail("original-publication-25-window-exhausted")
    }
    observationRef,e:=writeOnce(p.directory,fmt.Sprintf("observe-%d.observation.json",index),
        map[string]any{"request":requestRef,"response":responseRef,"status":200,
            "outcome":"RESPONSE_OBSERVED","method":"POST","action":"observe",
            "checked_at":observed.CheckedAt,"began_monotonic":start,"returned_monotonic":returned,
            "elapsed_seconds":returned-start,"returned_utc":time.Now().UTC(),
            "original_command_cap_seconds":25,"automatic_retry":false,
            "credential_material_recorded":false,"business_mutations_dispatched":0})
    if e!=nil{return nil,e}
    if req.Context().Err()!=nil{return nil,fail("original-publication-25-window-exhausted")}
    p.rows=append(p.rows,map[string]any{"source_id":input.SourceID,"generation":input.Generation,
        "operation_id":input.OperationID,"handle":input.Handle,"request":requestRef,
        "response":responseRef,"observation":observationRef,"public_binding":bindingRef})
    response.Body=io.NopCloser(bytes.NewReader(raw))
    return response,nil
}
func observePublications(ctx context.Context,in inputRecord,inputRef,admissionRef fileRef,
                        cfg loginConfiguration,trust *tls.Config,cap guestCap,started,wall float64,stableConfiguration func()error) error {
    if len(in.PublicationRequests)!=2{return fail("exact-two-original-source-observations")}
    var driver struct{
        FromSource struct{ ID string `json:"id"`;Generation string `json:"generation"` } `json:"from_source"`
        TargetSource struct{ ID string `json:"id"`;Generation string `json:"generation"` } `json:"target_source"`
    }
    if e:=decodeRef(in.DriverInputs,in.OriginalPrivateCopies,&driver,false);e!=nil{return e}
    ids:=[]string{driver.FromSource.ID,driver.TargetSource.ID}
    generations:=[]string{driver.FromSource.Generation,driver.TargetSource.Generation}
    if ids[0]==ids[1]{return fail("distinct-original-source-set")}
    for i,v:=range in.PublicationRequests{
        if v.Action!="observe"||!publicationHostRequestValid(v)||v.SourceID!=ids[i]||
            v.Generation!=generations[i] {return fail("original-source-handle-observe-only")}
    }
    configured,e:=configuredMailInstaller(cfg.AllowedDomains,trust)
    client,ok:=configured.(*hostWorkerInstaller)
    if e!=nil||!ok||client==nil{return fail("original-configured-Core-transport-required")}
    if !canonical(filepath.Dir(in.OutputDirectory)){return fail("canonical-output-parent-required")}
    st,e:=os.Stat(filepath.Dir(in.OutputDirectory))
    if e!=nil||!st.IsDir()||st.Mode().Perm()!=0700{return fail("private-output-parent-required")}
    if e=os.Mkdir(in.OutputDirectory,0700);e!=nil{return fail("fresh-original-output-directory-required")}
    capture:=&publicationCapture{base:client.client.Transport,directory:in.OutputDirectory,domain:cap.GuestDomain,
        expected:in.PublicationRequests,rows:[]map[string]any{},
        clock:func()(float64,error){return currentGuestMonotonic(cap.GuestDomain)}}
    client.client.Transport=capture
    for _,request:=range in.PublicationRequests {
        now,e:=currentGuestMonotonic(cap.GuestDomain)
        if e!=nil||now<started||now+25>started+wall||now+25+1945>cap.GuestLeaseCapMonotonic{
            return fail("original-publication-work-and-close-reserve")
        }
        if _,e=client.ObserveMailPublicationBinding(ctx,request);e!=nil{
            return fail("original-readonly-publication-unavailable")
        }
    }
    if capture.next!=2||len(capture.rows)!=2{return fail("complete-original-two-source-observation")}
    if e=stableConfiguration();e!=nil{return e}
    finish:=func()error{
        now,e:=currentGuestMonotonic(cap.GuestDomain)
        if e!=nil||ctx.Err()!=nil||now<started||now-started>wall||now+1945>cap.GuestLeaseCapMonotonic{
            return fail("original-publication-complete-window-exhausted")
        }
        return nil
    }
    if e=finish();e!=nil{return e}
    ref,e:=writeOnce(in.OutputDirectory,"publication-observation.json",map[string]any{
        "schema":"anas.mail-R062-original-publication-observation/v1","binding":in.Binding,"phase":in.Phase,
        "action":"observe","automatic_retry":false,"binding_or_renewal_dispatched":false,
        "driver_inputs":in.DriverInputs,"inputs":inputRef,"requests":capture.rows,
        "original_root_admission":admissionRef,"whole_budget_review":in.WholeBudgetReview,
        "original_guest_clock":in.OriginalGuestClock,"original_clock_observation":in.OriginalClockObservation,
        "original_container_inspection":in.OriginalContainerInspection,
        "root_qualification_created":false,"whole_R062_passed":nil,
        "new_binding_or_renewal_dispatched":false,"credential_material_recorded":false})
    if e!=nil{return e}
    if e=finish();e!=nil{return e}
    if e=json.NewEncoder(os.Stdout).Encode(map[string]any{
        "observation":ref,"root_qualification_created":false,"whole_R062_passed":nil});e!=nil{return fail("original-publication-stdout-publication")}
    return finish()
}
