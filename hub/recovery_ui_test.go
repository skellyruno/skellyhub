package main

import(
 "net/http/httptest"
 "strings"
 "testing"
)
func TestRecoveryReportLocalBoundaryAndUnprovisionedBuild(t *testing.T){
 a:=&Hub{sessionKey:"recovery-fixture-token"}
 const host="127.0.0.1:12345"
 for _,c:=range []struct{token,origin string;status int}{
  {"","",403},{"recovery-fixture-token","https://other.example",403},{"recovery-fixture-token","",200},
 }{
  r:=httptest.NewRequest("POST","http://"+host+"/api/recovery/report",strings.NewReader("{}"))
  r.Header.Set("X-Skelly-Hub-Token",c.token);r.Header.Set("Origin",c.origin)
  w:=httptest.NewRecorder();a.requestGuard(host)(w,r)
  if w.Code!=c.status{t.Fatal(w.Code,w.Body.String())}
  if c.status==200&&!strings.Contains(w.Body.String(),"not_configured"){t.Fatal(w.Body.String())}
 }
}
