package main
import(
 "crypto/ed25519"
 "crypto/rand"
 "encoding/base64"
 "encoding/binary"
 "encoding/hex"
 "testing"
 "time"
 "skellyhub/core"
)
func TestRollbackPermitExactScope(t *testing.T){
 pub,priv,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
 now:=time.Unix(1770000000,0)
 var m core.ReleaseManifest;m.Product[0]=1;m.Digest[0]=2;m.Platform=1;m.Version="1.2.3"
 var oldHash [32]byte;oldHash[0]=3
 old:=Receipt{Version:"2.0.0",SHA:hex.EncodeToString(oldHash[:])}
 raw:=make([]byte,99)
 copy(raw,[]byte("SKROLL1\x00"));copy(raw[8:24],m.Product[:]);copy(raw[24:56],oldHash[:]);copy(raw[56:88],m.Digest[:])
 binary.BigEndian.PutUint64(raw[88:96],uint64(now.Unix()+900));raw[96]=1;raw[97]=5;raw[98]=5
 raw=append(raw,[]byte("2.0.01.2.3")...)
 signed:=append(append([]byte(nil),raw...),ed25519.Sign(priv,raw)...)
 permit:=base64.StdEncoding.EncodeToString(signed)
 verify:=func(v string,o Receipt,m core.ReleaseManifest,when time.Time)error{return verifyRollbackPermit(v,pub,m.Product,o,m,when)}
 if err:=verify(permit,old,m,now);err!=nil{t.Fatal(err)}
 for i:=range signed{bad:=append([]byte(nil),signed...);bad[i]^=1;if verify(base64.StdEncoding.EncodeToString(bad),old,m,now)==nil{t.Fatalf("accepted mutation %d",i)}}
 if verify(permit,old,m,now.Add(900*time.Second))==nil{t.Fatal("accepted expired permit")}
 wrong:=old;wrong.Version="3.0.0";if verify(permit,wrong,m,now)==nil{t.Fatal("accepted wrong prior version")}
 wrong=old;wrong.SHA=hex.EncodeToString(m.Digest[:]);if verify(permit,wrong,m,now)==nil{t.Fatal("accepted wrong prior hash")}
 changed:=m;changed.Platform=2;if verify(permit,old,changed,now)==nil{t.Fatal("accepted application format")}
 if allowedUpgrade(old.Version,old.SHA,m.Version,hex.EncodeToString(m.Digest[:]))==nil{t.Fatal("normal downgrade allowed")}
}
