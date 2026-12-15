package core

import (
 "bytes"
 "context"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "os"
 "path/filepath"
 "strconv"
 "strings"
 "time"
)

// All state belongs to the dedicated application store, not the application's
// customer profile. Only a trusted lifecycle coordinator may invoke these
// primitives. A signature alone is not permission to activate a release.
type ApplicationRef struct {
 Version string `json:"version"`
 SHA string `json:"sha256"`
}
type ApplicationSelection struct {
 Active ApplicationRef `json:"active"`
 Previous *ApplicationRef `json:"previous,omitempty"`
 Pending *ApplicationRef `json:"pending,omitempty"`
 Failed *ApplicationRef `json:"failed,omitempty"`
 Failure *RecoveryFailure `json:"failure,omitempty"`
 History []RecoveryEvent `json:"history,omitempty"`
 Blocked []ApplicationRef `json:"blocked,omitempty"`
 Reconstructed bool `json:"reconstructed,omitempty"`
 PreviousReconstructed bool `json:"previous_reconstructed,omitempty"`
 Repair *HealingAttempt `json:"repair,omitempty"`
}
type ApplicationHealth func(context.Context,StagedApplication) error
type ApplicationAuthorization func(ReleaseManifest) error
const selectionFile="selection-v1.json"
const maxSelectionBytes=16384

func appVersion(s string)([3]uint32,bool){
 var out [3]uint32
 parts:=strings.Split(s,".")
 if len(parts)!=3{return out,false}
 for i,p:=range parts{
  if len(p)<1||len(p)>10||len(p)>1&&p[0]=='0'{return out,false}
  for _,c:=range p{if c<'0'||c>'9'{return out,false}}
  n,e:=strconv.ParseUint(p,10,32);if e!=nil{return out,false};out[i]=uint32(n)
 }
 return out,true
}
func validAppRef(r ApplicationRef)bool{
 _,ok:=appVersion(r.Version)
 return ok&&digestString(r.SHA)&&r.SHA!=strings.Repeat("0",64)
}
func newerApp(a,b string)bool{
 x,ok:=appVersion(a);y,ok2:=appVersion(b);if !ok||!ok2{return false}
 for i:=range x{if x[i]!=y[i]{return x[i]>y[i]}}
 return false
}
func verifyAppRef(root string,policy ApplicationPolicy,r ApplicationRef)(StagedApplication,ReleaseManifest,error){
 var empty StagedApplication;var m ReleaseManifest
 if !validAppRef(r){return empty,m,errors.New("invalid application reference")}
 versions:=filepath.Join(root,"versions")
 if err:=plainDirectory(versions);err!=nil{return empty,m,err}
 dir:=filepath.Join(versions,hex.EncodeToString(policy.Product[:])+"-"+r.Version+"-"+r.SHA)
 if err:=plainDirectory(dir);err!=nil{return empty,m,err}
 f,err:=openPlain(filepath.Join(dir,"manifest.bin"));if err!=nil{return empty,m,err}
 raw,err:=io.ReadAll(io.LimitReader(f,512));f.Close();if err!=nil{return empty,m,err}
 m,err=appManifest(raw,policy);if err!=nil{return empty,m,err}
 if m.Version!=r.Version||hex.EncodeToString(m.Digest[:])!=r.SHA{return empty,m,errors.New("application reference mismatch")}
 if err=verifyApplicationTree(dir,raw,m,policy.Entry);err!=nil{return empty,m,err}
 return StagedApplication{dir,filepath.Join(dir,"app",policy.Entry),r.Version,r.SHA},m,nil
}
func readSelection(root string)(ApplicationSelection,error){
 var s ApplicationSelection
 f,err:=openPlain(filepath.Join(root,selectionFile));if err!=nil{return s,err}
 defer f.Close()
 raw,err:=io.ReadAll(io.LimitReader(f,maxSelectionBytes+1));if err!=nil{return s,err}
 if len(raw)>maxSelectionBytes{return s,errors.New("application selection exceeds limit")}
 if err=json.Unmarshal(raw,&s);err!=nil{return s,err}
 canonical,err:=json.Marshal(s)
 if err!=nil||!bytes.Equal(raw,canonical)||!validAppRef(s.Active){return s,errors.New("invalid application selection")}
 for _,r:=range []*ApplicationRef{s.Previous,s.Pending,s.Failed}{
  if r!=nil&&(!validAppRef(*r)||*r==s.Active){return s,errors.New("invalid application history")}
 }
 if s.Failure!=nil&&(s.Failed==nil||!validRecoveryFailure(*s.Failure)){return s,errors.New("invalid recovery diagnostics")}
 if !validHealingState(s){return s,errors.New("invalid self-healing state")}
 if !validBlockedCandidates(s){return s,errors.New("invalid blocked candidate ledger")}
 if !validRecoveryHistory(s.History){return s,errors.New("invalid recovery history")}
 if s.Pending!=nil&&!newerApp(s.Pending.Version,s.Active.Version){return s,errors.New("invalid pending application")}
 return s,nil
}
// Flush a complete new state before replacing the previous state. No delete
// of the old selection or recovery package on failure. Process-interruption
// protection only, not a guaranteed durable transaction on power loss.
func writeSelection(root string,s ApplicationSelection)error{
 raw,err:=json.Marshal(s);if err!=nil{return err}
 if len(raw)>maxSelectionBytes{return errors.New("selection exceeds storage limit")}
 f,err:=os.CreateTemp(root,".selection-");if err!=nil{return err}
 path:=f.Name();defer os.Remove(path)
 _,err=f.Write(raw);if err==nil{err=f.Sync()}
 closeErr:=f.Close();if err!=nil{return err};if closeErr!=nil{return closeErr}
 return replaceApplicationSelection(path,filepath.Join(root,selectionFile))
}
func withAppLock(root string)(func(),error){
 if err:=plainDirectory(root);err!=nil{return nil,err}
 return lockDirectory(root,".skelly-app.lock")
}
func probeApplication(ctx context.Context,stage StagedApplication,health ApplicationHealth)error{
 if health==nil{return errors.New("isolated application health probe required")}
 child,cancel:=context.WithTimeout(ctx,30*time.Second);defer cancel()
 if err:=child.Err();err!=nil{return err}
 if err:=health(child,stage);err!=nil{return err}
 return child.Err()
}

// Explicit initialization of a verified healthy baseline. No inference from
// arbitrary directories or latest version. The caller must separately enforce
// current release authorization and an isolated, bounded read-only probe.
func InitializeApplication(ctx context.Context,root string,policy ApplicationPolicy,baseline ApplicationRef,authorize ApplicationAuthorization,health ApplicationHealth)error{
 unlock,err:=withAppLock(root);if err!=nil{return err};defer unlock()
 if _,err=os.Lstat(filepath.Join(root,selectionFile));!os.IsNotExist(err){return errors.New("application selection already exists or inaccessible")}
 stage,m,err:=verifyAppRef(root,policy,baseline);if err!=nil{return err}
 if authorize==nil{return errors.New("release authorization required")}
 if err=authorize(m);err!=nil{return err}
 if err=probeApplication(ctx,stage,health);err!=nil{return err}
 if _,m,err=verifyAppRef(root,policy,baseline);err!=nil{return err}
 if err=authorize(m);err!=nil{return err}
 if err=ctx.Err();err!=nil{return err}
 return writeSelection(root,ApplicationSelection{Active:baseline})
}

// Recover an interrupted activation. Pending is never a selected version.
// Revalidate the previous working files before clearing the pending record.
// A corrupt or missing active version fails closed; never guess a fallback.
func recoverSelectionLocked(root string,policy ApplicationPolicy)(ApplicationSelection,error){
 s,err:=readSelection(root);if err!=nil{return s,err}
 if s.Repair!=nil&&s.Repair.Phase=="pending"{return s,errors.New("interrupted self-healing requires recovery review")}
 if _,_,err=verifySelectedApplication(root,policy,s);err!=nil{return s,err}
 if s.Pending!=nil{
  blocked,err:=collectBlocked(s);if err!=nil{return s,err}
  blocked,err=blockCandidate(blocked,*s.Pending);if err!=nil{return s,err}
  s.Blocked=blocked
  s.Failed=s.Pending;s.Pending=nil
  s.Failure=&RecoveryFailure{Reason:"activation_interrupted",At:time.Now().Unix()}
  s.History=appendRecoveryEvent(s.History,RecoveryEvent{Active:s.Active,Candidate:*s.Failed,Outcome:s.Failure.Reason,At:s.Failure.At})
  if err=writeSelection(root,s);err!=nil{return s,err}
 }
 return s,nil
}
func RecoverApplicationSelection(root string,policy ApplicationPolicy)(ApplicationSelection,error){
 unlock,err:=withAppLock(root);if err!=nil{return ApplicationSelection{},err};defer unlock()
 return recoverSelectionLocked(root,policy)
}

// Try a normal upgrade without switching the active version until the candidate
// passes the probe and is reverified. The trusted probe must honor cancellation,
// use isolated disposable data and return only after its entire process tree
// has exited. No shell, launch of normal customer mode or customer-data migration
// is performed by this coordinator. Production activation is not wired yet.
func TryApplicationUpdate(ctx context.Context,root string,policy ApplicationPolicy,next ApplicationRef,authorize ApplicationAuthorization,health ApplicationHealth)(ApplicationSelection,error){
 unlock,err:=withAppLock(root);if err!=nil{return ApplicationSelection{},err};defer unlock()
 s,err:=recoverSelectionLocked(root,policy);if err!=nil{return s,err}
 if authorize==nil||health==nil{return s,errors.New("authorization and isolated health probe required")}
 if !newerApp(next.Version,s.Active.Version){return s,errors.New("ordinary application downgrade refused")}
 blocked,err:=collectBlocked(s);if err!=nil{return s,err}
 if containsBlocked(blocked,next){return s,ErrCandidateBlocked}
 // Reserve the failure slot BEFORE any probe; never evict an eligible failure.
 reserved,err:=blockCandidate(blocked,next);if err!=nil{return s,err}
 s.Blocked=blocked
 stage,m,err:=verifyAppRef(root,policy,next);if err!=nil{return s,err}
 if err=authorize(m);err!=nil{return s,err}
 s.Pending=&next
 if err=writeSelection(root,s);err!=nil{return s,err}
 fail:=func(reason string,cause error)(ApplicationSelection,error){
  // Keep the exact previous active identity, record failed candidate and
  // never touch customer data or delete either signed version.
  s.Blocked=reserved
  s.Failed=&next;s.Pending=nil
  s.Failure=&RecoveryFailure{Reason:reason,At:time.Now().Unix()}
  s.History=appendRecoveryEvent(s.History,RecoveryEvent{Active:s.Active,Candidate:next,Outcome:reason,At:s.Failure.At})
  if e:=writeSelection(root,s);e!=nil{return s,errors.Join(cause,e)}
  return s,cause
 }
 if err=probeApplication(ctx,stage,health);err!=nil{return fail(probeFailureReason(err),err)}
 if _,m,err=verifyAppRef(root,policy,next);err!=nil{return fail("candidate_integrity",err)}
 if err=authorize(m);err!=nil{return fail("authorization_recheck",err)}
 if _,_,err=verifySelectedApplication(root,policy,s);err!=nil{return fail("baseline_integrity",err)}
 if err=ctx.Err();err!=nil{return fail("activation_cancelled",err)}
 old:=s.Active
 committed:=ApplicationSelection{Active:next,Previous:&old,PreviousReconstructed:s.Reconstructed,Blocked:eligibleBlocked(blocked,next),History:appendRecoveryEvent(s.History,RecoveryEvent{Active:old,Candidate:next,Outcome:"activation_succeeded",At:time.Now().Unix()})}
 if err=writeSelection(root,committed);err!=nil{return fail("selection_commit_failed",err)}
 return committed,nil
}
