package core

import(
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "encoding/hex"
 "errors"
 "os"
 "os/exec"
 "path/filepath"
 "testing"
 "time"
 "fmt"
 "runtime"
 "strings"
)
func stagedSelectionFixture(t *testing.T,root string)(ApplicationPolicy,ApplicationRef,ApplicationRef){
 t.Helper()
 pub,priv,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 p:=ApplicationPolicy{Platform:WindowsX64Hub,Entry:"SkellyHub.exe",Keys:map[uint32]ed25519.PublicKey{7:pub}};p.Product[0]=1
 f,a:=appFixture(t,p,priv,"1.0.0",map[string]string{"app/SkellyHub.exe":"prior fixture"})
 old,e:=StageApplication(root,f,a,p);if e!=nil{t.Fatal(e)}
 f,a=appFixture(t,p,priv,"2.0.0",map[string]string{"app/SkellyHub.exe":"new fixture"})
 next,e:=StageApplication(root,f,a,p);if e!=nil{t.Fatal(e)}
 return p,ApplicationRef{old.Version,old.SHA},ApplicationRef{next.Version,next.SHA}
}
func allowFixture(ReleaseManifest)error{return nil}
func healthyFixture(context.Context,StagedApplication)error{return nil}
func TestApplicationSelectionHealthFailureAndRecovery(t *testing.T){
 for _,mode:=range []string{"failure","timeout","withdrawn","corrupt","success"}{t.Run(mode,func(t *testing.T){
  root:=t.TempDir();p,old,next:=stagedSelectionFixture(t,root)
  customer:=filepath.Join(t.TempDir(),"customer-data")
  if e:=os.WriteFile(customer,[]byte("preserved settings and licenses"),0600);e!=nil{t.Fatal(e)}
  ctx:=context.Background()
  if e:=InitializeApplication(ctx,root,p,old,allowFixture,healthyFixture);e!=nil{t.Fatal(e)}
  calls:=0
  authorize:=func(m ReleaseManifest)error{calls++;if mode=="withdrawn"&&calls==2{return errors.New("release withdrawn during health check")};return nil}
  health:=func(c context.Context,stage StagedApplication)error{
   s,e:=readSelection(root);if e!=nil||s.Active!=old||s.Pending==nil||*s.Pending!=next{t.Fatal("candidate selected before probe",s,e)}
   switch mode{
    case "failure":return errors.New("launch failed")
    case "timeout":return context.DeadlineExceeded
    case "corrupt":return os.WriteFile(stage.Executable,[]byte("changed"),0600)
   }
   return nil
  }
  s,e:=TryApplicationUpdate(ctx,root,p,next,authorize,health)
  if mode=="success"{
   if e!=nil||s.Active!=next||s.Previous==nil||*s.Previous!=old||s.Pending!=nil{t.Fatal(s,e)}
  }else{
   if e==nil||s.Active!=old||s.Failed==nil||*s.Failed!=next||s.Pending!=nil{t.Fatal(s,e)}
   if _,e=TryApplicationUpdate(ctx,root,p,next,allowFixture,healthyFixture);e==nil{t.Fatal("failed candidate automatically retried")}
  }
  actual,e:=RecoverApplicationSelection(root,p);if e!=nil||actual.Active!=s.Active{t.Fatal(actual,e)}
  report,e:=InspectApplicationRecovery(root,p);if e!=nil||!report.ActiveIntegrityVerified{t.Fatal(report,e)}
  if mode!="success"{
   want:=map[string]string{"failure":"startup_failed","timeout":"startup_timeout","withdrawn":"authorization_recheck","corrupt":"candidate_integrity"}[mode]
   if report.Status!="previous_selection_retained"||report.Selection.Failure==nil||report.Selection.Failure.Reason!=want{t.Fatal(report)}
  }else if report.Status!="selected_version_verified"||report.Selection.Failure!=nil{t.Fatal(report)}
  if _,_,e=verifyAppRef(root,p,old);e!=nil{t.Fatal("prior recovery package lost",e)}
  data,e:=os.ReadFile(customer);if e!=nil||string(data)!="preserved settings and licenses"{t.Fatal("customer fixture changed",e)}
 })}
}
func TestInterruptedApplicationActivationProcess(t *testing.T){
 if root:=os.Getenv("SKELL_APP_CRASH_ROOT");root!=""{
  key,e:=hex.DecodeString(os.Getenv("SKELL_APP_CRASH_KEY"));if e!=nil{t.Fatal(e)}
  p:=ApplicationPolicy{Platform:WindowsX64Hub,Entry:"SkellyHub.exe",Keys:map[uint32]ed25519.PublicKey{7:key}};p.Product[0]=1
  next:=ApplicationRef{"2.0.0",os.Getenv("SKELL_APP_CRASH_SHA")}
  _,e=TryApplicationUpdate(context.Background(),root,p,next,allowFixture,func(context.Context,StagedApplication)error{os.Exit(73);return nil})
  t.Fatal("did not exit at persisted pending boundary",e)
 }
 root:=t.TempDir();p,old,next:=stagedSelectionFixture(t,root)
 if e:=InitializeApplication(context.Background(),root,p,old,allowFixture,healthyFixture);e!=nil{t.Fatal(e)}
 ctx,cancel:=context.WithTimeout(context.Background(),20*time.Second);defer cancel()
 cmd:=exec.CommandContext(ctx,os.Args[0],"-test.run=^TestInterruptedApplicationActivationProcess$")
 cmd.Env=append(os.Environ(),"SKELL_APP_CRASH_ROOT="+root,"SKELL_APP_CRASH_KEY="+hex.EncodeToString(p.Keys[7]),"SKELL_APP_CRASH_SHA="+next.SHA)
 out,e:=cmd.CombinedOutput();exit,ok:=e.(*exec.ExitError)
 if !ok||exit.ExitCode()!=73{t.Fatalf("expected interrupted activation process: %v %s",e,out)}
 pending,e:=readSelection(root);if e!=nil||pending.Active!=old||pending.Pending==nil||*pending.Pending!=next{t.Fatal(pending,e)}
 report,e:=InspectApplicationRecovery(root,p)
 if e!=nil||report.Status!="interrupted_activation_pending"||!report.ActiveIntegrityVerified{t.Fatal(report,e)}
 s,e:=RecoverApplicationSelection(root,p)
 if e!=nil||s.Active!=old||s.Pending!=nil||s.Failed==nil||*s.Failed!=next||s.Failure==nil||s.Failure.Reason!="activation_interrupted"{t.Fatal(s,e)}
 again,e:=RecoverApplicationSelection(root,p);if e!=nil||again.Active!=old||again.Pending!=nil{t.Fatal(again,e)}
 if _,_,e=verifyAppRef(root,p,next);e!=nil{t.Fatal("candidate evidence deleted",e)}
}
func TestApplicationSelectionRequiresAuthorityAndIntactBaseline(t *testing.T){
 root:=t.TempDir();p,old,next:=stagedSelectionFixture(t,root)
 ctx:=context.Background()
 if e:=InitializeApplication(ctx,root,p,old,nil,healthyFixture);e==nil{t.Fatal("missing authority accepted")}
 if e:=InitializeApplication(ctx,root,p,old,allowFixture,healthyFixture);e!=nil{t.Fatal(e)}
 if _,e:=TryApplicationUpdate(ctx,root,p,next,nil,healthyFixture);e==nil{t.Fatal("missing upgrade authority accepted")}
 if _,e:=TryApplicationUpdate(ctx,root,p,old,allowFixture,healthyFixture);e==nil{t.Fatal("non-upgrade accepted")}
 prior,_,e:=verifyAppRef(root,p,old);if e!=nil{t.Fatal(e)}
 if e=os.WriteFile(prior.Executable,[]byte("tampered"),0600);e!=nil{t.Fatal(e)}
 if _,e=RecoverApplicationSelection(root,p);e==nil{t.Fatal("corrupt active version accepted")}
 report,e:=InspectApplicationRecovery(root,p);if e!=nil||report.Status!="active_integrity_review_required"||report.ActiveIntegrityVerified{t.Fatal(report,e)}
}


// Execute the actual signed staged test executable, not an arbitrary command
// from an archive. This controlled fixture has no real customer-data access.
// Production application health requires its own reviewed isolated runner.
func TestApplicationProbeFixture(t *testing.T){
 mode:=os.Getenv("SKELL_HEALTH_FIXTURE_MODE")
 if mode==""{t.Skip("child process fixture")}
 if mode=="fail"{os.Exit(19)}
 if mode=="hang"{time.Sleep(time.Minute);os.Exit(20)}
 if mode!="healthy"{os.Exit(21)}
 fmt.Println("SKELL-HEALTH-FIXTURE-OK:"+os.Getenv("SKELL_HEALTH_FIXTURE_NONCE"))
 os.Exit(0)
}
func TestActualStagedApplicationLaunchHealth(t *testing.T){
 binary,err:=os.Executable();if err!=nil{t.Fatal(err)}
 image,err:=os.ReadFile(binary);if err!=nil{t.Fatal(err)}
 pub,priv,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)}
 policy:=ApplicationPolicy{Platform:WindowsX64Application,Entry:"Probe.exe",Keys:map[uint32]ed25519.PublicKey{7:pub}};policy.Product[0]=9
 root:=t.TempDir()
 stage:=func(version string)ApplicationRef{
  f,raw:=appFixture(t,policy,priv,version,map[string]string{"app/Probe.exe":string(image)})
  a,e:=StageApplication(root,f,raw,policy);if e!=nil{t.Fatal(e)}
  // Unix fixture needs execute permission; signed content stays unchanged.
  if runtime.GOOS!="windows"{if e=os.Chmod(a.Executable,0700);e!=nil{t.Fatal(e)}}
  return ApplicationRef{a.Version,a.SHA}
 }
 old:=stage("1.0.0");bad:=stage("2.0.0");slow:=stage("3.0.0");good:=stage("4.0.0")
 disposable:=t.TempDir()
 probe:=func(mode string)ApplicationHealth{
  return func(ctx context.Context,a StagedApplication)error{
   // Explicit fixture arguments, no shell, no production settings. The
   // synthetic process cannot spawn child processes or use customer data.
   if mode=="hang"{var cancel context.CancelFunc;ctx,cancel=context.WithTimeout(ctx,300*time.Millisecond);defer cancel()}
   var nonce [16]byte;if _,e:=rand.Read(nonce[:]);e!=nil{return e}
   token:=hex.EncodeToString(nonce[:])
   cmd:=exec.CommandContext(ctx,a.Executable,"-test.run=^TestApplicationProbeFixture$")
   cmd.Dir=disposable
   cmd.Env=[]string{"SKELL_HEALTH_FIXTURE_MODE="+mode,"SKELL_HEALTH_FIXTURE_NONCE="+token,
    "HOME="+disposable,"USERPROFILE="+disposable,"APPDATA="+disposable,"LOCALAPPDATA="+disposable,"TEMP="+disposable,"TMP="+disposable}
   if runtime.GOOS=="windows"{cmd.Env=append(cmd.Env,"SYSTEMROOT="+os.Getenv("SYSTEMROOT"))}
   cmd.WaitDelay=2*time.Second
   out,e:=cmd.CombinedOutput()
   if ctx.Err()!=nil{return ctx.Err()}
   if e!=nil{return e}
   if strings.TrimSpace(string(out))!="SKELL-HEALTH-FIXTURE-OK:"+token{return errors.New("missing exact startup health proof")}
   return nil
  }
 }
 ctx:=context.Background()
 if e:=InitializeApplication(ctx,root,policy,old,allowFixture,probe("healthy"));e!=nil{t.Fatal(e)}
 if s,e:=TryApplicationUpdate(ctx,root,policy,bad,allowFixture,probe("fail"));e==nil||s.Active!=old{t.Fatal("failed launch replaced active",s,e)}
 if s,e:=TryApplicationUpdate(ctx,root,policy,slow,allowFixture,probe("hang"));e==nil||!errors.Is(e,context.DeadlineExceeded)||s.Active!=old{t.Fatal("hung launch replaced active",s,e)}
 if s,e:=TryApplicationUpdate(ctx,root,policy,good,allowFixture,probe("healthy"));e!=nil||s.Active!=good||s.Previous==nil||*s.Previous!=old{t.Fatal("healthy launch not selected",s,e)}
 t.Log("actual signed staged executable: successful startup, nonzero exit, timeout, healthy replacement verified")
}

func TestCancelledBaselineCannotCommit(t *testing.T){
 root:=t.TempDir();p,old,_:=stagedSelectionFixture(t,root)
 ctx,cancel:=context.WithCancel(context.Background());defer cancel()
 calls:=0
 authorize:=func(ReleaseManifest)error{calls++;if calls==2{cancel()};return nil}
 if err:=InitializeApplication(ctx,root,p,old,authorize,healthyFixture);!errors.Is(err,context.Canceled){t.Fatal("cancelled baseline accepted",err)}
 if _,err:=os.Lstat(filepath.Join(root,selectionFile));!os.IsNotExist(err){t.Fatal("cancelled baseline changed selection",err)}
}


func TestRecoveryReportLegacyAndPrivacy(t *testing.T){
 root:=t.TempDir();p,old,next:=stagedSelectionFixture(t,root)
 if e:=writeSelection(root,ApplicationSelection{Active:old,Failed:&next});e!=nil{t.Fatal(e)}
 report,e:=InspectApplicationRecovery(root,p)
 if e!=nil||report.Selection.Failure!=nil||report.Status!="previous_selection_retained"{t.Fatal(report,e)}
 // A prior v1 journal stays readable; arbitrary errors are never serialized.
 s:=ApplicationSelection{Active:old,Failed:&next,Failure:&RecoveryFailure{Reason:"private-account-token",At:time.Now().Unix()}}
 if e=writeSelection(root,s);e!=nil{t.Fatal(e)}
 if _,e=InspectApplicationRecovery(root,p);e==nil{t.Fatal("unrecognized diagnostic accepted")}
}
