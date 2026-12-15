package core

import(
 "crypto/ed25519"
 "crypto/rand"
 "encoding/binary"
 "testing"
)

func TestManifestPlatformIsolation(t *testing.T){
 pub,priv,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)}
 keys:=map[uint32]ed25519.PublicKey{7:pub}
 for _,platform:=range []byte{WindowsX64VST3,WindowsX64Application,WindowsX64Hub,255}{
  p:=make([]byte,71);copy(p,[]byte("SKREL1\x00\x00"));binary.BigEndian.PutUint32(p[8:12],7)
  p[12]=1;p[28]=2;binary.BigEndian.PutUint64(p[60:68],10)
  p[68]=platform;p[69]=5;p[70]=7;p=append(p,[]byte("1.2.3fixture")...)
  raw:=append(append([]byte(nil),p...),ed25519.Sign(priv,p)...)
  for _,expected:=range []byte{1,2,3,255}{
   m,e:=VerifyReleaseManifestForPlatform(raw,keys,expected)
   if expected==platform&&expected!=255{if e!=nil||m.Platform!=expected{t.Fatal(platform,expected,e)}}else if e==nil{t.Fatal("cross-platform manifest accepted",platform,expected)}
  }
  _,e:=VerifyReleaseManifest(raw,keys)
  if (e==nil)!=(platform==1){t.Fatal("legacy plugin boundary changed",platform,e)}
 }
}
