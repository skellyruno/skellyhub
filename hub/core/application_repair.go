package core

import(
 "archive/zip"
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
 if s.Pending!=nil||s.Repair!=nil||s.Reconstructed{return empty,errors.New("existing recovery state requires review before repair")}
 return prepareRepairLocked(root,policy,s.Active)
}

func prepareRepairLocked(root string,policy ApplicationPolicy,ref ApplicationRef)(StagedApplication,error){
 var empty StagedApplication
 pkg,raw,err:=openRecoveryArchive(root,policy,ref);if err!=nil{return empty,err};defer pkg.Close()
 // StageApplication independently hashes and validates the copied archive,
 // extracts only from that copy and checks every extracted file.
 // A separate lock protects the reconstruction store; lock order is
 // always application root followed by repair root.
 repairRoot:=filepath.Join(root,"reconstruction")
 if err=os.MkdirAll(repairRoot,0700);err!=nil{return empty,err}
 if err=plainDirectory(repairRoot);err!=nil{return empty,err}
 result,err:=StageApplication(repairRoot,pkg,raw,policy);if err!=nil{return empty,err}
 if result.Version!=ref.Version||result.SHA!=ref.SHA{return empty,errors.New("reconstruction identity mismatch")}
 return result,nil
}

 // Verify the retained archive independently of the extracted tree. Caller
 // owns the returned open descriptor; no extraction or mutation here.
func openRecoveryArchive(root string,policy ApplicationPolicy,ref ApplicationRef)(*os.File,[]byte,error){
 if !validAppRef(ref){return nil,nil,errors.New("invalid recovery identity")}
 versions:=filepath.Join(root,"versions")
 if err:=plainDirectory(versions);err!=nil{return nil,nil,err}
 dir:=filepath.Join(versions,hex.EncodeToString(policy.Product[:])+"-"+ref.Version+"-"+ref.SHA)
 if err:=plainDirectory(dir);err!=nil{return nil,nil,err}
 meta,err:=openPlain(filepath.Join(dir,"manifest.bin"));if err!=nil{return nil,nil,err}
 raw,err:=io.ReadAll(io.LimitReader(meta,513));closeErr:=meta.Close()
 if err!=nil{return nil,nil,err};if closeErr!=nil{return nil,nil,closeErr}
 if len(raw)>512{return nil,nil,errors.New("invalid repair manifest")}
 m,err:=appManifest(raw,policy);if err!=nil{return nil,nil,err}
 if m.Version!=ref.Version||hex.EncodeToString(m.Digest[:])!=ref.SHA{return nil,nil,errors.New("repair source identity mismatch")}
 pkg,err:=openPlain(filepath.Join(dir,"package.zip"));if err!=nil{return nil,nil,err};

 if err=m.VerifyReader(pkg);err!=nil{pkg.Close();return nil,nil,err}
 zr,err:=zip.NewReader(pkg,m.Size);if err!=nil{pkg.Close();return nil,nil,err}
 if err=appEntries(zr,policy.Entry);err!=nil{pkg.Close();return nil,nil,err}
 return pkg,raw,nil
}
