package core

import(
 "context"
 "errors"
 "os"
 "path/filepath"
 "testing"
)
func TestSelfHealingTransaction(t *testing.T){
 for _,mode:=range []string{"healthy","startup","authorization","tamper","interrupted"}{t.Run(mode,func(t *testing.T){
  root:=t.TempDir();p,old,next:=stagedSelectionFixture(t,root)
  ctx:=context.Background()
  if e:=InitializeApplication(ctx,root,p,old,allowFixture,healthyFixture);e!=nil{t.Fatal(e)}
  original,_,e:=verifyAppRef(root,p,old);if e!=nil{t.Fatal(e)}
  customer:=filepath.Join(t.TempDir(),"customer-data")
  if e=os.WriteFile(customer,[]byte("private profile"),0600);e!=nil{t.Fatal(e)}
  if e=os.WriteFile(original.Executable,[]byte("damaged"),0600);e!=nil{t.Fatal(e)}
  calls:=0
  authorize:=func(ReleaseManifest)error{calls++;if mode=="authorization"&&calls==2{return errors.New("authorization changed")};return nil}
  health:=func(c context.Context,staged StagedApplication)error{
   s,e:=readSelection(root);if e!=nil||s.Reconstructed||s.Repair==nil||s.Repair.Phase!="pending"||s.Active!=old{t.Fatal(s,e)}
   if mode=="startup"{return ErrStartupHealthFailed}
   if mode=="tamper"{return os.WriteFile(staged.Executable,[]byte("tampered"),0600)}
   return nil
  }
  if mode=="interrupted"{
   s,e:=readSelection(root);if e!=nil{t.Fatal(e)}
   s.Repair=&HealingAttempt{Target:old,Phase:"pending",Reason:"repair_started",At:1}
   if e=writeSelection(root,s);e!=nil{t.Fatal(e)}
   s,e=RecoverInterruptedHealing(root,p)
   if e!=nil||s.Repair.Phase!="failed"||s.Repair.Reason!="activation_interrupted"||s.Reconstructed{t.Fatal(s,e)}
  }else{
   s,e:=TrySelfHealing(ctx,root,p,authorize,health)
   if mode=="healthy"{
    if e!=nil||!s.Reconstructed||s.Active!=old||s.Repair.Phase!="verified"{t.Fatal(s,e)}
    rebuilt,_,e:=verifySelectedApplication(root,p,s);if e!=nil||rebuilt.Directory==original.Directory{t.Fatal(rebuilt,e)}
    report,e:=InspectApplicationRecovery(root,p);if e!=nil||!report.ActiveIntegrityVerified{t.Fatal(report,e)}
    if _,e=RecoverApplicationSelection(root,p);e!=nil{t.Fatal(e)}
    // Subsequent upgrade keeps the verified reconstructed previous location.
    s,e=TryApplicationUpdate(ctx,root,p,next,allowFixture,healthyFixture)
    if e!=nil||s.Active!=next||s.Reconstructed||!s.PreviousReconstructed{t.Fatal(s,e)}
    if _,_,e=verifyPreviousApplication(root,p,s);e!=nil{t.Fatal(e)}
   }else{
    if e==nil||s.Reconstructed||s.Active!=old||s.Repair==nil||s.Repair.Phase!="failed"{t.Fatal(s,e)}
    if _,e=TrySelfHealing(ctx,root,p,func(ReleaseManifest)error{t.Fatal("repeated repair");return nil},healthyFixture);e==nil{t.Fatal("retry allowed")}
    report,e:=InspectApplicationRecovery(root,p);if e!=nil||report.Advice.Action!="manual_review"{t.Fatal(report,e)}
   }
  }
  if b,e:=os.ReadFile(original.Executable);e!=nil||string(b)!="damaged"{t.Fatal("original modified",e)}
  if b,e:=os.ReadFile(customer);e!=nil||string(b)!="private profile"{t.Fatal("profile modified",e)}
 })}
}
func TestHealthyApplicationDoesNotRepair(t *testing.T){
 root:=t.TempDir();p,old,_:=stagedSelectionFixture(t,root)
 if e:=InitializeApplication(context.Background(),root,p,old,allowFixture,healthyFixture);e!=nil{t.Fatal(e)}
 s,e:=TrySelfHealing(context.Background(),root,p,func(ReleaseManifest)error{t.Fatal("unneeded authorization");return nil},func(context.Context,StagedApplication)error{t.Fatal("unneeded launch");return nil})
 if e!=nil||s.Reconstructed||s.Repair!=nil{t.Fatal(s,e)}
}
