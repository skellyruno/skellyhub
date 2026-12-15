package core

import(
 "encoding/hex"
 "errors"
 "io"
 "os"
 "path/filepath"
)

// Reconstruct the exact currently selected release into an independent
// repair store, never alter selection, damaged files, profile or licenses.
// A trusted launcher must still prove the application is stopped and
// authorize the eventual replacement. The original archive and manifest
// are verified even if the extracted app tree is no longer intact.
func PrepareSelectedApplicationRepair(root string,policy ApplicationPolicy)(StagedApplication,error){
 var empty StagedApplication
 unlock,err:=withAppLock(root);if err!=nil{return empty,err};defer unlock()
 s,err:=readSelection(root);if err!=nil{return empty,err}
 if s.Pending!=nil{return empty,errors.New("pending activation requires recovery review before repair")}
 versions:=filepath.Join(root,"versions")
 if err=plainDirectory(versions);err!=nil{return empty,err}
 dir:=filepath.Join(versions,hex.EncodeToString(policy.Product[:])+"-"+s.Active.Version+"-"+s.Active.SHA)
 if err=plainDirectory(dir);err!=nil{return empty,err}
 meta,err:=openPlain(filepath.Join(dir,"manifest.bin"));if err!=nil{return empty,err}
 raw,err:=io.ReadAll(io.LimitReader(meta,513));closeErr:=meta.Close()
 if err!=nil{return empty,err};if closeErr!=nil{return empty,closeErr}
 if len(raw)>512{return empty,errors.New("invalid repair manifest")}
 m,err:=appManifest(raw,policy);if err!=nil{return empty,err}
 if m.Version!=s.Active.Version||hex.EncodeToString(m.Digest[:])!=s.Active.SHA{return empty,errors.New("repair source identity mismatch")}
 pkg,err:=openPlain(filepath.Join(dir,"package.zip"));if err!=nil{return empty,err};defer pkg.Close()
 // StageApplication independently hashes and validates the copied archive,
 // extracts only from that copy and checks every extracted file.
 // A separate lock protects the reconstruction store; lock order is
 // always application root followed by repair root.
 repairRoot:=filepath.Join(root,"reconstruction")
 if err=os.MkdirAll(repairRoot,0700);err!=nil{return empty,err}
 if err=plainDirectory(repairRoot);err!=nil{return empty,err}
 result,err:=StageApplication(repairRoot,pkg,raw,policy);if err!=nil{return empty,err}
 if result.Version!=s.Active.Version||result.SHA!=s.Active.SHA{return empty,errors.New("reconstruction identity mismatch")}
 return result,nil
}
