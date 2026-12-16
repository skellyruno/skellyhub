package main

import (
 "bytes"
 "context"
 "path/filepath"
 "skellyhub/core"
 "crypto/ecdsa"
 "crypto/ed25519"
 "crypto/elliptic"
 "crypto/rand"
 "crypto/sha256"
 "crypto/tls"
 "crypto/x509"
 "encoding/binary"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net"
 "net/http"
 "os"
 "testing"
 "time"
)
type qaEdSigner struct{pub ed25519.PublicKey;priv ed25519.PrivateKey}
func(s qaEdSigner)PublicKey()[]byte{return s.pub}
func(s qaEdSigner)SignProof(message []byte)([]byte,error){return ed25519.Sign(s.priv,message),nil}
func newQAEdSigner(t *testing.T)qaEdSigner{t.Helper();p,k,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)};return qaEdSigner{p,k}}
func TestSharedBinaryLicenseValidation(t *testing.T){
 signer:=newQAEdSigner(t);issuer:=newQAEdSigner(t)
 p:=bytes.Repeat([]byte{1},16)
 raw:=make([]byte,76);copy(raw[:8],[]byte("SKELLIC1"));binary.BigEndian.PutUint32(raw[8:12],7);copy(raw[12:28],p);raw[28]=1
 digest:=sha256.Sum256(append([]byte("SKELL-DEVICE-ED25519-V1\x00"),signer.pub...));copy(raw[44:76],digest[:]);raw=append(raw,ed25519.Sign(issuer.priv,raw)...)
 keys:=map[uint32]ed25519.PublicKey{7:issuer.pub}
 if err:=verifySharedLicense(raw,p,signer.pub,keys);err!=nil{t.Fatal(err)}
 for i:=range raw{bad:=append([]byte(nil),raw...);bad[i]^=1;if verifySharedLicense(bad,p,signer.pub,keys)==nil{t.Fatalf("accepted mutation %d",i)}}
 if verifySharedLicense(raw,p,newQAEdSigner(t).pub,keys)==nil{t.Fatal("accepted other device")}
 ec,err:=ecdsa.GenerateKey(elliptic.P256(),rand.Reader);if err!=nil{t.Fatal(err)}
 pub:=elliptic.Marshal(elliptic.P256(),ec.X,ec.Y);message:=[]byte("test");h:=sha256.Sum256(message)
 r,s,err:=ecdsa.Sign(rand.Reader,ec,h[:]);if err!=nil{t.Fatal(err)}
 sig:=make([]byte,64);r.FillBytes(sig[:32]);s.FillBytes(sig[32:])
 if !sharedProofValid(pub,message,sig)||sharedProofValid(pub,[]byte("other"),sig){t.Fatal("P256 proof validation")}
}
func TestSharedAuthorityInterop(t *testing.T){
 config:=os.Getenv("SKELL_INTEROP_CONFIG");if config==""{t.Skip("requires isolated SkellCore HTTPS fixture")}
 var f struct{Origin string;Port int;Cert string;Issuer string;Release string;Product string}
 if err:=json.Unmarshal([]byte(config),&f);err!=nil{t.Fatal(err)}
 if f.Origin!="https://account.example.com"||f.Port<1||f.Port>65535||!hexValue(f.Issuer,32)||!hexValue(f.Release,32)||!hexValue(f.Product,16){t.Fatal("invalid fixture configuration")}
 cert,err:=os.ReadFile(f.Cert);if err!=nil{t.Fatal(err)}
 roots:=x509.NewCertPool();if !roots.AppendCertsFromPEM(cert){t.Fatal("invalid fixture certificate")}
 transport:=&http.Transport{TLSClientConfig:&tls.Config{RootCAs:roots,MinVersion:tls.VersionTLS12},DialContext:func(ctx context.Context,network,address string)(net.Conn,error){
  if address!="account.example.com:443"{return nil,errors.New("unexpected fixture host")}
  return (&net.Dialer{}).DialContext(ctx,network,fmt.Sprintf("127.0.0.1:%d",f.Port))
 }}
 defer transport.CloseIdleConnections()
 s,err:=newSharedConnection(f.Origin,&http.Client{Transport:transport,Timeout:12*time.Second});if err!=nil{t.Fatal(err)}
 ctx,cancel:=context.WithTimeout(context.Background(),105*time.Second);defer cancel()
 state,err:=s.begin(ctx);if err!=nil{t.Fatal(err)}
 fmt.Printf("SKELL_NATIVE_PAIR %s %s\n",s.request,state["code"])
 for {
  state,err=s.complete(ctx);if err==nil{break}
  var e *sharedError;if !errors.As(err,&e)||e.code!="approval_required"{t.Fatal(err)}
  select{case <-ctx.Done():t.Fatal("approval timeout");case <-time.After(time.Second):}
 }
 if state["signed_in"]!=true{t.Fatal("desktop not connected")}
 lib,err:=s.library(ctx);if err!=nil||len(lib.Products)!=1||!lib.Products[0].Owned||lib.Products[0].ProductID!=f.Product{t.Fatal("shared ownership missing",err)}
 issuer,_:=hex.DecodeString(f.Issuer);release,_:=hex.DecodeString(f.Release);signer:=newQAEdSigner(t)
 license,err:=s.activateBound(ctx,f.Product,signer,map[uint32]ed25519.PublicKey{7:issuer});if err!=nil||len(license)!=140{t.Fatal("binary activation failed",err)}
 pkg,err:=s.downloadVerified(ctx,f.Product,"1.0",t.TempDir(),map[uint32]ed25519.PublicKey{8:release});if err!=nil{t.Fatal(err)}
 defer os.Remove(pkg.Name());defer pkg.Close()
 data,err:=io.ReadAll(pkg);if err!=nil||string(data)!="HTTP release fixture"{t.Fatal("wrong staged package",err)}
 lib,err=s.library(ctx);if err!=nil||len(lib.Products[0].Devices)!=1{t.Fatal("device slot not reflected",err)}
 if os.Getenv("SKELL_INTEROP_INSTALL")=="1"{
  if len(lib.Products[0].Versions)!=1||lib.Products[0].Versions[0]!="1.2.3"{t.Fatal("signed release listing missing")}
  work:=t.TempDir()
  t.Setenv("SKELLY_HUB_TEST_VST_DIR",filepath.Join(work,"VST3"))
  h:=&Hub{root:work,cfg:Settings{Installed:map[string]Receipt{},InstallLocation:"user"}}
  archive,manifest,err:=s.downloadVerifiedPackage(ctx,f.Product,"1.2.3",work,map[uint32]ed25519.PublicKey{8:release})
  if err!=nil{t.Fatal("signed archive download",err)};defer os.Remove(archive.Name());defer archive.Close()
  if _,err=core.InspectVerifiedOpened(archive,hex.EncodeToString(manifest.Digest[:]));err!=nil{t.Fatal(err)}
  if err=h.installSharedStaged("paid",archive,manifest);err!=nil{t.Fatal("signed archive install",err)}
  receipt:=h.cfg.Installed["paid"]
  raw,err:=os.ReadFile(filepath.Join(receipt.Path,"Contents","x86_64-win","Shared.vst3"))
  if err!=nil||string(raw)!="synthetic package fixture"||receipt.Version!="1.2.3"{t.Fatal("installed fixture or receipt mismatch",err)}
  if _,err=os.Stat(filepath.Join(work,"settings.json"));err!=nil{t.Fatal("receipt not saved",err)}
  fmt.Println("SKELL_SIGNED_INSTALL_OK")
 }
 if s.logout(ctx)["signed_in"]!=false{t.Fatal("logout failed")}
 if _,err=s.library(ctx);err==nil{t.Fatal("session not cleared")}
 fmt.Println("SKELL_NATIVE_INTEROP_OK")
}
