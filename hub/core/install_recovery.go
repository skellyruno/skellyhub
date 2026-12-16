package core

import (
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "os"
 "path/filepath"
 "strings"
)

const journalName = "install-intent-v1.json"

type installIntent struct {
 Bundle string `json:"bundle"`
 PriorSHA string `json:"prior_sha"`
 NextSHA string `json:"next_sha"`
}

func digestString(s string)bool {
 b,err:=hex.DecodeString(s);return err==nil&&len(b)==32&&s==strings.ToLower(s)
}
func validBundle(s string)bool{
 return !invalidWindowsFilename(s)&&filepath.Base(s)==s&&!strings.ContainsAny(s,"/\\")&&strings.HasSuffix(strings.ToLower(s),".vst3")
}
func plainDirectory(path string)error{
 info,err:=os.Lstat(path);if err!=nil{return err}
 if !info.IsDir()||info.Mode()&os.ModeSymlink!=0{return errors.New("Unsafe recovery directory")}
 return nil
}
func plainBundle(path string)error{
 info,err:=os.Lstat(path);if err!=nil{return err}
 if info.Mode()&os.ModeSymlink!=0||(!info.IsDir()&&!info.Mode().IsRegular()){return errors.New("Unsafe recovery bundle")}
 return nil
}

// One process per settings profile; use the same kernel-owned locking
// mechanism for installer roots. A killed process cannot leave a stale lock.
func LockHubProfile(root string)(func(),error){
 if err:=os.MkdirAll(root,0700);err!=nil{return nil,err}
 return lockDirectory(root,".skelly-hub.lock")
}

func recordInstallIntent(stage string,j installIntent)error{
 if !validBundle(j.Bundle)||!digestString(j.NextSHA)||j.PriorSHA!=""&&!digestString(j.PriorSHA){return errors.New("Invalid install journal")}
 raw,err:=json.Marshal(j);if err!=nil{return err}
 f,err:=os.OpenFile(filepath.Join(stage,journalName),os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
 if err!=nil{return err}
 _,err=f.Write(raw)
 if err==nil{err=f.Sync()}
 closeErr:=f.Close()
 if err!=nil{return err};return closeErr
}
func readInstallIntent(stage string)(installIntent,error){
 var j installIntent
 if err:=plainDirectory(stage);err!=nil{return j,err}
 path:=filepath.Join(stage,journalName)
 info,err:=os.Lstat(path);if err!=nil{return j,err}
 if !info.Mode().IsRegular()||info.Size()>4096||info.Size()==0{return j,errors.New("Invalid install journal file")}
 f,err:=os.Open(path);if err!=nil{return j,err};defer f.Close()
 d:=json.NewDecoder(io.LimitReader(f,4097));d.DisallowUnknownFields()
 if err=d.Decode(&j);err!=nil{return j,err}
 var extra any;if d.Decode(&extra)!=io.EOF{return j,errors.New("Invalid trailing journal data")}
 if !validBundle(j.Bundle)||!digestString(j.NextSHA)||j.PriorSHA!=""&&!digestString(j.PriorSHA){return j,errors.New("Invalid install journal")}
 return j,nil
}
func interruptedStages(root string)([]string,error){
 f,err:=os.Open(root);if os.IsNotExist(err){return nil,nil};if err!=nil{return nil,err};defer f.Close()
 var paths []string
 for {
  entries,err:=f.ReadDir(128)
  for _,e:=range entries {
   if strings.HasPrefix(e.Name(),".skelly-staging-")||strings.HasPrefix(e.Name(),".skelly-removing-"){
    paths=append(paths,filepath.Join(root,e.Name()))
    if len(paths)>128{return nil,errors.New("Too many interrupted operations; review required")}
   }
  }
  if err==io.EOF{break};if err!=nil{return nil,err}
 }
 return paths,nil
}
func requireCleanInstallRoot(root string)error{
 paths,err:=interruptedStages(root);if err!=nil{return err}
 if len(paths)!=0{return errors.New("Interrupted plugin operation needs recovery; existing files preserved")}
 return nil
}

type RecoveryResult struct{ Restored,Review int }

// Only restore a missing previously recorded bundle from one matching journal
// and its backup. Never overwrite a present bundle, delete a recovery copy,
// promote incoming files, or guess which receipt won an interrupted commit.
// receipts is keyed by lowercase bundle filename; ambiguous receipts omitted.
func RecoverInterruptedInstalls(root string,receipts map[string]string)(RecoveryResult,error){
 var result RecoveryResult
 paths,err:=interruptedStages(root);if err!=nil||len(paths)==0{return result,err}
 if err=plainDirectory(root);err!=nil{return result,err}
 unlock,err:=lockDirectory(root,".skelly-install.lock");if err!=nil{return result,err};defer unlock()
 paths,err=interruptedStages(root);if err!=nil{return result,err}
 // Multiple interrupted transactions require operator review; no guessing.
 if len(paths)!=1{result.Review=len(paths);return result,nil}
 stage:=paths[0]
 j,err:=readInstallIntent(stage)
 if err!=nil||j.PriorSHA==""||receipts[strings.ToLower(j.Bundle)]!=j.PriorSHA{result.Review++;return result,nil}
 final:=filepath.Join(root,j.Bundle)
 if _,err=os.Lstat(final);!os.IsNotExist(err){result.Review++;return result,nil}
 backupDir:=filepath.Join(stage,"backup")
 if err=plainDirectory(backupDir);err!=nil{result.Review++;return result,nil}
 backup:=filepath.Join(backupDir,j.Bundle)
 if err=plainBundle(backup);err!=nil{result.Review++;return result,nil}
 // Hold the root lock while restoring; preserve every other staged file.
 if err=os.Rename(backup,final);err!=nil{return result,fmt.Errorf("Recovery restore failed: %w",err)}
 result.Restored++
 archive:=filepath.Join(root,".skelly-recovered-"+strings.TrimPrefix(filepath.Base(stage),".skelly-staging-"))
 if _,err=os.Lstat(archive);!os.IsNotExist(err){result.Review++;return result,nil}
 if err=os.Rename(stage,archive);err!=nil{result.Review++;return result,nil}
 return result,nil
}
