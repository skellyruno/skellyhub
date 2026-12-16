package core
import("os";"os/exec";"path/filepath";"strings";"testing")

func TestProfileLockExcludesConcurrentHub(t *testing.T){
 root:=t.TempDir();unlock,err:=LockHubProfile(root);if err!=nil{t.Fatal(err)}
 if next,e:=LockHubProfile(root);e==nil{next();unlock();t.Fatal("second process lock accepted")}
 unlock();next,err:=LockHubProfile(root);if err!=nil{t.Fatal(err)};next()
}
func TestInterruptedMissingBundleRecovery(t *testing.T){
 root:=t.TempDir();stage:=filepath.Join(root,".skelly-staging-fixture")
 backup:=filepath.Join(stage,"backup","Safe.vst3")
 if err:=os.MkdirAll(filepath.Dir(backup),0700);err!=nil{t.Fatal(err)}
 if err:=os.WriteFile(backup,[]byte("original"),0600);err!=nil{t.Fatal(err)}
 old,next:=strings.Repeat("a",64),strings.Repeat("b",64)
 if err:=recordInstallIntent(stage,installIntent{"Safe.vst3",old,next});err!=nil{t.Fatal(err)}
 r,err:=RecoverInterruptedInstalls(root,map[string]string{"safe.vst3":old});if err!=nil||r.Restored!=1||r.Review!=0{t.Fatal(r,err)}
 data,err:=os.ReadFile(filepath.Join(root,"Safe.vst3"));if err!=nil||string(data)!="original"{t.Fatal(err,string(data))}
 if _,err=os.Stat(filepath.Join(root,".skelly-recovered-fixture",journalName));err!=nil{t.Fatal(err)}
 r,err=RecoverInterruptedInstalls(root,map[string]string{"safe.vst3":old});if err!=nil||r.Restored!=0||r.Review!=0{t.Fatal(r,err)}
}
func TestInterruptedReceiptMismatchAndPresentBundlePreserved(t *testing.T){
 for _,present:=range []bool{false,true}{
  root:=t.TempDir();stage:=filepath.Join(root,".skelly-staging-fixture")
  backup:=filepath.Join(stage,"backup","Safe.vst3")
  if err:=os.MkdirAll(filepath.Dir(backup),0700);err!=nil{t.Fatal(err)}
  if err:=os.WriteFile(backup,[]byte("old"),0600);err!=nil{t.Fatal(err)}
  old,next:=strings.Repeat("a",64),strings.Repeat("b",64)
  if err:=recordInstallIntent(stage,installIntent{"Safe.vst3",old,next});err!=nil{t.Fatal(err)}
  receipt:=next
  if present{receipt=old;if err:=os.WriteFile(filepath.Join(root,"Safe.vst3"),[]byte("new"),0600);err!=nil{t.Fatal(err)}}
  result,err:=RecoverInterruptedInstalls(root,map[string]string{"safe.vst3":receipt});if err!=nil||result.Review!=1||result.Restored!=0{t.Fatal(result,err)}
  if b,e:=os.ReadFile(backup);e!=nil||string(b)!="old"{t.Fatal("backup modified",e)}
  if present{if b,e:=os.ReadFile(filepath.Join(root,"Safe.vst3"));e!=nil||string(b)!="new"{t.Fatal("active bundle modified",e)}}
  if requireCleanInstallRoot(root)==nil{t.Fatal("unresolved transaction did not block installs")}
 }
}
func TestInstallCrashAfterReplacement(t *testing.T){
 if root:=os.Getenv("SKELL_CRASH_FIXTURE");root!=""{
  z,sha:=makeOpenedFixture(t,root,"new")
  _,_ = InstallVST3OpenedJournaled(z,sha,root,"Shared.vst3",strings.Repeat("a",64),true,func(string)error{os.Exit(73);return nil})
  t.Fatal("did not reach simulated crash")
 }
 root:=t.TempDir()
 path:=filepath.Join(root,"Shared.vst3")
 if err:=os.WriteFile(path,[]byte("old"),0600);err!=nil{t.Fatal(err)}
 cmd:=exec.Command(os.Args[0],"-test.run=^TestInstallCrashAfterReplacement$")
 cmd.Env=append(os.Environ(),"SKELL_CRASH_FIXTURE="+root)
 out,err:=cmd.CombinedOutput();e,ok:=err.(*exec.ExitError)
 if !ok||e.ExitCode()!=73{t.Fatalf("child did not crash at commit boundary: %v %s",err,out)}
 result,err:=RecoverInterruptedInstalls(root,map[string]string{"shared.vst3":strings.Repeat("a",64)})
 if err!=nil||result.Review!=1||result.Restored!=0{t.Fatal(result,err)}
 stages,err:=interruptedStages(root);if err!=nil||len(stages)!=1{t.Fatal(stages,err)}
 if b,e:=os.ReadFile(filepath.Join(stages[0],"backup","Shared.vst3"));e!=nil||string(b)!="old"{t.Fatal("old plugin lost",e)}
 if b,e:=os.ReadFile(filepath.Join(path,"Contents","x86_64-win","Shared.vst3"));e!=nil||string(b)!="new"{t.Fatal("new plugin lost",e)}
}
