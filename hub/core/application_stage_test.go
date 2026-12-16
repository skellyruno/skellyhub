package core

import(
 "archive/zip"
 "crypto/ed25519"
 "crypto/rand"
 "crypto/sha256"
 "encoding/binary"
 "io"
 "os"
 "path/filepath"
 "testing"
)
func appFixture(t *testing.T,policy ApplicationPolicy,priv ed25519.PrivateKey,version string,files map[string]string)(*os.File,[]byte){
 t.Helper()
 f,e:=os.CreateTemp(t.TempDir(),"app-*.zip");if e!=nil{t.Fatal(e)};t.Cleanup(func(){f.Close()})
 z:=zip.NewWriter(f)
 for name,value:=range files{w,e:=z.Create(name);if e!=nil{t.Fatal(e)};if _,e=io.WriteString(w,value);e!=nil{t.Fatal(e)}}
 if e=z.Close();e!=nil{t.Fatal(e)}
 st,e:=f.Stat();if e!=nil{t.Fatal(e)}
 h:=sha256.New();if _,e=io.Copy(h,io.NewSectionReader(f,0,st.Size()));e!=nil{t.Fatal(e)}
 p:=make([]byte,71);copy(p,[]byte("SKREL1\x00\x00"));binary.BigEndian.PutUint32(p[8:12],7)
 copy(p[12:28],policy.Product[:]);copy(p[28:60],h.Sum(nil));binary.BigEndian.PutUint64(p[60:68],uint64(st.Size()))
 p[68]=policy.Platform;p[69]=byte(len(version));p[70]=7;p=append(p,[]byte(version+"fixture")...)
 return f,append(p,ed25519.Sign(priv,p)...)
}
func TestApplicationSideBySideRecovery(t *testing.T){
 pub,priv,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 policy:=ApplicationPolicy{Platform:WindowsX64Application,Entry:"App.exe",Keys:map[uint32]ed25519.PublicKey{7:pub}};policy.Product[0]=1
 root:=t.TempDir()
 f1,m1:=appFixture(t,policy,priv,"1.0.0",map[string]string{"app/App.exe":"first fixture","app/assets/data":"first data"})
 f2,m2:=appFixture(t,policy,priv,"2.0.0",map[string]string{"app/App.exe":"second fixture","app/assets/data":"second data"})
 one,e:=StageApplication(root,f1,m1,policy);if e!=nil{t.Fatal(e)}
 two,e:=StageApplication(root,f2,m2,policy);if e!=nil{t.Fatal(e)}
 if one.Directory==two.Directory{t.Fatal("overwrote previous version")}
 for path,want:=range map[string]string{one.Executable:"first fixture",two.Executable:"second fixture"}{v,e:=os.ReadFile(path);if e!=nil||string(v)!=want{t.Fatal("lost version",e)}}
 again,e:=StageApplication(root,f1,m1,policy);if e!=nil||again!=one{t.Fatal("verified reuse failed",e)}
 abandoned:=filepath.Join(root,"versions",".incoming-fixture")
 if e=os.Mkdir(abandoned,0700);e!=nil{t.Fatal(e)}
 pending,e:=InterruptedApplicationStages(root);if e!=nil||len(pending)!=1{t.Fatal(pending,e)}
 if e=os.WriteFile(two.Executable,[]byte("corrupted"),0600);e!=nil{t.Fatal(e)}
 if _,e=StageApplication(root,f2,m2,policy);e==nil{t.Fatal("corrupted stage accepted")}
 if _,e=StageApplication(root,f1,m1,policy);e!=nil{t.Fatal("previous version no longer recoverable",e)}
}
func TestApplicationStageRejectsUnsafePackages(t *testing.T){
 pub,priv,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 policy:=ApplicationPolicy{Platform:WindowsX64Hub,Entry:"SkellyHub.exe",Keys:map[uint32]ed25519.PublicKey{7:pub}};policy.Product[0]=1
 for _,files:=range []map[string]string{
  {"app/Other.exe":"wrong"},
  {"app/SkellyHub.exe":"fixture","../evil":"bad"},
  {"app/SkellyHub.exe":"fixture","app/SKELLYHUB.EXE":"alias"},
  {"app/SkellyHub.exe":"fixture","app/CON":"reserved"},
  {"app/SkellyHub.exe":"fixture","app/D/a":"one","app/d/b":"two"},
 }{
  f,raw:=appFixture(t,policy,priv,"1.0.0",files)
  if _,e:=StageApplication(t.TempDir(),f,raw,policy);e==nil{t.Fatal("unsafe ZIP accepted",files)}
 }
 f,raw:=appFixture(t,policy,priv,"1.0.0",map[string]string{"app/SkellyHub.exe":"fixture"})
 wrong:=policy;wrong.Platform=WindowsX64Application
 if _,e=StageApplication(t.TempDir(),f,raw,wrong);e==nil{t.Fatal("wrong format accepted")}
 wrong=policy;wrong.Product[0]=2
 if _,e=StageApplication(t.TempDir(),f,raw,wrong);e==nil{t.Fatal("wrong product accepted")}
}
