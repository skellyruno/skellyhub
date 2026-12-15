package main

import (
 "bytes"
 "context"
 "encoding/json"
 "errors"
 "io"
 "net"
 "net/http"
 "regexp"
 "strconv"
 "strings"
 "time"
)

// The health-only mode executes before opening the real profile, loading
// credentials, recovering installs, starting a browser or contacting a server.
// It proves embedded assets and the native loopback request guard work. It
// intentionally does not test customer-mode migrations or full browser launch.
func startupHealth(expected string)error{
 // A development or differently versioned binary must never satisfy a stable
 // release's health gate, even when the executable bytes are validly signed.
 if !regexp.MustCompile(`^(0|[1-9][0-9]{0,9})\.(0|[1-9][0-9]{0,9})\.(0|[1-9][0-9]{0,9})$`).MatchString(expected)||expected!=HubVersion{return errors.New("startup health version mismatch")}
 for _,part:=range strings.Split(expected,"."){if _,err:=strconv.ParseUint(part,10,32);err!=nil{return errors.New("invalid startup health version")}}
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 catalog,err:=assetFS.ReadFile("ui/catalog.json");if err!=nil{return err}
 var offline Catalog
 if json.Unmarshal(catalog,&offline)!=nil||len(offline.Products)==0{return errors.New("invalid embedded catalog")}
 a:=&Hub{sessionKey:randomHex(32)}
 listener,err:=net.Listen("tcp","127.0.0.1:0");if err!=nil{return err}
 defer listener.Close()
 host:=listener.Addr().String()
 guard:=a.requestGuard(host)
 // Restrict the ephemeral health server to read-only boot and static files,
 // plus one deliberately unauthorized POST to exercise the token guard.
 handler:=http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  if r.Method=="GET"&&(r.URL.Path=="/api/boot"||r.URL.Path=="/"||r.URL.Path=="/ui/app.js"||r.URL.Path=="/ui/style.css"){guard(w,r);return}
  if r.Method=="POST"&&r.URL.Path=="/api/ping"&&r.Header.Get("X-Skelly-Hub-Token")!=a.sessionKey{guard(w,r);return}
  http.Error(w,"health mode only",http.StatusForbidden)
 })
 srv:=&http.Server{Handler:handler,ReadHeaderTimeout:time.Second,WriteTimeout:time.Second}
 defer srv.Close()
 go srv.Serve(listener)
 transport:=&http.Transport{Proxy:nil,DisableKeepAlives:true};defer transport.CloseIdleConnections()
 client:=&http.Client{Transport:transport,Timeout:2*time.Second,CheckRedirect:func(*http.Request,[]*http.Request)error{return errors.New("health redirect forbidden")}}
 get:=func(method,path,overrideHost string,status int)([]byte,error){
  req,err:=http.NewRequestWithContext(ctx,method,"http://"+host+path,nil);if err!=nil{return nil,err}
  if overrideHost!=""{req.Host=overrideHost}
  res,err:=client.Do(req);if err!=nil{return nil,err};defer res.Body.Close()
  if res.StatusCode!=status{return nil,errors.New("unexpected health HTTP response")}
  raw,err:=io.ReadAll(io.LimitReader(res.Body,4*1024*1024+1))
  if err!=nil||len(raw)>4*1024*1024{return nil,errors.New("invalid health response size")}
  return raw,nil
 }
 raw,err:=get("GET","/api/boot","",200);if err!=nil{return err}
 var boot struct{CSRF string;Version string}
 if json.Unmarshal(raw,&boot)!=nil||boot.CSRF!=a.sessionKey||boot.Version!=HubVersion{return errors.New("invalid health boot response")}
 for _,pair:=range [][2]string{{"/","ui/index.html"},{"/ui/app.js","ui/app.js"},{"/ui/style.css","ui/style.css"}}{
  actual,err:=get("GET",pair[0],"",200);if err!=nil{return err}
  expected,err:=assetFS.ReadFile(pair[1]);if err!=nil||len(expected)==0||!bytes.Equal(actual,expected){return errors.New("health asset mismatch")}
 }
 if _,err=get("GET","/api/boot","invalid.example",403);err!=nil{return err}
 if _,err=get("POST","/api/ping","",403);err!=nil{return err}
 return ctx.Err()
}
