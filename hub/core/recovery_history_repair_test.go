package core

import (
 "context"
 "encoding/json"
 "errors"
 "os"
 "path/filepath"
 "strings"
 "testing"
)
func TestRecoveryHistoryRetainedAcrossSuccess(t *testing.T){
 root:=t.TempDir();p,old,next:=stagedSelectionFixture(t,root)
 ctx:=context.Background()
 if e:=InitializeApplication(ctx,root,p,old,allowFixture,healthyFixture);e!=nil{t.Fatal(e)}
 // Model an existing failed attempt with a distinct candidate identity.
 prior:=ApplicationRef{"1.1.0",strings.Repeat("b",64)}
 s:=ApplicationSelection{Active:old,Failed:&prior,Failure:&RecoveryFailure{Reason:"startup_timeout",At:100},
  History:[]RecoveryEvent{{Active:old,Candidate:prior,Outcome:"startup_timeout",At:100}}}
 if e:=writeSelection(root,s);e!=nil{t.Fatal(e)}
 s,e:=TryApplicationUpdate(ctx,root,p,next,allowFixture,healthyFixture)
 if e!=nil||s.Active!=next||len(s.History)!=2||s.History[0].Outcome!="startup_timeout"||s.History[1].Outcome!="activation_succeeded"{t.Fatal(s,e)}
 report,e:=InspectApplicationRecovery(root,p);if e!=nil||len(report.Selection.History)!=2{t.Fatal(report,e)}
}
func TestRecoveryHistoryBoundAndCanonicalSize(t *testing.T){
 old:=ApplicationRef{"4294967294.4294967295.4294967295",strings.Repeat("a",64)}
 next:=ApplicationRef{"4294967295.4294967295.4294967295",strings.Repeat("b",64)}
 var history []RecoveryEvent
 for i:=int64(1);i<=20;i++{history=appendRecoveryEvent(history,RecoveryEvent{Active:old,Candidate:next,Outcome:"startup_containment_failed",At:253402300700+i})}
 if len(history)!=8||history[0].At!=253402300713||!validRecoveryHistory(history){t.Fatal(history)}
 s:=ApplicationSelection{Active:old,Previous:&ApplicationRef{"1.0.0",strings.Repeat("c",64)},Pending:&next,Failed:&next,Failure:&RecoveryFailure{Reason:"startup_containment_failed",At:253402300799},History:history}
 raw,e:=json.Marshal(s);if e!=nil||len(raw)>4096{t.Fatal(len(raw),e)}
 root:=t.TempDir();if e=writeSelection(root,s);e!=nil{t.Fatal(e)}
 if _,e=readSelection(root);e!=nil{t.Fatal(e)}
 s.History[0].Outcome="private customer path";if e=writeSelection(root,s);e!=nil{t.Fatal(e)}
 if _,e=readSelection(root);e==nil{t.Fatal("unrecognized history accepted")}
}
func TestReconstructExactSelectedApplication(t *testing.T){
 root:=t.TempDir();p,old,next:=stagedSelectionFixture(t,root)
 if e:=InitializeApplication(context.Background(),root,p,old,allowFixture,healthyFixture);e!=nil{t.Fatal(e)}
 selected,_,e:=verifyAppRef(root,p,old);if e!=nil{t.Fatal(e)}
 journal:=filepath.Join(root,selectionFile)
 before,e:=os.ReadFile(journal);if e!=nil{t.Fatal(e)}
 customer:=filepath.Join(t.TempDir(),"settings.json")
 if e=os.WriteFile(customer,[]byte("private profile sentinel"),0600);e!=nil{t.Fatal(e)}
 if e=os.WriteFile(selected.Executable,[]byte("damaged"),0600);e!=nil{t.Fatal(e)}
 report,e:=InspectApplicationRecovery(root,p);if e!=nil||report.ActiveIntegrityVerified{t.Fatal(report,e)}
 rebuilt,e:=PrepareSelectedApplicationRepair(root,p);if e!=nil{t.Fatal(e)}
 if rebuilt.SHA!=old.SHA||rebuilt.Version!=old.Version||rebuilt.Directory==selected.Directory{t.Fatal(rebuilt)}
 if b,e:=os.ReadFile(rebuilt.Executable);e!=nil||string(b)!="prior fixture"{t.Fatal("reconstruction differs",e)}
 if b,e:=os.ReadFile(selected.Executable);e!=nil||string(b)!="damaged"{t.Fatal("original evidence changed",e)}
 if b,e:=os.ReadFile(journal);e!=nil||string(b)!=string(before){t.Fatal("selection changed",e)}
 if b,e:=os.ReadFile(customer);e!=nil||string(b)!="private profile sentinel"{t.Fatal("profile changed",e)}
 if _,_,e=verifyAppRef(root,p,next);e!=nil{t.Fatal("other version changed",e)}
 again,e:=PrepareSelectedApplicationRepair(root,p);if e!=nil||again!=rebuilt{t.Fatal("verified reuse failed",again,e)}
 if e=os.WriteFile(filepath.Join(selected.Directory,"package.zip"),[]byte("bad archive"),0600);e!=nil{t.Fatal(e)}
 if _,e=PrepareSelectedApplicationRepair(root,p);e==nil{t.Fatal("corrupt retained archive accepted")}
}
func TestRepairRejectsPendingAndWrongManifest(t *testing.T){
 root:=t.TempDir();p,old,next:=stagedSelectionFixture(t,root)
 if e:=InitializeApplication(context.Background(),root,p,old,allowFixture,healthyFixture);e!=nil{t.Fatal(e)}
 a,_,e:=verifyAppRef(root,p,old);if e!=nil{t.Fatal(e)}
 b,_,e:=verifyAppRef(root,p,next);if e!=nil{t.Fatal(e)}
 if e=writeSelection(root,ApplicationSelection{Active:old,Pending:&next});e!=nil{t.Fatal(e)}
 if _,e=PrepareSelectedApplicationRepair(root,p);e==nil{t.Fatal("pending activation accepted")}
 if _,e=RecoverApplicationSelection(root,p);e!=nil{t.Fatal(e)}
 raw,e:=os.ReadFile(filepath.Join(b.Directory,"manifest.bin"));if e!=nil{t.Fatal(e)}
 if e=os.WriteFile(filepath.Join(a.Directory,"manifest.bin"),raw,0600);e!=nil{t.Fatal(e)}
 if _,e=PrepareSelectedApplicationRepair(root,p);e==nil||errors.Is(e,os.ErrNotExist){t.Fatal("wrong signed manifest accepted",e)}
}
