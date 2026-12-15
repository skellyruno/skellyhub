package main

import (
 "bytes"
 "context"
 "crypto/ecdsa"
 "crypto/ed25519"
 "crypto/elliptic"
 "crypto/sha256"
 "encoding/base64"
 "encoding/binary"
 "encoding/hex"
 "encoding/json"
 "errors"
 "io"
 "math/big"
 "net/http"
 "os"
 "time"
 "skellyhub/core"
)

// A caller supplies the device signer; this layer never creates or persists
// device keys and never writes the legacy license file.
type sharedDeviceSigner interface {
 PublicKey() []byte
 SignProof([]byte) ([]byte,error)
}
func sharedDeviceDomains(pub []byte)(string,string,error){
 if len(pub)==32&&hexValue(hex.EncodeToString(pub),32){return "SKELL-ACTIVATE-V1\x00","SKELL-DEVICE-ED25519-V1\x00",nil}
 if len(pub)==65 {x,y:=elliptic.Unmarshal(elliptic.P256(),pub);if x!=nil&&y!=nil{return "SKELL-ACTIVATE-P256-V1\x00","SKELL-DEVICE-P256-V1\x00",nil}}
 return "","",errors.New("Invalid device public key")
}
func sharedProofValid(pub,message,sig []byte)bool{
 if len(sig)!=64{return false}
 if len(pub)==32{return ed25519.Verify(ed25519.PublicKey(pub),message,sig)}
 if len(pub)!=65{return false}
 x,y:=elliptic.Unmarshal(elliptic.P256(),pub);if x==nil||y==nil{return false}
 digest:=sha256.Sum256(message)
 return ecdsa.Verify(&ecdsa.PublicKey{Curve:elliptic.P256(),X:x,Y:y},digest[:],new(big.Int).SetBytes(sig[:32]),new(big.Int).SetBytes(sig[32:]))
}
func verifySharedLicense(raw,product,pub []byte,keys map[uint32]ed25519.PublicKey)error{
 if len(raw)!=140||string(raw[:8])!="SKELLIC1"||len(product)!=16||!hexValue(hex.EncodeToString(product),16)||!bytes.Equal(raw[12:28],product)||!hexValue(hex.EncodeToString(raw[28:44]),16){return errors.New("Invalid binary license identity")}
 _,domain,err:=sharedDeviceDomains(pub);if err!=nil{return err}
 digest:=sha256.Sum256(append([]byte(domain),pub...))
 id:=binary.BigEndian.Uint32(raw[8:12]);key:=keys[id]
 if id==0||len(key)!=32||!hexValue(hex.EncodeToString(key),32)||!bytes.Equal(raw[44:76],digest[:])||!ed25519.Verify(key,raw[:76],raw[76:]){return errors.New("Untrusted or wrong-device binary license")}
 return nil
}
func(s *sharedConnection) activateBound(ctx context.Context,product string,signer sharedDeviceSigner,keys map[uint32]ed25519.PublicKey)([]byte,error){
 s.mu.Lock();defer s.mu.Unlock()
 if !hexValue(product,16)||signer==nil||len(keys)==0{return nil,errors.New("Pinned license trust and device signer required")}
 pub:=append([]byte(nil),signer.PublicKey()...)
 domain,_,err:=sharedDeviceDomains(pub);if err!=nil{return nil,err}
 data:=map[string]string{"product_id":product,"public_key":hex.EncodeToString(pub)}
 var begin struct{Owner string `json:"owner"`;Nonce string `json:"nonce"`}
 if err=s.remote(ctx,"POST","activation/begin",data,true,&begin);err!=nil{return nil,err}
 if !hexValue(begin.Owner,16)||!hexValue(begin.Nonce,32){return nil,errors.New("Invalid activation challenge")}
 owner,_:=hex.DecodeString(begin.Owner);pid,_:=hex.DecodeString(product);nonce,_:=hex.DecodeString(begin.Nonce)
 message:=append([]byte(domain),owner...);message=append(message,pid...);message=append(message,pub...);message=append(message,nonce...)
 sig,err:=signer.SignProof(message);if err!=nil{return nil,err}
 if !sharedProofValid(pub,message,sig){return nil,errors.New("Device proof verification failed locally")}
 data["nonce"]=begin.Nonce;data["signature"]=hex.EncodeToString(sig)
 var finish struct{License string `json:"license"`;Format string `json:"format"`}
 if err=s.remote(ctx,"POST","activation/finish",data,true,&finish);err!=nil{return nil,err}
 if finish.Format!="SKELLIC1"||len(finish.License)>200{return nil,errors.New("Unexpected binary license format")}
 raw,err:=base64.StdEncoding.Strict().DecodeString(finish.License);if err!=nil{return nil,err}
 if err=verifySharedLicense(raw,pid,pub,keys);err!=nil{return nil,err}
 return raw,nil
}

// Stage only: callers must close/remove the file. Keys and product ID must
// come from independently trusted release metadata, not the remote catalog.
func(s *sharedConnection) downloadVerified(ctx context.Context,product,version,privateDir string,keys map[uint32]ed25519.PublicKey)(*os.File,error){
 f,_,err:=s.downloadVerifiedPackage(ctx,product,version,privateDir,keys)
 return f,err
}
func(s *sharedConnection) downloadVerifiedPackage(ctx context.Context,product,version,privateDir string,keys map[uint32]ed25519.PublicKey)(*os.File,core.ReleaseManifest,error){
 s.mu.Lock();defer s.mu.Unlock()
 if !hexValue(product,16)||len(version)==0||len(version)>64||len(keys)==0||privateDir==""{return nil,core.ReleaseManifest{},errors.New("Pinned release trust and private staging required")}
 var issue struct{Manifest string `json:"manifest"`;Ticket string `json:"ticket"`}
 if err:=s.remote(ctx,"POST","download/issue",map[string]string{"product_id":product,"version":version},true,&issue);err!=nil{return nil,core.ReleaseManifest{},err}
 if !hexValue(issue.Ticket,32)||len(issue.Manifest)>512{return nil,core.ReleaseManifest{},errors.New("Invalid download response")}
 raw,err:=base64.StdEncoding.Strict().DecodeString(issue.Manifest);if err!=nil{return nil,core.ReleaseManifest{},err}
 manifest,err:=core.VerifyReleaseManifest(raw,keys);if err!=nil{return nil,core.ReleaseManifest{},err}
 if hex.EncodeToString(manifest.Product[:])!=product||manifest.Version!=version{return nil,core.ReleaseManifest{},errors.New("Unexpected signed release identity")}
 if s.token==""||!time.Now().Before(s.sessionUntil){return nil,core.ReleaseManifest{},&sharedError{401,"authentication_required"}}
 body,_:=json.Marshal(map[string]string{"ticket":issue.Ticket,"manifest":issue.Manifest})
 req,err:=http.NewRequestWithContext(ctx,"POST",s.origin+"/hub/v1/download/redeem",bytes.NewReader(body));if err!=nil{return nil,core.ReleaseManifest{},err}
 req.Header.Set("Authorization","Bearer "+s.token);req.Header.Set("Content-Type","application/json");req.Header.Set("Accept","application/octet-stream")
 client:=*s.client;client.Timeout=15*time.Minute
 res,err:=client.Do(req);if err!=nil{return nil,core.ReleaseManifest{},errors.New("Signed delivery unavailable")}
 defer res.Body.Close()
 if res.StatusCode==401{s.token="";s.sessionUntil=time.Time{}}
 if res.StatusCode!=200||res.Header.Get("Content-Type")!="application/octet-stream"{return nil,core.ReleaseManifest{},errors.New("Signed delivery denied")}
 if res.ContentLength>=0&&res.ContentLength!=manifest.Size{return nil,core.ReleaseManifest{},errors.New("Package size mismatch")}
 f,err:=os.CreateTemp(privateDir,"skelly-verified-*.zip");if err!=nil{return nil,core.ReleaseManifest{},err}
 ok:=false;defer func(){if !ok{f.Close();os.Remove(f.Name())}}()
 n,err:=io.Copy(f,io.LimitReader(res.Body,manifest.Size+1));if err!=nil||n!=manifest.Size{return nil,core.ReleaseManifest{},errors.New("Package transfer incomplete or oversized")}
 if _,err=f.Seek(0,io.SeekStart);err!=nil{return nil,core.ReleaseManifest{},err}
 if err=manifest.VerifyReader(f);err!=nil{return nil,core.ReleaseManifest{},err}
 if _,err=f.Seek(0,io.SeekStart);err!=nil{return nil,core.ReleaseManifest{},err}
 ok=true;return f,manifest,nil
}
