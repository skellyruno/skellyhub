package core

import (
 "context"
 "errors"
 "path/filepath"
 "time"
)

// A single attempted repair of the current signed identity. A pending or
// failed attempt is never silently retried. The original package is retained.
type HealingAttempt struct {
 Target ApplicationRef `json:"target"`
 Phase string `json:"phase"`
 Reason string `json:"reason"`
 At int64 `json:"at"`
}
func validHealingState(s ApplicationSelection)bool{
 if s.PreviousReconstructed&&s.Previous==nil{return false}
 if s.Repair==nil{return !s.Reconstructed}
 h:=s.Repair
 if h.Target!=s.Active||h.At<=0||h.At>253402300799{return false}
 switch h.Phase{
 case "pending":return !s.Reconstructed&&s.Pending==nil&&h.Reason=="repair_started"
 case "failed":return !s.Reconstructed&&s.Pending==nil&&(h.Reason=="repair_staging_failed"||validRecoveryFailure(RecoveryFailure{Reason:h.Reason,At:h.At}))
 case "verified":return s.Reconstructed&&h.Reason=="repair_verified"
 }
 return false
}
func verifySelectedApplication(root string,p ApplicationPolicy,s ApplicationSelection)(StagedApplication,ReleaseManifest,error){
 if s.Reconstructed{
  root=filepath.Join(root,"reconstruction")
  if err:=plainDirectory(root);err!=nil{return StagedApplication{},ReleaseManifest{},err}
 }
 return verifyAppRef(root,p,s.Active)
}
func verifyPreviousApplication(root string,p ApplicationPolicy,s ApplicationSelection)(StagedApplication,ReleaseManifest,error){
 if s.Previous==nil{return StagedApplication{},ReleaseManifest{},errors.New("no previous application")}
 if s.PreviousReconstructed{
  root=filepath.Join(root,"reconstruction")
  if err:=plainDirectory(root);err!=nil{return StagedApplication{},ReleaseManifest{},err}
 }
 return verifyAppRef(root,p,*s.Previous)
}

// Trusted lifecycle integration only. No normal-mode launch or executable
// replacement; selects the exact signed identity in the reconstruction root.
// The caller must establish stopped-process/lifecycle ownership, current
// release authorization and an isolated, bounded, application-specific probe.
// No public HTTP or CLI execution route is enabled by this function.
func TrySelfHealing(ctx context.Context,root string,p ApplicationPolicy,authorize ApplicationAuthorization,health ApplicationHealth)(ApplicationSelection,error){
 unlock,err:=withAppLock(root);if err!=nil{return ApplicationSelection{},err};defer unlock()
 s,err:=readSelection(root);if err!=nil{return s,err}
 if s.Pending!=nil||s.Repair!=nil||s.Reconstructed{return s,errors.New("recovery attempt requires operator review")}
 if authorize==nil||health==nil{return s,errors.New("authorization and isolated health probe required")}
 if err=ctx.Err();err!=nil{return s,err}
 if _,_,err=verifySelectedApplication(root,p,s);err==nil{return s,nil}
 pkg,raw,err:=openRecoveryArchive(root,p,s.Active);if err!=nil{return s,err};pkg.Close()
 m,err:=appManifest(raw,p);if err!=nil{return s,err}
 if err=authorize(m);err!=nil{return s,err}
 if err=ctx.Err();err!=nil{return s,err}
 s.Repair=&HealingAttempt{Target:s.Active,Phase:"pending",Reason:"repair_started",At:time.Now().Unix()}
 if err=writeSelection(root,s);err!=nil{return s,err}
 fail:=func(reason string,cause error)(ApplicationSelection,error){
  s.Repair=&HealingAttempt{Target:s.Active,Phase:"failed",Reason:reason,At:time.Now().Unix()}
  if e:=writeSelection(root,s);e!=nil{return s,errors.Join(cause,e)}
  return s,cause
 }
 stage,err:=prepareRepairLocked(root,p,s.Active);if err!=nil{return fail("repair_staging_failed",err)}
 if err=probeApplication(ctx,stage,health);err!=nil{return fail(probeFailureReason(err),err)}
 _,m,err=verifyAppRef(filepath.Join(root,"reconstruction"),p,s.Active)
 if err!=nil{return fail("candidate_integrity",err)}
 if err=authorize(m);err!=nil{return fail("authorization_recheck",err)}
 if err=ctx.Err();err!=nil{return fail("activation_cancelled",err)}
 committed:=s
 committed.Reconstructed=true
 committed.Repair=&HealingAttempt{Target:s.Active,Phase:"verified",Reason:"repair_verified",At:time.Now().Unix()}
 if err=writeSelection(root,committed);err!=nil{return fail("selection_commit_failed",err)}
 return committed,nil
}

// Resolve a persisted interrupted repair without launching or selecting
// anything. Even a fully staged reconstruction must not become active
// after an interruption unless a future explicit reviewed transaction permits it.
func RecoverInterruptedHealing(root string,p ApplicationPolicy)(ApplicationSelection,error){
 unlock,err:=withAppLock(root);if err!=nil{return ApplicationSelection{},err};defer unlock()
 s,err:=readSelection(root);if err!=nil{return s,err}
 if s.Repair==nil||s.Repair.Phase!="pending"{return s,nil}
 s.Repair=&HealingAttempt{Target:s.Active,Phase:"failed",Reason:"activation_interrupted",At:time.Now().Unix()}
 if err=writeSelection(root,s);err!=nil{return s,err}
 return s,nil
}
