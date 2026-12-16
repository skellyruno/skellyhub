package core

import(
 "context"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "testing"
)
func TestRecoveryAdviceVerifiedSources(t *testing.T){
 root:=t.TempDir();p,old,next:=stagedSelectionFixture(t,root)
 ctx:=context.Background()
 if e:=InitializeApplication(ctx,root,p,old,allowFixture,healthyFixture);e!=nil{t.Fatal(e)}
 if s,e:=TryApplicationUpdate(ctx,root,p,next,allowFixture,healthyFixture);e!=nil||s.Active!=next{t.Fatal(s,e)}
 check:=func(action string,archive,previous bool){
  t.Helper();r,e:=InspectApplicationRecovery(root,p)
  if e!=nil||r.Advice.Action!=action||r.Advice.ArchiveVerified!=archive||r.Advice.PreviousVerified!=previous||r.Advice.AutomaticExecution{t.Fatal(r,e)}
 }
 check("no_repair",false,false)
 a,_,e:=verifyAppRef(root,p,next);if e!=nil{t.Fatal(e)}
 if e=os.WriteFile(a.Executable,[]byte("broken"),0600);e!=nil{t.Fatal(e)}
 check("prepare_reconstruction",true,false)
 if e=os.WriteFile(filepath.Join(a.Directory,"package.zip"),[]byte("broken archive"),0600);e!=nil{t.Fatal(e)}
 check("review_rollback",false,true)
 prior,_,e:=verifyAppRef(root,p,old);if e!=nil{t.Fatal(e)}
 if e=os.WriteFile(prior.Executable,[]byte("broken"),0600);e!=nil{t.Fatal(e)}
 check("obtain_verified_package",false,false)
}
func TestRetryLedgerSurvivesAnotherFailureAndHistoryEviction(t *testing.T){
 root:=t.TempDir();p,old,next:=stagedSelectionFixture(t,root)
 ctx:=context.Background()
 if e:=InitializeApplication(ctx,root,p,old,allowFixture,healthyFixture);e!=nil{t.Fatal(e)}
 if _,e:=TryApplicationUpdate(ctx,root,p,next,allowFixture,func(context.Context,StagedApplication)error{return ErrStartupHealthFailed});!errors.Is(e,ErrStartupHealthFailed){t.Fatal(e)}
 s,e:=readSelection(root);if e!=nil{t.Fatal(e)}
 if !containsBlocked(s.Blocked,next){t.Fatal("failure not persisted")}
 r,e:=InspectApplicationRecovery(root,p);if e!=nil||r.Advice.Action!="compatibility_review"{t.Fatal(r,e)}
 // Simulate newer failed outcomes aging the first one out of display history.
 for i:=3;i<12;i++{
  other:=ApplicationRef{fmt.Sprintf("%d.0.0",i),strings.Repeat("b",64)}
  s.Blocked,e=blockCandidate(s.Blocked,other);if e!=nil{t.Fatal(e)}
  s.Failed=&other;s.Failure=&RecoveryFailure{Reason:"startup_timeout",At:100+int64(i)}
  s.History=appendRecoveryEvent(s.History,RecoveryEvent{Active:old,Candidate:other,Outcome:"startup_timeout",At:s.Failure.At})
 }
 if e=writeSelection(root,s);e!=nil{t.Fatal(e)}
 if _,e=TryApplicationUpdate(ctx,root,p,next,func(ReleaseManifest)error{t.Fatal("retried authorization");return nil},func(context.Context,StagedApplication)error{t.Fatal("retried health probe");return nil});!errors.Is(e,ErrCandidateBlocked){t.Fatal(e)}
}
func TestRetryLedgerCapacityAndLegacyImport(t *testing.T){
 old:=ApplicationRef{"1.0.0",strings.Repeat("a",64)}
 legacy:=ApplicationRef{"2.0.0",strings.Repeat("b",64)}
 s:=ApplicationSelection{Active:old,Failed:&legacy,History:[]RecoveryEvent{{Active:old,Candidate:legacy,Outcome:"startup_timeout",At:1}}}
 list,e:=collectBlocked(s);if e!=nil||len(list)!=1||list[0]!=legacy{t.Fatal(list,e)}
 for i:=3;i<=33;i++{list,e=blockCandidate(list,ApplicationRef{fmt.Sprintf("%d.0.0",i),strings.Repeat("b",64)});if e!=nil{t.Fatal(e)}}
 if _,e=blockCandidate(list,ApplicationRef{"34.0.0",strings.Repeat("c",64)});!errors.Is(e,ErrRecoveryCapacity){t.Fatal(e)}
 s.Blocked=list
 root:=t.TempDir();if e=writeSelection(root,s);e!=nil{t.Fatal(e)}
 if _,e=readSelection(root);e!=nil{t.Fatal(e)}
 if n:=len(eligibleBlocked(list,ApplicationRef{"20.0.0",strings.Repeat("d",64)}));n!=13{t.Fatal(n)}
}
