//go:build windows && (amd64 || arm64)

package core

import(
 "context"
 "errors"
 "fmt"
 "os"
 "path/filepath"
 "strings"
 "syscall"
 "time"
 "unsafe"
)

var probeKernel=syscall.NewLazyDLL("kernel32.dll")
type probeBasicLimits struct{
 ProcessTime,JobTime int64
 Flags uint32
 MinWorkingSet,MaxWorkingSet uintptr
 ActiveLimit uint32
 Affinity uintptr
 Priority,Scheduling uint32
}
type probeExtendedLimits struct{
 Basic probeBasicLimits
 IO [6]uint64
 ProcessMemory,JobMemory,PeakProcessMemory,PeakJobMemory uintptr
}
func probeCall(name string,args ...uintptr)error{
 r,_,e:=probeKernel.NewProc(name).Call(args...)
 if r==0{return fmt.Errorf("%s: %w",name,e)}
 return nil
}

// RunHubStartupProbe is for the trusted selection coordinator after exact
// staged-tree verification. It is NOT a sandbox for untrusted code. The
// signed Hub must implement health-only startup before accessing its profile.
func RunHubStartupProbe(ctx context.Context,stage StagedApplication)error{
 if _,ok:=appVersion(stage.Version);!ok{return errors.New("invalid staged version for startup probe")}
 return runContainedProbe(ctx,stage.Executable,[]string{"--startup-health",stage.Version})
}

// Launch suspended, bind to a kill-on-close single-process job, then resume.
// No child processes permitted; failure to acquire containment means no code
// runs. No inherited handles, shell, account token or normal app launch.
func runContainedProbe(ctx context.Context,exe string,args []string)error{
 ctx,cancel:=context.WithTimeout(ctx,30*time.Second);defer cancel()
 if err:=ctx.Err();err!=nil{return err}
 if !filepath.IsAbs(exe){return errors.New("probe executable must be absolute")}
 f,err:=openPlain(exe);if err!=nil{return err};f.Close()
 disposable,err:=os.MkdirTemp("","skell-health-");if err!=nil{return err}
 defer os.RemoveAll(disposable)
 root:=os.Getenv("SYSTEMROOT");if !filepath.IsAbs(root){return errors.New("Windows system directory unavailable")}
 // Explicit minimal environment; no normal Hub-home override or credentials.
 env:=[]uint16{}
 for _,v:=range []string{"APPDATA="+disposable,"HOME="+disposable,"LOCALAPPDATA="+disposable,"SKELLY_HUB_HOME="+disposable,"SYSTEMROOT="+root,"TEMP="+disposable,"TMP="+disposable,"USERPROFILE="+disposable,"WINDIR="+root}{
  u,e:=syscall.UTF16FromString(v);if e!=nil{return e};env=append(env,u...)
 }
 env=append(env,0)
 exeW,err:=syscall.UTF16PtrFromString(exe);if err!=nil{return err}
 dirW,err:=syscall.UTF16PtrFromString(disposable);if err!=nil{return err}
 quoted:=[]string{syscall.EscapeArg(exe)}
 for _,arg:=range args{quoted=append(quoted,syscall.EscapeArg(arg))}
 command,err:=syscall.UTF16FromString(strings.Join(quoted," "));if err!=nil{return err}
 raw,_,callErr:=probeKernel.NewProc("CreateJobObjectW").Call(0,0)
 if raw==0{return fmt.Errorf("%w: %v",ErrStartupContainment,callErr)}
 job:=syscall.Handle(raw);defer syscall.CloseHandle(job)
 limits:=probeExtendedLimits{}
 limits.Basic.Flags=0x2000|0x8 // KILL_ON_JOB_CLOSE | ACTIVE_PROCESS
 limits.Basic.ActiveLimit=1
 if err=probeCall("SetInformationJobObject",raw,9,uintptr(unsafe.Pointer(&limits)),unsafe.Sizeof(limits));err!=nil{return fmt.Errorf("%w: %v",ErrStartupContainment,err)}
 var si syscall.StartupInfo;si.Cb=uint32(unsafe.Sizeof(si))
 var pi syscall.ProcessInformation
 // CREATE_SUSPENDED | CREATE_UNICODE_ENVIRONMENT | CREATE_NO_WINDOW
 if err=syscall.CreateProcess(exeW,&command[0],nil,nil,false,0x4|0x400|0x08000000,&env[0],dirW,&si,&pi);err!=nil{return err}
 defer syscall.CloseHandle(pi.Process);defer syscall.CloseHandle(pi.Thread)
 // Always kill/reap a child on error, including assignment failure.
 finished:=false
 defer func(){if !finished{_ = syscall.TerminateProcess(pi.Process,1);_,_ = syscall.WaitForSingleObject(pi.Process,5000)}}()
 if err=probeCall("AssignProcessToJobObject",raw,uintptr(pi.Process));err!=nil{return fmt.Errorf("%w: %v",ErrStartupContainment,err)}
 if err=ctx.Err();err!=nil{return err}
 resumed,_,resumeErr:=probeKernel.NewProc("ResumeThread").Call(uintptr(pi.Thread))
 if uint32(resumed)==0xffffffff{return fmt.Errorf("resume health process: %w",resumeErr)}
 for{
  if err=ctx.Err();err!=nil{return err}
  event,err:=syscall.WaitForSingleObject(pi.Process,50);if err!=nil{return err}
  if event==258{continue}
  if event!=0{return errors.New("unexpected startup wait result")}
  finished=true
  var code uint32
  if err=syscall.GetExitCodeProcess(pi.Process,&code);err!=nil{return err}
  if code==StartupVersionMismatchExit{return ErrStartupVersionMismatch}
  if code==StartupHealthFailedExit{return ErrStartupHealthFailed}
  if code!=0{return fmt.Errorf("startup health process exited with code %d",code)}
  return ctx.Err()
 }
}
