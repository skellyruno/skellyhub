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
 s,e:=RecoverApplicationSelection(root,p)
 if e!=nil||s.Active!=old||s.Pending!=nil||s.Failed==nil||*s.Failed!=next{t.Fatal(s,e)}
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
}
