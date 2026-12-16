package core

import (
 "archive/zip"
 "crypto/sha256"
 "encoding/hex"
 "io"
 "os"
 "path/filepath"
 "testing"
)

func makeOpenedFixture(t *testing.T,dir,content string)(*os.File,string){
 t.Helper()
 f,err:=os.CreateTemp(dir,"fixture-*.zip");if err!=nil{t.Fatal(err)}
 t.Cleanup(func(){f.Close()})
 z:=zip.NewWriter(f)
 w,err:=z.Create("Shared.vst3/Contents/x86_64-win/Shared.vst3");if err!=nil{t.Fatal(err)}
 if _,err=io.WriteString(w,content);err!=nil{t.Fatal(err)}
 if err=z.Close();err!=nil{t.Fatal(err)}
 if _,err=f.Seek(0,io.SeekStart);err!=nil{t.Fatal(err)}
 h:=sha256.New();if _,err=io.Copy(h,f);err!=nil{t.Fatal(err)}
 return f,hex.EncodeToString(h.Sum(nil))
}
func TestOpenedSignedPackageInstallAndRollback(t *testing.T){
 dir:=t.TempDir();target:=filepath.Join(dir,"VST3")
 first,h:=makeOpenedFixture(t,dir,"first")
 root,err:=InspectVerifiedOpened(first,h);if err!=nil||root!="Shared.vst3"{t.Fatal(root,err)}
 dest,err:=InstallVST3Opened(first,h,target,"Shared.vst3",false,nil);if err!=nil{t.Fatal(err)}
 p:=filepath.Join(dest,"Contents","x86_64-win","Shared.vst3")
 second,h2:=makeOpenedFixture(t,dir,"second")
 if _,err=InstallVST3Opened(second,h2,target,"Shared.vst3",false,nil);err==nil{t.Fatal("unmanaged overwrite accepted")}
 if _,err=InstallVST3Opened(second,h2,target,"Other.vst3",true,nil);err==nil{t.Fatal("wrong bundle accepted")}
 if _,err=InstallVST3Opened(second,h2,target,"Shared.vst3",true,func(string)error{return os.ErrPermission});err==nil{t.Fatal("receipt failure accepted")}
 raw,err:=os.ReadFile(p);if err!=nil||string(raw)!="first"{t.Fatal("old bundle not restored",err)}
 if _,err=InstallVST3Opened(second,h2,target,"Shared.vst3",true,nil);err!=nil{t.Fatal(err)}
 raw,err=os.ReadFile(p);if err!=nil||string(raw)!="second"{t.Fatal("verified update not installed",err)}
}
