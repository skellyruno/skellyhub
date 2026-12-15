package main

import(
 "crypto/ed25519"
 "encoding/base64"
 "encoding/binary"
 "encoding/hex"
 "errors"
 "time"
 "strings"
 "skellyhub/core"
)

// Public owner authorization key, independently pinned at build time.
// Never accept a key or trust policy from the rollback request.
var rollbackOwnerPublicKey string

func verifyRollbackPermit(encoded string,key ed25519.PublicKey,product [16]byte,old Receipt,target core.ReleaseManifest,now time.Time)error{
 bad:=errors.New("Invalid, expired or mismatched rollback authorization")
 if len(encoded)>512||len(key)!=32||!hexValue(hex.EncodeToString(key),32){return bad}
 raw,err:=base64.StdEncoding.Strict().DecodeString(encoded)
 const header=99
 if err!=nil||len(raw)<header+2+64||string(raw[:8])!="SKROLL1\x00"{return bad}
 s,t:=int(raw[97]),int(raw[98])
 if s<1||s>32||t<1||t>32||len(raw)!=header+s+t+64{return bad}
 if !ed25519.Verify(key,raw[:len(raw)-64],raw[len(raw)-64:]){return bad}
 expires:=binary.BigEndian.Uint64(raw[88:96])
 if now.Unix()<0||expires<=uint64(now.Unix())||expires-uint64(now.Unix())>900{return bad}
 from,to:=string(raw[header:header+s]),string(raw[header+s:header+s+t])
 a,ok:=stableReleaseVersion(from);if !ok{return bad};b,ok:=stableReleaseVersion(to);if !ok||compareRelease(b,a)>=0{return bad}
 if target.Product!=product||hex.EncodeToString(raw[8:24])!=hex.EncodeToString(product[:])||
    !hexValue(old.SHA,32)||old.SHA!=hex.EncodeToString(raw[24:56])||hex.EncodeToString(target.Digest[:])!=hex.EncodeToString(raw[56:88])||
    old.Version!=from||target.Version!=to||target.Platform!=core.WindowsX64VST3||raw[96]!=target.Platform||
    old.SHA==hex.EncodeToString(target.Digest[:]){return bad}
 return nil
}
func checkInstallPolicy(prior Receipt,exists bool,m core.ReleaseManifest,permit string)error{
 if permit==""{return allowedUpgrade(prior.Version,prior.SHA,m.Version,hex.EncodeToString(m.Digest[:]))}
 if !exists{return errors.New("Rollback requires an existing managed installation")}
 key,err:=hex.DecodeString(rollbackOwnerPublicKey);if err!=nil||len(key)!=32||strings.EqualFold(rollbackOwnerPublicKey,licenseTrustKeyHex)||strings.EqualFold(rollbackOwnerPublicKey,releaseTrustKeyHex){return errors.New("Independent rollback authority is not configured")}
 return verifyRollbackPermit(permit,ed25519.PublicKey(key),m.Product,prior,m,time.Now())
}
