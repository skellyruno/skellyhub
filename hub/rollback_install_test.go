package main

import (
 "archive/zip"
 "crypto/ed25519"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/binary"
 "encoding/hex"
 "io"
 "os"
 "path/filepath"
 "testing"
 "time"
 "skellyhub/core"
)

func stagedRollbackFixture(t *testing.T,dir,version,contents string)(*os.File,core.ReleaseManifest){
 t.Helper()
 f,e:=os.CreateTemp(dir,"rollback-*.zip");if e!=nil{t.Fatal(e)}
 t.Cleanup(func(){f.Close()})
 z:=zip.NewWriter(f)
 w,e:=z.Create("Shared.vst3/Contents/x86_64-win/Shared.vst3");if e!=nil{t.Fatal(e)}
 if _,e=io.WriteString(w,contents);e!=nil{t.Fatal(e)}
 if e=z.Close();e!=nil{t.Fatal(e)}
 st,e:=f.Stat();if e!=nil{t.Fatal(e)}
 h:=sha256.New()
 if _,e=io.Copy(h,io.NewSectionReader(f,0,st.Size()));e!=nil{t.Fatal(e)}
 m:=core.ReleaseManifest{Size:st.Size(),Platform:core.WindowsX64VST3,Version:version}
 m.Product[0]=1;copy(m.Digest[:],h.Sum(nil))
 return f,m
}

func TestExplicitRollbackInstallationAndReceiptFailure(t *testing.T){
 work:=t.TempDir()
 t.Setenv("SKELLY_HUB_TEST_VST_DIR",filepath.Join(work,"VST3"))
 h:=&Hub{root:work,cfg:Settings{Installed:map[string]Receipt{},InstallLocation:"user"}}
 newer,mNew:=stagedRollbackFixture(t,work,"2.0.0","new version fixture")
 older,mOld:=stagedRollbackFixture(t,work,"1.2.3","previous version fixture")
 if e:=h.installSharedStaged("paid",newer,mNew);e!=nil{t.Fatal(e)}
 prior:=h.cfg.Installed["paid"]
 exe:=filepath.Join(prior.Path,"Contents","x86_64-win","Shared.vst3")
 assertVersion:=func(v,want string){
  t.Helper()
  raw,e:=os.ReadFile(exe)
  if e!=nil||string(raw)!=want||h.cfg.Installed["paid"].Version!=v{t.Fatalf("bundle or receipt changed unexpectedly: %s %v",raw,e)}
 }
 if e:=h.installSharedStaged("paid",older,mOld);e==nil{t.Fatal("ordinary downgrade accepted")}
 assertVersion("2.0.0","new version fixture")
 pub,priv,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 oldKey:=rollbackOwnerPublicKey;rollbackOwnerPublicKey=hex.EncodeToString(pub)
 t.Cleanup(func(){rollbackOwnerPublicKey=oldKey})
 raw:=make([]byte,99)
 copy(raw,[]byte("SKROLL1\x00"));copy(raw[8:24],mOld.Product[:]);copy(raw[24:56],mNew.Digest[:]);copy(raw[56:88],mOld.Digest[:])
 binary.BigEndian.PutUint64(raw[88:96],uint64(time.Now().Unix()+900));raw[96]=1;raw[97]=5;raw[98]=5
 raw=append(raw,[]byte("2.0.01.2.3")...)
 permit:=base64.StdEncoding.EncodeToString(append(append([]byte(nil),raw...),ed25519.Sign(priv,raw)...))
 // Simulate settings persistence failure after filesystem replacement.
 // Preserve the original receipt in this isolated test directory.
 settings:=filepath.Join(work,"settings.json");backup:=settings+".fixture"
 if e=os.Rename(settings,backup);e!=nil{t.Fatal(e)}
 if e=os.Mkdir(settings,0700);e!=nil{t.Fatal(e)}
 if e=h.installSharedStagedAuthorized("paid",older,mOld,permit);e==nil{t.Fatal("receipt failure accepted")}
 assertVersion("2.0.0","new version fixture")
 if e=os.Remove(settings);e!=nil{t.Fatal(e)}
 if e=os.Rename(backup,settings);e!=nil{t.Fatal(e)}
 if e=h.installSharedStagedAuthorized("paid",older,mOld,permit);e!=nil{t.Fatal(e)}
 assertVersion("1.2.3","previous version fixture")
 if h.cfg.Installed["paid"].SHA!=hex.EncodeToString(mOld.Digest[:]){t.Fatal("wrong receipt hash")}
 if e=h.installSharedStagedAuthorized("paid",older,mOld,permit);e==nil{t.Fatal("replay against changed source accepted")}
 assertVersion("1.2.3","previous version fixture")
}
