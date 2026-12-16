package main

import (
    "bytes"
    "context"
    "crypto/rand"
    "crypto/sha256"
    "encoding/hex"
    "encoding/json"
    "errors"
    "io"
    "net/http"
    "net/url"
    "strings"
    "sync"
    "time"

    "skellyhub/core"
)

// Empty by default. Only an approved build may select the shared HTTPS
// authority. Never use editable legacy server settings for this session.
var sharedAccountOrigin string

type sharedConnection struct {
    mu sync.Mutex
    origin string
    client *http.Client
    request string
    verifier [32]byte
    code string
    until time.Time
    token string
    sessionUntil time.Time
}

func newSharedConnection(origin string, client *http.Client) (*sharedConnection,error) {
    u,err:=url.Parse(origin)
    if err!=nil || u.Scheme!="https" || u.Hostname()=="" || u.User!=nil || u.Path!="" || u.RawQuery!="" || u.ForceQuery || u.Fragment!="" || origin!="https://"+u.Host || strings.ToLower(u.Host)!=u.Host {
        return nil,errors.New("Invalid pinned shared HTTPS authority")
    }
    if client==nil {client=&http.Client{Timeout:12*time.Second}}
    copyClient:=*client
    copyClient.CheckRedirect=core.RejectRedirect
    copyClient.Jar=nil
    if copyClient.Timeout<=0 {copyClient.Timeout=12*time.Second}
    return &sharedConnection{origin:origin,client:&copyClient},nil
}

func hexValue(value string,n int) bool {
    b,err:=hex.DecodeString(value)
    if err!=nil||len(b)!=n||strings.ToLower(value)!=value{return false}
    for _,x:=range b {if x!=0{return true}}
    return false
}
func consentCode(request string) string {
    b,_:=hex.DecodeString(request)
    digest:=sha256.Sum256(append([]byte("SKELL-HUB-CONSENT-V1\x00"),b...))
    return strings.ToUpper(hex.EncodeToString(digest[:4]))
}
type sharedError struct{status int;code string}
func(e *sharedError)Error()string{
    switch e.code{
    case "approval_required":return "Approve the matching code in your browser first."
    case "authentication_required":return "Shared session expired. Connect again."
    case "pairing_unavailable":return "Sign-in request expired or unavailable. Start again."
    default:return "Shared account service unavailable."
    }
}
func(s *sharedConnection) remote(ctx context.Context, method,path string,body any,auth bool,out any)error{
    var reader io.Reader
    if body!=nil {raw,err:=json.Marshal(body);if err!=nil{return err};reader=bytes.NewReader(raw)}
    req,err:=http.NewRequestWithContext(ctx,method,s.origin+"/hub/v1/"+path,reader)
    if err!=nil{return err}
    req.Header.Set("Accept","application/json")
    if body!=nil {req.Header.Set("Content-Type","application/json")}
    if auth {
        if s.token==""||!time.Now().Before(s.sessionUntil){s.token="";return &sharedError{401,"authentication_required"}}
        req.Header.Set("Authorization","Bearer "+s.token)
    }
    res,err:=s.client.Do(req);if err!=nil{return errors.New("Could not reach the pinned shared account service")}
    defer res.Body.Close()
    raw,err:=io.ReadAll(io.LimitReader(res.Body,1024*1024+1))
    if err!=nil||len(raw)>1024*1024{return errors.New("Invalid shared response")}
    if res.StatusCode!=200{
        var failure struct{Error string `json:"error"`}
        _=json.Unmarshal(raw,&failure)
        if auth&&res.StatusCode==401{s.token="";s.sessionUntil=time.Time{}}
        return &sharedError{res.StatusCode,failure.Error}
    }
    if err=json.Unmarshal(raw,out);err!=nil{return errors.New("Invalid shared response")}
    return nil
}
func(s *sharedConnection) clearPending(){s.request="";s.code="";s.verifier=[32]byte{};s.until=time.Time{}}
func(s *sharedConnection) statusLocked()map[string]any{
    if !time.Now().Before(s.until){s.clearPending()}
    if !time.Now().Before(s.sessionUntil){s.token="";s.sessionUntil=time.Time{}}
    _,nativeErr:=configuredNativePolicy()
    out:=map[string]any{"enabled":true,"signed_in":s.token!="","pending":s.request!="","origin":s.origin,"native_activation":nativeErr==nil}
    _,freeErr:=configuredFreePolicy();out["free_delivery"]=freeErr==nil
    if s.request!=""{out["code"]=s.code;out["approval_url"]=s.origin+"/hub/approve#"+s.request}
    return out
}
func(s *sharedConnection) status()map[string]any{s.mu.Lock();defer s.mu.Unlock();return s.statusLocked()}
func(s *sharedConnection) begin(ctx context.Context)(map[string]any,error){
    s.mu.Lock();defer s.mu.Unlock()
    s.statusLocked()
    if s.token!="" {return nil,errors.New("Sign out before connecting another account")}
    if s.request!="" {return s.statusLocked(),nil}
    var verifier [32]byte
    if _,err:=rand.Read(verifier[:]);err!=nil{return nil,err}
    ch:=sha256.Sum256(verifier[:])
    var reply struct{Request string `json:"request"`;Code string `json:"code"`;Expires int `json:"expires_in"`}
    if err:=s.remote(ctx,"POST","pair/begin",map[string]string{"challenge":hex.EncodeToString(ch[:])},false,&reply);err!=nil{return nil,err}
    if !hexValue(reply.Request,32)||reply.Code!=consentCode(reply.Request)||reply.Expires<1||reply.Expires>120{return nil,errors.New("Invalid shared pairing response")}
    s.request,s.code,s.verifier=reply.Request,reply.Code,verifier
    s.until=time.Now().Add(time.Duration(reply.Expires)*time.Second)
    return s.statusLocked(),nil
}
func(s *sharedConnection) complete(ctx context.Context)(map[string]any,error){
    s.mu.Lock();defer s.mu.Unlock()
    s.statusLocked()
    if s.request==""{return nil,errors.New("Start a new sign-in request")}
    var reply struct{Token string `json:"token"`;Expires int `json:"expires_in"`}
    err:=s.remote(ctx,"POST","pair/redeem",map[string]string{"request":s.request,"verifier":hex.EncodeToString(s.verifier[:])},false,&reply)
    if err!=nil{
        var e *sharedError
        if errors.As(err,&e)&&e.code=="pairing_unavailable"{s.clearPending()}
        return nil,err
    }
    s.clearPending()
    if !hexValue(reply.Token,32)||reply.Expires<1||reply.Expires>43200{return nil,errors.New("Invalid shared session response")}
    s.token=reply.Token;s.sessionUntil=time.Now().Add(time.Duration(reply.Expires)*time.Second)
    return s.statusLocked(),nil
}
func(s *sharedConnection) cancel(ctx context.Context)map[string]any{
    s.mu.Lock();defer s.mu.Unlock()
    if s.request!=""{
        var reply map[string]any
        _=s.remote(ctx,"POST","pair/cancel",map[string]string{"request":s.request,"verifier":hex.EncodeToString(s.verifier[:])},false,&reply)
    }
    s.clearPending();return s.statusLocked()
}
func(s *sharedConnection) logout(ctx context.Context)map[string]any{
    s.mu.Lock();defer s.mu.Unlock()
    var reply map[string]any
    if s.token!=""{_=s.remote(ctx,"POST","logout",map[string]string{},true,&reply)}
    s.token="";s.sessionUntil=time.Time{};s.clearPending()
    return s.statusLocked()
}
type sharedProduct struct{
    Slug string `json:"slug"`
    ProductID string `json:"product_id"`
    Name string `json:"name"`
    Tier string `json:"tier"`
    Price int64 `json:"price_cents"`
    Owned bool `json:"owned"`
    Devices []string `json:"devices"`
    DeviceLimit int `json:"device_limit"`
    Versions []string `json:"release_versions,omitempty"`
}
type sharedLibrary struct{
    Schema string `json:"schema"`
    Products []sharedProduct `json:"products"`
    Founder bool `json:"founder"`
    Referral string `json:"referral_code"`
    Available int64 `json:"available_credit_cents"`
    Pending int64 `json:"pending_credit_cents"`
    Reserved int64 `json:"reserved_credit_cents"`
    Spent int64 `json:"spent_credit_cents"`
    Deficit int64 `json:"credit_deficit_cents"`
}
func(s *sharedConnection) library(ctx context.Context)(sharedLibrary,error){
    s.mu.Lock();defer s.mu.Unlock()
    var lib sharedLibrary
    if err:=s.remote(ctx,"GET","library",nil,true,&lib);err!=nil{return lib,err}
    if lib.Schema!="skelly-hub-library-v1"||len(lib.Products)>1024||!hexValue(lib.Referral,16)||lib.Available<0||lib.Pending<0||lib.Reserved<0||lib.Spent<0||lib.Deficit<0{return sharedLibrary{},errors.New("Invalid shared library")}
    seen:=map[string]bool{};ids:=map[string]bool{}
    for _,p:=range lib.Products{
        if !isSlug(p.Slug)||!hexValue(p.ProductID,16)||seen[p.Slug]||ids[p.ProductID]||len(p.Name)==0||len(p.Name)>400||p.Price<0||p.Price>100000000||!((p.Tier=="paid"&&p.Price>0&&p.DeviceLimit==2)||(p.Tier=="free"&&p.Price==0&&p.DeviceLimit==0))||len(p.Devices)>p.DeviceLimit{return sharedLibrary{},errors.New("Invalid shared product")}
        if len(p.Versions)>32{return sharedLibrary{},errors.New("Too many release versions")}
        for _,v:=range p.Versions{if _,ok:=stableReleaseVersion(v);!ok{return sharedLibrary{},errors.New("Invalid advertised stable release")}}
        seen[p.Slug]=true;ids[p.ProductID]=true
        for _,d:=range p.Devices{if !hexValue(d,16){return sharedLibrary{},errors.New("Invalid shared device")}}
    }
    return lib,nil
}
func(a *Hub) handleShared(w http.ResponseWriter,r *http.Request){
    if a.shared==nil{jsonError(w,404,"Shared account service not configured in this build");return}
    s:=a.shared
    path:=strings.TrimPrefix(r.URL.Path,"/api/shared/")
    if r.Method=="GET"{
        switch path{
        case "status":jsonResponse(w,200,s.status());return
        case "free-catalog":
            p,err:=configuredFreePolicy();if err!=nil{jsonError(w,409,err.Error());return}
            items,err:=s.freeCatalog(r.Context(),p);if err!=nil{jsonError(w,409,err.Error());return}
            result:=make([]map[string]any,0,len(items));for _,item:=range items{result=append(result,map[string]any{"slug":item.Slug,"name":item.Name,"version":item.Version})}
            jsonResponse(w,200,map[string]any{"releases":result});return
        case "library":lib,err:=s.library(r.Context());if err!=nil{jsonError(w,409,err.Error());return};jsonResponse(w,200,lib);return
        }
    }
    if r.Method!="POST"{jsonError(w,405,"Method not allowed");return}
    // Serialize account changes and explicit activation against each other.
    if !a.authMu.TryLock(){jsonError(w,409,"Another account or plugin operation is in progress");return};defer a.authMu.Unlock()
    if path=="free-install"{
        var payload struct{Slug string `json:"slug"`;Version string `json:"version"`}
        if err:=readBody(r,&payload);err!=nil||!isSlug(payload.Slug){jsonError(w,400,"Invalid free installation request");return}
        if _,ok:=stableReleaseVersion(payload.Version);!ok{jsonError(w,400,"Invalid stable release version");return}
        p,err:=configuredFreePolicy();if err!=nil||!hexValue(p.products[payload.Slug],16){jsonError(w,409,"Free delivery trust not configured for this product");return}
        a.mu.Lock();a.pruneJobsLocked();if a.hasActiveInstallLocked(){a.mu.Unlock();jsonError(w,409,"Another plugin operation is running");return}
        id:=randomHex(10);a.jobs[id]=&Job{ID:id,Slug:payload.Slug,State:"queued",Message:"Preparing signed free release",CreatedAt:time.Now().UTC().Format(time.RFC3339Nano)};a.mu.Unlock()
        go a.runFreeInstall(id,payload.Slug,payload.Version);jsonResponse(w,202,map[string]string{"job_id":id});return
    }
    if path=="install"||path=="rollback"{
        var payload struct{Slug string `json:"slug"`;Version string `json:"version"`;Permit string `json:"permit"`;Confirm bool `json:"confirm"`}
        if err:=readBody(r,&payload);err!=nil||!isSlug(payload.Slug){jsonError(w,400,"Invalid signed installation request");return}
        if path=="rollback"&&(!payload.Confirm||payload.Permit==""||len(payload.Permit)>512)||path=="install"&&(payload.Permit!=""||payload.Confirm){jsonError(w,400,"Explicit rollback confirmation and permit required");return}
        if _,ok:=stableReleaseVersion(payload.Version);!ok{jsonError(w,400,"Invalid stable release version");return}
        if _,err:=configuredNativePolicy();err!=nil{jsonError(w,409,"Native delivery trust not configured");return}
        a.mu.Lock()
        a.pruneJobsLocked()
        if a.hasActiveInstallLocked(){a.mu.Unlock();jsonError(w,409,"Another plugin operation is running");return}
        id:=randomHex(10)
        a.jobs[id]=&Job{ID:id,Slug:payload.Slug,State:"queued",Message:"Preparing signed release",CreatedAt:time.Now().UTC().Format(time.RFC3339Nano)}
        a.mu.Unlock()
        go a.runSharedInstallAuthorized(id,payload.Slug,payload.Version,payload.Permit)
        jsonResponse(w,202,map[string]string{"job_id":id});return
    }
    a.mu.Lock();busy:=a.hasActiveInstallLocked();a.mu.Unlock()
    if busy{jsonError(w,409,"Finish the plugin operation before changing the account");return}
    if path=="activate"{
        var payload struct{Slug string `json:"slug"`}
        if err:=readBody(r,&payload);err!=nil{jsonError(w,400,"Invalid activation request");return}
        if err:=a.activateNative(r.Context(),payload.Slug);err!=nil{jsonError(w,409,err.Error());return}
        jsonResponse(w,200,map[string]bool{"activated":true});return
    }
    // The local CSRF guard runs before this route. Only empty bodies accepted.
    var data map[string]any
    if err:=readBody(r,&data);err!=nil||data==nil||len(data)!=0{jsonError(w,400,"Empty JSON object required");return}
    var out map[string]any;var err error
    switch path{
    case "begin":out,err=s.begin(r.Context())
    case "complete":out,err=s.complete(r.Context())
    case "cancel":out=s.cancel(r.Context())
    case "logout":out=s.logout(r.Context())
    default:jsonError(w,404,"Not found");return
    }
    if err!=nil{jsonError(w,409,err.Error());return}
    jsonResponse(w,200,out)
}
func legacyBlocked(path string)bool{
    switch path{
    case "/api/account","/api/trial","/api/redeem","/api/checkout","/api/activate","/api/deactivate","/api/install","/api/settings":return true
    }
    return strings.HasPrefix(path,"/api/auth/")
}
