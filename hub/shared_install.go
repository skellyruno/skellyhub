package main

import (
 "context"
 "crypto/ed25519"
 "encoding/hex"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "time"
 "skellyhub/core"
)

// Only canonical stable major.minor.patch versions can participate in the
// automatic upgrade lane. Ambiguous legacy versions require manual review.
func stableReleaseVersion(v string)([3]uint32,bool){
 var out [3]uint32
 parts:=strings.Split(v,".")
 if len(parts)!=3{return out,false}
 for i,p:=range parts{
  n,err:=strconv.ParseUint(p,10,32)
  if err!=nil||strconv.FormatUint(n,10)!=p{return out,false}
  out[i]=uint32(n)
 }
 return out,true
}
func compareRelease(a,b [3]uint32)int{
 for i:=range a{if a[i]<b[i]{return -1};if a[i]>b[i]{return 1}}
 return 0
}
func allowedUpgrade(previous,previousSHA,next,nextSHA string)error{
 n,ok:=stableReleaseVersion(next);if !ok{return errors.New("Only stable numbered releases can be installed automatically")}
 if previous==""{return nil}
 p,ok:=stableReleaseVersion(previous);if !ok{return errors.New("Existing version needs migration review; no files changed")}
 cmp:=compareRelease(n,p)
 if cmp<0{return errors.New("Automatic downgrade refused")}
 if cmp==0&&!strings.EqualFold(previousSHA,nextSHA){return errors.New("Same version has different package identity")}
 return nil
}

func(a *Hub) installSharedStaged(slug string,f *os.File,m core.ReleaseManifest)error{
 return a.installSharedStagedAuthorized(slug,f,m,"")
}
func(a *Hub) installSharedStagedAuthorized(slug string,f *os.File,m core.ReleaseManifest,permit string)error{
 sha:=hex.EncodeToString(m.Digest[:])
 root,err:=core.InspectVerifiedOpened(f,sha);if err!=nil{return err}
 bundle:=filepath.Base(filepath.FromSlash(root))
 a.mu.Lock()
 prior,exists:=a.cfg.Installed[slug]
 target:=preferredVST3Dir(a.cfg.InstallLocation)
 if exists{
  target=managedRootForPath(prior.Path)
  if target==""||!safeManagedPath(target,prior.Path)||!strings.EqualFold(filepath.Base(prior.Path),bundle){a.mu.Unlock();return errors.New("Existing install path or bundle changed; review required")}
  if err=checkInstallPolicy(prior,true,m,permit);err!=nil{a.mu.Unlock();return err}
 }else if err=checkInstallPolicy(prior,false,m,permit);err!=nil{a.mu.Unlock();return err}
 upcoming:=filepath.Join(target,bundle)
 for other,r:=range a.cfg.Installed{
  if other!=slug&&strings.EqualFold(filepath.Clean(r.Path),filepath.Clean(upcoming)){a.mu.Unlock();return errors.New("Another product owns this bundle path")}
 }
 a.mu.Unlock()
 _,err=core.InstallVST3OpenedJournaled(f,sha,target,bundle,prior.SHA,exists,func(path string)error{
  a.mu.Lock();defer a.mu.Unlock()
  a.cfg.Installed[slug]=Receipt{Slug:slug,Version:m.Version,Path:path,InstalledAt:time.Now().UTC().Format(time.RFC3339),SHA:sha}
  if err:=a.saveLocked();err!=nil{
   if exists{a.cfg.Installed[slug]=prior}else{delete(a.cfg.Installed,slug)}
   return err
  }
  return nil
 })
 return err
}

func(a *Hub) performSharedInstall(ctx context.Context,job,slug,version,permit string)error{
 a.installMu.Lock();defer a.installMu.Unlock()
 a.authMu.Lock();defer a.authMu.Unlock()
 if a.shared==nil{return errors.New("Shared authority unavailable")}
 p,err:=configuredNativePolicy();if err!=nil{return err}
 id:=p.products[slug];if !hexValue(id,16){return errors.New("Product not pinned in this build")}
 if _,ok:=stableReleaseVersion(version);!ok{return errors.New("Invalid stable release version")}
 lib,err:=a.shared.library(ctx);if err!=nil{return err}
 allowed:=false
 for _,item:=range lib.Products{if item.Slug==slug&&item.ProductID==id&&item.Tier=="paid"&&item.Owned{allowed=true;break}}
 if !allowed{return errors.New("Verified paid entitlement required")}
 k,pub,_,err:=releaseTrustConfig(releaseTrustKeyID,releaseTrustKeyHex,releaseProductMapJSON);if err!=nil{return err}
 a.setJob(job,"running",15,"Downloading signed release",nil)
 folder:=filepath.Join(a.root,"Downloads")
 if err=os.MkdirAll(folder,0700);err!=nil{return err}
 f,m,err:=a.shared.downloadVerifiedPackage(ctx,id,version,folder,map[uint32]ed25519.PublicKey{k:pub})
 if err!=nil{return err};defer os.Remove(f.Name());defer f.Close()
 // Check rollback/version policy before consuming any device slot.
 a.mu.Lock();old,exists:=a.cfg.Installed[slug];a.mu.Unlock()
 if err=checkInstallPolicy(old,exists,m,permit);err!=nil{return err}
 a.setJob(job,"running",65,"Verifying persistent offline license",nil)
 if err=persistNativeActivation(ctx,a.shared,p,id);err!=nil{return err}
 a.setJob(job,"running",85,"Installing verified VST3 bundle",nil)
 if err=a.installSharedStagedAuthorized(slug,f,m,permit);err!=nil{return fmt.Errorf("Signed installation failed: %w",err)}
 a.mu.Lock();if j:=a.jobs[job];j!=nil{j.Version=m.Version};a.mu.Unlock()
 return nil
}
func(a *Hub) runSharedInstall(job,slug,version string){a.runSharedInstallAuthorized(job,slug,version,"")}
func(a *Hub) runSharedInstallAuthorized(job,slug,version,permit string){
 a.setJob(job,"running",4,"Checking shared ownership and release",nil)
 ctx,cancel:=context.WithTimeout(context.Background(),15*time.Minute);defer cancel()
 if err:=a.performSharedInstall(ctx,job,slug,version,permit);err!=nil{a.setJob(job,"failed",0,"Installation failed",err);return}
 a.setJob(job,"completed",100,"Installed verified release. Rescan your DAW.",nil)
}
