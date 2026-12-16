//go:build windows && (amd64 || arm64)

package core

import(
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "errors"
 "os"
 "os/exec"
 "path/filepath"
 "strings"
 "testing"
 "time"
)

func TestContainedProbeChild(t *testing.T){
 if !strings.Contains(strings.Join(os.Args," ")," -test.run=^TestContainedProbeChild$"){t.Skip("contained fixture only")}
 exe,e:=os.Executable();if e!=nil{os.Exit(2)}
 cmd:=exec.Command(exe,"-test.run=^$")
 if e=cmd.Start();e==nil{_ = cmd.Process.Kill();_ = cmd.Wait();os.Exit(3)}
 // Active process limit denied the nested process.
 os.Exit(0)
}
func TestContainedProbeHang(t *testing.T){
 if !strings.Contains(strings.Join(os.Args," ")," -test.run=^TestContainedProbeHang$"){t.Skip("contained fixture only")}
 time.Sleep(time.Minute);os.Exit(3)
}
func TestWindowsStartupContainment(t *testing.T){
 exe,e:=os.Executable();if e!=nil{t.Fatal(e)}
 if e=runContainedProbe(context.Background(),exe,[]string{"-test.run=^TestContainedProbeChild$"});e!=nil{t.Fatal("child process containment",e)}
 ctx,cancel:=context.WithTimeout(context.Background(),500*time.Millisecond);defer cancel()
 if e=runContainedProbe(ctx,exe,[]string{"-test.run=^TestContainedProbeHang$"});!errors.Is(e,context.DeadlineExceeded){t.Fatal("hung probe was not cancelled",e)}
}
func TestActualHubStartupProbe(t *testing.T){
 exe:=os.Getenv("SKELL_HUB_HEALTH_EXE")
 if exe==""{t.Skip("requires exact compiled Windows Hub")}
 image,e:=os.ReadFile(exe);if e!=nil{t.Fatal(e)}
 pub,priv,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 p:=ApplicationPolicy{Platform:WindowsX64Hub,Entry:"SkellyHub.exe",Keys:map[uint32]ed25519.PublicKey{7:pub}};p.Product[0]=9
 root:=t.TempDir()
 version:=os.Getenv("SKELL_HUB_HEALTH_VERSION")
 if _,ok:=appVersion(version);!ok{t.Fatal("exact stable fixture build version required")}
 f,raw:=appFixture(t,p,priv,version,map[string]string{"app/SkellyHub.exe":string(image)})
 stage,e:=StageApplication(root,f,raw,p);if e!=nil{t.Fatal(e)}
 profile:=t.TempDir();t.Setenv("SKELLY_HUB_HOME",profile)
 sentinel:=filepath.Join(profile,"settings.json")
 if e=os.WriteFile(sentinel,[]byte("must never read or modify this profile"),0600);e!=nil{t.Fatal(e)}
 if e=InitializeApplication(context.Background(),root,p,ApplicationRef{stage.Version,stage.SHA},allowFixture,RunHubStartupProbe);e!=nil{t.Fatal(e)}
 // A different manifest version signed by the same fixture publisher
 // must fail against the actual executable version and preserve selection.
 wrongVersion:="4294967295.0.0"
 f,raw=appFixture(t,p,priv,wrongVersion,map[string]string{"app/SkellyHub.exe":string(image)})
 wrong,e:=StageApplication(root,f,raw,p);if e!=nil{t.Fatal(e)}
 s,e:=TryApplicationUpdate(context.Background(),root,p,ApplicationRef{wrong.Version,wrong.SHA},allowFixture,RunHubStartupProbe)
 if !errors.Is(e,ErrStartupVersionMismatch)||s.Active.Version!=version||s.Active.SHA!=stage.SHA||s.Failed==nil||s.Failed.Version!=wrongVersion||s.Failure==nil||s.Failure.Reason!="startup_version_mismatch"{t.Fatal("version mismatch did not preserve baseline",s,e)}
 if e=runContainedProbe(context.Background(),stage.Executable,[]string{"--startup-health"});e==nil{t.Fatal("unbound startup probe accepted")}
 data,e:=os.ReadFile(sentinel);if e!=nil||string(data)!="must never read or modify this profile"{t.Fatal("profile modified",e)}
 entries,e:=os.ReadDir(profile);if e!=nil||len(entries)!=1{t.Fatal("customer profile accessed for writes",e)}
 t.Log("actual signed Windows GUI Hub staged and started in contained health-only mode")
}
