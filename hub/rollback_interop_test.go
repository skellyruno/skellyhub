package main

import(
 "crypto/ed25519"
 "encoding/base64"
 "encoding/hex"
 "os"
 "path/filepath"
 "testing"
 "time"
 "skellyhub/core"
)
func TestPythonRollbackInterop(t *testing.T){
 dir:=os.Getenv("SKELL_ROLLBACK_FIXTURE");if dir==""{t.Skip("requires isolated Python fixture")}
 read:=func(name string)[]byte{b,e:=os.ReadFile(filepath.Join(dir,name));if e!=nil{t.Fatal(e)};return b}
 owner:=ed25519.PublicKey(read("rollback-public.bin"))
 raw:=read("rollback.bin")
 m,e:=core.VerifyReleaseManifest(read("manifest.bin"),map[uint32]ed25519.PublicKey{8:read("public.bin")});if e!=nil{t.Fatal(e)}
 old:=Receipt{Version:"2.0.0",SHA:hex.EncodeToString(read("rollback-source-sha.bin"))}
 permit:=base64.StdEncoding.EncodeToString(raw)
 now:=time.Unix(1770000000,0)
 if e=verifyRollbackPermit(permit,owner,m.Product,old,m,now);e!=nil{t.Fatal(e)}
 if e=verifyRollbackPermit(permit,owner,m.Product,old,m,now.Add(900*time.Second));e==nil{t.Fatal("expired cross-language permit accepted")}
 t.Log("Python-issued rollback permit verified in actual Hub consumer")
}
