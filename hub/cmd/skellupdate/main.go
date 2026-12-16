// SkellUpdate is an independent staging helper. It never launches a package,
// replaces a running executable, modifies licenses or selects an active version.
// A future launcher must separately verify current authorization and health.
package main

import (
 "context"
 "time"
 "crypto/ed25519"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "runtime"
 "strconv"
 "skellyhub/core"
)

// Only authorized build configuration can enable staging. No command-line
// trust key, product, entrypoint or destination overrides.
var publisherKeyID, publisherPublicKey, productID, packageKind, entrypoint string
// Empty by default; separate build-pinned native application release authority.
var applicationReleaseOrigin, applicationStatusPublicKey string

func policy() (core.ApplicationPolicy,error){
 var p core.ApplicationPolicy
 k,e:=strconv.ParseUint(publisherKeyID,10,32);if e!=nil||k==0{return p,errors.New("publisher trust not provisioned")}
 key,e:=hex.DecodeString(publisherPublicKey);if e!=nil||len(key)!=32{return p,errors.New("publisher trust not provisioned")}
 id,e:=hex.DecodeString(productID);if e!=nil||len(id)!=16{return p,errors.New("product identity not provisioned")}
 kind,e:=strconv.ParseUint(packageKind,10,8);if e!=nil||(kind!=2&&kind!=3)||entrypoint==""{return p,errors.New("application format not provisioned")}
 copy(p.Product[:],id);p.Platform=byte(kind);p.Entry=entrypoint;p.Keys=map[uint32]ed25519.PublicKey{uint32(k):key}
 return p,nil
}
func readBounded(path string,max int64)([]byte,error){
 f,e:=os.Open(path);if e!=nil{return nil,e};defer f.Close()
 st,e:=f.Stat();if e!=nil||!st.Mode().IsRegular()||st.Size()<1||st.Size()>max{return nil,errors.New("invalid manifest file")}
 raw,e:=io.ReadAll(io.LimitReader(f,max+1));if e!=nil||int64(len(raw))!=st.Size(){return nil,errors.New("manifest read failed")};return raw,nil
}
func run(args []string)error{
 if len(args)==1&&args[0]=="--version"{fmt.Println("SkellUpdate staging helper 0.1.0-dev");return nil}
 if runtime.GOOS!="windows"{return errors.New("Windows application staging helper required")}
 p,e:=policy();if e!=nil{return e}
 home,e:=os.UserConfigDir();if e!=nil{return e}
 root:=filepath.Join(home,"Skelly","ApplicationStore",hex.EncodeToString(p.Product[:]))
 if len(args)==1&&args[0]=="inspect-interrupted"{
  stages,e:=core.InterruptedApplicationStages(root);if e!=nil{return e}
  return json.NewEncoder(os.Stdout).Encode(map[string]any{"interrupted_stages":stages,"active_version_changed":false})
 }
 if len(args)==1&&args[0]=="recovery-report"{
  report,e:=core.InspectApplicationRecovery(root,p);if e!=nil{return errors.New("Recovery report unavailable; managed selection requires review")}
  return json.NewEncoder(os.Stdout).Encode(report)
 }
 if len(args)==2&&args[0]=="prepare-repair"&&args[1]=="--confirm-repair"{
  result,e:=core.PrepareSelectedApplicationRepair(root,p);if e!=nil{return errors.New("Verified reconstruction unavailable; original selection preserved")}
  return json.NewEncoder(os.Stdout).Encode(map[string]any{"status":"reconstructed_not_activated","version":result.Version,"sha256":result.SHA})
 }
 if len(args)==1&&args[0]=="recover-selection"{
  s,e:=core.RecoverApplicationSelection(root,p);if e!=nil{return e}
  return json.NewEncoder(os.Stdout).Encode(s)
 }
 if len(args)==2&&args[0]=="stage-latest"&&args[1]=="--confirm-stage"{
  if p.Platform!=core.WindowsX64Hub{return errors.New("Hub application policy required")}
  statusKey,e:=hex.DecodeString(applicationStatusPublicKey);if e!=nil||len(statusKey)!=ed25519.PublicKeySize{return errors.New("application status trust not provisioned")}
  client,e:=core.NewApplicationReleaseClient(applicationReleaseOrigin,p.Product,p.Keys,statusKey,nil);if e!=nil{return e}
  ctx,cancel:=context.WithTimeout(context.Background(),3*time.Minute);defer cancel()
  raw,e:=client.Latest(ctx);if e!=nil{return e}
  if raw==nil{return errors.New("no authorized application release available")}
  file,e:=client.DownloadVerified(ctx,raw);if e!=nil{return e};defer os.Remove(file.Name());defer file.Close()
  result,e:=core.StageApplication(root,file,raw,p);if e!=nil{return e}
  if e=client.Authorize(ctx,raw);e!=nil{return errors.New("application staged but current authorization unavailable; not activated")}
  return json.NewEncoder(os.Stdout).Encode(map[string]any{"status":"staged_not_activated","version":result.Version,"sha256":result.SHA,"directory":result.Directory})
 }
 if len(args)!=4||args[0]!="stage"||args[3]!="--confirm-stage"{return errors.New("usage: SkellUpdate stage manifest.bin package.zip --confirm-stage | stage-latest --confirm-stage")}
 raw,e:=readBounded(args[1],512);if e!=nil{return e}
 f,e:=os.Open(args[2]);if e!=nil{return e};defer f.Close()
 result,e:=core.StageApplication(root,f,raw,p);if e!=nil{return e}
 return json.NewEncoder(os.Stdout).Encode(map[string]any{"status":"staged_not_activated","version":result.Version,"sha256":result.SHA,"directory":result.Directory})
}
func main(){if e:=run(os.Args[1:]);e!=nil{fmt.Fprintln(os.Stderr,e);os.Exit(1)}}
