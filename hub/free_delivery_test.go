package main
import(
 "context"
 "crypto/ed25519"
 "crypto/rand"
 "crypto/sha256"
 "encoding/base64"
 "encoding/binary"
 "encoding/hex"
 "encoding/json"
 "io"
 "net/http"
 "net/http/httptest"
 "os"
 "path/filepath"
 "testing"
 "sync/atomic"
 "time"
)
func TestFreeSignedDeliveryWithoutAccount(t *testing.T){
 work:=t.TempDir()
 t.Setenv("SKELLY_HUB_TEST_VST_DIR",filepath.Join(work,"VST3"))
 z,m:=stagedRollbackFixture(t,work,"1.2.3","free fixture")
 data,e:=io.ReadAll(io.NewSectionReader(z,0,m.Size));if e!=nil{t.Fatal(e)}
 pub,priv,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 raw:=make([]byte,71)
 copy(raw,[]byte("SKREL1\x00\x00"));binary.BigEndian.PutUint32(raw[8:12],7)
 copy(raw[12:28],m.Product[:]);digest:=sha256.Sum256(data);copy(raw[28:60],digest[:])
 binary.BigEndian.PutUint64(raw[60:68],uint64(len(data)));raw[68]=1;raw[69]=5;raw[70]=7
 raw=append(raw,[]byte("1.2.3fixture")...);raw=append(raw,ed25519.Sign(priv,raw)...)
 id:=hex.EncodeToString(m.Product[:]);manifest:=base64.StdEncoding.EncodeToString(raw)
 listing:=freeListing{"free","Free",id,"1.2.3",manifest,int64(len(data))}
 var mode atomic.Value;mode.Store("ok")
 server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  current:=mode.Load().(string)
  if r.Header.Get("Authorization")!=""||r.Header.Get("Cookie")!=""{t.Error("credentials leaked to free endpoint");http.Error(w,"denied",400);return}
  switch r.URL.Path{
  case "/hub/v1/free/catalog":
   item:=listing
   if current=="wrong-id"{item.ProductID="11111111111111111111111111111111"}
   if current=="bad-manifest"{item.Manifest="AAAA"}
   items:=[]freeListing{item};if current=="duplicate"{items=append(items,item)}
   w.Header().Set("Content-Type","application/json");json.NewEncoder(w).Encode(map[string]any{"schema":"skelly-free-releases-v1","releases":items})
  case "/hub/v1/free/download":
   var body map[string]string
   if json.NewDecoder(r.Body).Decode(&body)!=nil||len(body)!=1||body["manifest"]!=manifest{t.Error("incorrect free download request");http.Error(w,"denied",400);return}
   if current=="withdrawn"{http.Error(w,"denied",404);return}
   if current=="redirect"{http.Redirect(w,r,"/unexpected",302);return}
   w.Header().Set("Content-Type","application/octet-stream")
   if current=="tamper"{bad:=append([]byte(nil),data...);bad[0]^=1;w.Write(bad)}else{w.Write(data)}
  default:t.Error("unexpected endpoint");http.NotFound(w,r)
  }
 }));defer server.Close()
 conn,e:=newSharedConnection(server.URL,server.Client());if e!=nil{t.Fatal(e)}
 // Even a signed-in customer must use the anonymous download path.
 conn.token="fixture-account-token";conn.sessionUntil=time.Now().Add(time.Hour)
 policy:=freePolicy{map[string]string{"free":id},map[uint32]ed25519.PublicKey{7:pub}}
 ctx:=context.Background()
 for _,bad:=range []string{"wrong-id","bad-manifest","duplicate","withdrawn","redirect","tamper"}{
  mode.Store(bad)
  if f,_,e:=conn.downloadFree(ctx,"free","1.2.3",work,policy);e==nil{f.Close();t.Fatalf("accepted %s",bad)}
 }
 mode.Store("ok")
 if f,_,e:=conn.downloadFree(ctx,"paid","1.2.3",work,policy);e==nil{f.Close();t.Fatal("unpinned paid product")}
 f,manifestOut,e:=conn.downloadFree(ctx,"free","1.2.3",work,policy);if e!=nil{t.Fatal(e)};defer f.Close();defer os.Remove(f.Name())
 h:=&Hub{root:work,cfg:Settings{Installed:map[string]Receipt{},InstallLocation:"user"}}
 if e=h.installSharedStaged("free",f,manifestOut);e!=nil{t.Fatal(e)}
 receipt:=h.cfg.Installed["free"]
 contents,e:=os.ReadFile(filepath.Join(receipt.Path,"Contents","x86_64-win","Shared.vst3"))
 if e!=nil||string(contents)!="free fixture"||receipt.Version!="1.2.3"{t.Fatal("incorrect installed free package",e)}
}
func TestFreePolicyRequiresIndependentPins(t *testing.T){
 oldID,oldKey,oldMap,oldFree:=releaseTrustKeyID,releaseTrustKeyHex,releaseProductMapJSON,freeProductMapJSON
 t.Cleanup(func(){releaseTrustKeyID,releaseTrustKeyHex,releaseProductMapJSON,freeProductMapJSON=oldID,oldKey,oldMap,oldFree})
 pub,_,_:=ed25519.GenerateKey(rand.Reader)
 releaseTrustKeyID="7";releaseTrustKeyHex=hex.EncodeToString(pub)
 releaseProductMapJSON="{\"free\":\"11111111111111111111111111111111\",\"paid\":\"22222222222222222222222222222222\"}"
 for _,bad:=range []string{"","{}","{\"free\":\"22222222222222222222222222222222\"}"}{freeProductMapJSON=bad;if _,e:=configuredFreePolicy();e==nil{t.Fatal("accepted invalid free policy")}}
 freeProductMapJSON="{\"free\":\"11111111111111111111111111111111\"}"
 p,e:=configuredFreePolicy();if e!=nil||p.products["paid"]!=""{t.Fatal("free policy failed",e)}
}
