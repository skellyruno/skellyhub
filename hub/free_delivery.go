package main

import (
 "bytes"
 "context"
 "crypto/ed25519"
 "encoding/base64"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "net/http"
 "os"
 "path/filepath"
 "time"
 "skellyhub/core"
)

// Explicit owner-approved free-product pins, separate from paid license policy.
// No configured default, no server-selected tier or trust-on-first-use.
var freeProductMapJSON string
type freePolicy struct{ products map[string]string; keys map[uint32]ed25519.PublicKey }
func configuredFreePolicy()(freePolicy,error){
 k,pub,all,err:=releaseTrustConfig(releaseTrustKeyID,releaseTrustKeyHex,releaseProductMapJSON)
 if err!=nil{return freePolicy{},err}
 var products map[string]string
 if json.Unmarshal([]byte(freeProductMapJSON),&products)!=nil||len(products)==0||len(products)>256{return freePolicy{},errors.New("Free product policy not configured")}
 for slug,id:=range products{if !isSlug(slug)||!hexValue(id,16)||all[slug]!=id{return freePolicy{},errors.New("Invalid free product pin")}}
 return freePolicy{products,map[uint32]ed25519.PublicKey{k:pub}},nil
}
type freeListing struct{
 Slug string `json:"slug"`
 Name string `json:"name"`
 ProductID string `json:"product_id"`
 Version string `json:"version"`
 Manifest string `json:"manifest"`
 Size int64 `json:"size"`
}
func(s *sharedConnection) freeCatalog(ctx context.Context,p freePolicy)([]freeListing,error){
 var response struct{Schema string `json:"schema"`;Releases []freeListing `json:"releases"`}
 if len(p.products)==0||len(p.keys)==0{return nil,errors.New("Free delivery trust not configured")}
 if err:=s.remote(ctx,"GET","free/catalog",nil,false,&response);err!=nil{return nil,err}
 if response.Schema!="skelly-free-releases-v1"||len(response.Releases)>256{return nil,errors.New("Invalid free catalog")}
 out:=make([]freeListing,0);seen:=map[string]bool{}
 for _,item:=range response.Releases{
  id,ok:=p.products[item.Slug];if !ok{continue}
  if item.ProductID!=id||len(item.Name)==0||len(item.Name)>400||len(item.Manifest)>512{return nil,errors.New("Invalid free product identity")}
  if _,ok:=stableReleaseVersion(item.Version);!ok{return nil,errors.New("Invalid free release version")}
  raw,err:=base64.StdEncoding.Strict().DecodeString(item.Manifest);if err!=nil{return nil,err}
  m,err:=core.VerifyReleaseManifest(raw,p.keys);if err!=nil{return nil,err}
  if hex.EncodeToString(m.Product[:])!=id||m.Version!=item.Version||m.Size!=item.Size{return nil,errors.New("Free manifest identity mismatch")}
  key:=item.Slug+":"+item.Version;if seen[key]{return nil,errors.New("Duplicate free release")};seen[key]=true
  out=append(out,item)
 }
 return out,nil
}
func(s *sharedConnection) downloadFree(ctx context.Context,slug,version,folder string,p freePolicy)(*os.File,core.ReleaseManifest,error){
 var zero core.ReleaseManifest
 items,err:=s.freeCatalog(ctx,p);if err!=nil{return nil,zero,err}
 var selected freeListing
 for _,item:=range items{if item.Slug==slug&&item.Version==version{selected=item;break}}
 if selected.Manifest==""{return nil,zero,errors.New("Pinned free release unavailable")}
 raw,err:=base64.StdEncoding.Strict().DecodeString(selected.Manifest);if err!=nil{return nil,zero,err}
 m,err:=core.VerifyReleaseManifest(raw,p.keys);if err!=nil{return nil,zero,err}
 body,_:=json.Marshal(map[string]string{"manifest":selected.Manifest})
 req,err:=http.NewRequestWithContext(ctx,"POST",s.origin+"/hub/v1/free/download",bytes.NewReader(body));if err!=nil{return nil,zero,err}
 req.Header.Set("Content-Type","application/json");req.Header.Set("Accept","application/octet-stream")
 // Never forward the account bearer, cookies, device ID or activation proof.
 client:=*s.client;client.Timeout=15*time.Minute
 res,err:=client.Do(req);if err!=nil{return nil,zero,errors.New("Free delivery unavailable")}
 defer res.Body.Close()
 if res.StatusCode!=200||res.Header.Get("Content-Type")!="application/octet-stream"||res.ContentLength>=0&&res.ContentLength!=m.Size{return nil,zero,errors.New("Free delivery denied or package size mismatch")}
 f,err:=os.CreateTemp(folder,"skelly-free-*.zip");if err!=nil{return nil,zero,err}
 ok:=false;defer func(){if !ok{f.Close();os.Remove(f.Name())}}()
 n,err:=io.Copy(f,io.LimitReader(res.Body,m.Size+1));if err!=nil||n!=m.Size{return nil,zero,errors.New("Free package transfer incomplete or oversized")}
 if _,err=f.Seek(0,io.SeekStart);err!=nil{return nil,zero,err}
 if err=m.VerifyReader(f);err!=nil{return nil,zero,err}
 if _,err=f.Seek(0,io.SeekStart);err!=nil{return nil,zero,err}
 ok=true;return f,m,nil
}
func(a *Hub) runFreeInstall(job,slug,version string){
 a.setJob(job,"running",4,"Checking signed free release",nil)
 ctx,cancel:=context.WithTimeout(context.Background(),15*time.Minute);defer cancel()
 err:=a.performFreeInstall(ctx,job,slug,version)
 if err!=nil{a.setJob(job,"failed",0,"Installation failed",err);return}
 a.setJob(job,"completed",100,"Installed verified free release. Rescan your DAW.",nil)
}
func(a *Hub) performFreeInstall(ctx context.Context,job,slug,version string)error{
 a.installMu.Lock();defer a.installMu.Unlock()
 a.authMu.Lock();defer a.authMu.Unlock()
 if a.shared==nil{return errors.New("Shared authority unavailable")}
 p,err:=configuredFreePolicy();if err!=nil{return err}
 if !hexValue(p.products[slug],16){return errors.New("Product not pinned as free")}
 if _,ok:=stableReleaseVersion(version);!ok{return errors.New("Invalid stable release version")}
 folder:=filepath.Join(a.root,"Downloads")
 if err=os.MkdirAll(folder,0700);err!=nil{return err}
 a.setJob(job,"running",15,"Downloading signed free package",nil)
 f,m,err:=a.shared.downloadFree(ctx,slug,version,folder,p)
 if err!=nil{return err};defer os.Remove(f.Name());defer f.Close()
 a.setJob(job,"running",85,"Installing verified VST3 bundle",nil)
 if err=a.installSharedStaged(slug,f,m);err!=nil{return err}
 a.mu.Lock();if j:=a.jobs[job];j!=nil{j.Version=m.Version};a.mu.Unlock()
 return nil
}
