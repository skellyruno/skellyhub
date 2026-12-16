package main

import (
    "context"
    "crypto/sha256"
    "encoding/hex"
    "encoding/json"
    "fmt"
    "net/http"
    "net/http/httptest"
    "strings"
    "sync"
    "testing"
    "time"
)

func TestSharedNativeSessionTLS(t *testing.T){
    var mu sync.Mutex
    var challenge string
    approved:=false
    request:=strings.Repeat("ab",32)
    token:=strings.Repeat("cd",32)
    calls:=[]string{}
    server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
        mu.Lock();defer mu.Unlock()
        calls=append(calls,r.URL.Path)
        w.Header().Set("Content-Type","application/json")
        var body map[string]string
        if r.Method=="POST"{if err:=json.NewDecoder(r.Body).Decode(&body);err!=nil{t.Error(err)}}
        reply:=func(v any){_ = json.NewEncoder(w).Encode(v)}
        switch r.URL.Path{
        case "/hub/v1/pair/begin":
            if r.Header.Get("Authorization")!=""||len(body)!=1{t.Error("unexpected credentials")}
            challenge=body["challenge"];if !hexValue(challenge,32){t.Error("invalid challenge")}
            reply(map[string]any{"request":request,"code":consentCode(request),"expires_in":120})
        case "/hub/v1/pair/redeem":
            v,_:=hex.DecodeString(body["verifier"]);ch:=sha256.Sum256(v)
            if body["request"]!=request||hex.EncodeToString(ch[:])!=challenge{t.Error("wrong pairing proof")}
            if !approved{w.WriteHeader(409);reply(map[string]string{"error":"approval_required"});return}
            reply(map[string]any{"token":token,"expires_in":43200})
        case "/hub/v1/library":
            if r.Header.Get("Authorization")!="Bearer "+token{t.Error("missing desktop session")}
            reply(map[string]any{"schema":"skelly-hub-library-v1","founder":true,"referral_code":strings.Repeat("a1",16),"available_credit_cents":1275,"products":[]map[string]any{{"slug":"paid","product_id":strings.Repeat("01",16),"name":"Test edition","tier":"paid","price_cents":10000,"owned":true,"devices":[]string{},"device_limit":2}}})
        case "/hub/v1/logout":
            if r.Header.Get("Authorization")!="Bearer "+token{t.Error("wrong logout session")}
            reply(map[string]bool{"signed_out":true})
        default:t.Error("unexpected route",r.URL.Path);w.WriteHeader(404)
        }
    }))
    defer server.Close()
    s,err:=newSharedConnection(server.URL,server.Client());if err!=nil{t.Fatal(err)}
    ctx:=context.Background()
    state,err:=s.begin(ctx);if err!=nil{t.Fatal(err)}
    if state["approval_url"]!=server.URL+"/hub/approve#"+request||state["code"]!=consentCode(request){t.Fatal(state)}
    if strings.Contains(fmt.Sprint(state),hex.EncodeToString(s.verifier[:])){t.Fatal("verifier leaked")}
    if _,err=s.complete(ctx);err==nil{t.Fatal("accepted before approval")}
    mu.Lock();approved=true;mu.Unlock()
    state,err=s.complete(ctx);if err!=nil{t.Fatal(err)}
    if state["signed_in"]!=true||state["pending"]!=false||strings.Contains(fmt.Sprint(state),token){t.Fatal("session leaked or not connected")}
    lib,err:=s.library(ctx);if err!=nil||!lib.Founder||lib.Available!=1275||len(lib.Products)!=1||!lib.Products[0].Owned{t.Fatal(lib,err)}
    if _,err=s.begin(ctx);err==nil{t.Fatal("replaced connected identity")}
    if s.logout(ctx)["signed_in"]!=false{t.Fatal("logout failed")}
    if _,err=s.library(ctx);err==nil{t.Fatal("signed out session accepted")}
    mu.Lock();defer mu.Unlock()
    if len(calls)!=5{t.Fatalf("unexpected calls %v",calls)}
}
func TestSharedRejectsRedirectAndBadOrigin(t *testing.T){
    for _,bad:=range []string{"http://example.com","https://a.example/path","https://a.example?x=y","https://a.example#frag","https://a:b@a.example","https://"}{
        if _,err:=newSharedConnection(bad,nil);err==nil{t.Fatal("accepted invalid origin",bad)}
    }
    var redirected bool
    target:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){redirected=true;w.WriteHeader(200)}));defer target.Close()
    source:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){http.Redirect(w,r,target.URL,307)}));defer source.Close()
    s,err:=newSharedConnection(source.URL,source.Client());if err!=nil{t.Fatal(err)}
    if _,err=s.begin(context.Background());err==nil||redirected{t.Fatal("followed redirect")}
}
func TestSharedLocalGuardAndLegacyIsolation(t *testing.T){
    s,err:=newSharedConnection("https://account.example.com",nil);if err!=nil{t.Fatal(err)}
    a:=&Hub{shared:s,sessionKey:"local-secret",cfg:Settings{DeviceID:strings.Repeat("a",32),Email:"legacy@example.invalid",ProtectedToken:"old-token"},startedAt:time.Now()}
    h:=a.requestGuard("127.0.0.1:12345")
    call:=func(method,path string,csrf bool)*httptest.ResponseRecorder{
        req:=httptest.NewRequest(method,"http://127.0.0.1:12345"+path,strings.NewReader("{}"))
        req.Header.Set("Content-Type","application/json");if csrf{req.Header.Set("X-Skelly-Hub-Token","local-secret")}
        r:=httptest.NewRecorder();h(r,req);return r
    }
    if r:=call("POST","/api/shared/begin",false);r.Code!=403{t.Fatal(r.Code)}
    for _,path:=range []string{"/api/auth/login","/api/activate","/api/install","/api/settings"}{
        if r:=call("POST",path,true);r.Code!=409{t.Fatal(path,r.Code)}
    }
    if r:=call("GET","/api/state",false);r.Code!=200||strings.Contains(r.Body.String(),"legacy@example.invalid")||strings.Contains(r.Body.String(),"old-token"){t.Fatal(r.Body.String())}
    if r:=call("GET","/api/shared/status",false);r.Code!=200||strings.Contains(r.Body.String(),"old-token"){t.Fatal(r.Body.String())}
}
