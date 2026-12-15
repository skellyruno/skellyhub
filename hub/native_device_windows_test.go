//go:build windows

package main

import (
 "bytes"
 "crypto/ed25519"
 "crypto/rand"
 "crypto/sha256"
 "encoding/binary"
 "encoding/hex"
 "syscall"
 "testing"
 "unsafe"
)

func TestNativeCNGAndDPAPILicense(t *testing.T){
 var id [16]byte;if _,err:=rand.Read(id[:]);err!=nil{t.Fatal(err)}
 name:="SkellLicense.v1.qa-"+hex.EncodeToString(id[:])
 d,err:=openWindowsDevice("software",name,true);if err!=nil{t.Fatal(err)}
 defer func(){
  cleanup,e:=openWindowsDevice("software",name,false)
  if e==nil{
   // QA-generated key only. Production exposes no key deletion.
   r,_,_:=cng.NewProc("NCryptDeleteKey").Call(cleanup.key,cngSilent)
   if r==0{cleanup.key=0}else{t.Errorf("QA key cleanup: %x",r)}
   cleanup.Close()
  }
 }()
 pub:=d.PublicKey()
 sig,err:=d.SignProof([]byte("native QA"));if err!=nil||!sharedProofValid(pub,[]byte("native QA"),sig){t.Fatal(err)}
 var n uint32
 r,_,_:=cngExport.Call(d.key,0,uintptr(unsafe.Pointer(wstr("ECCPRIVATEBLOB"))),0,0,0,uintptr(unsafe.Pointer(&n)),cngSilent)
 if r==0 {t.Fatal("Private key export query unexpectedly allowed")}
 d.Close()
 d,err=openWindowsDevice("software",name,false);if err!=nil{t.Fatal(err)};defer d.Close()
 if !bytes.Equal(pub,d.PublicKey()){t.Fatal("Device identity changed on reopen")}
 issuer,priv,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)}
 raw:=make([]byte,76);copy(raw,[]byte("SKELLIC1"));binary.BigEndian.PutUint32(raw[8:12],7);copy(raw[12:28],id[:]);raw[28]=1
 digest:=sha256.Sum256(append([]byte("SKELL-DEVICE-P256-V1\x00"),pub...));copy(raw[44:76],digest[:]);raw=append(raw,ed25519.Sign(priv,raw)...)
 keys:=map[uint32]ed25519.PublicKey{7:issuer}
 path:="Software\\Skelly\\LicenseV1-QA-"+hex.EncodeToString(id[:])
 defer func(){r,_,_:=registry.NewProc("RegDeleteKeyW").Call(uintptr(syscall.HKEY_CURRENT_USER),uintptr(unsafe.Pointer(wstr(path))));if r!=0{t.Errorf("QA registry cleanup: %d",r)}}()
 if err=writeRegistryLicense(path,id[:],raw,d,keys);err!=nil{t.Fatal(err)}
 found,err:=registryContainsLicenses(path);if err!=nil||!found{t.Fatal("registry license not found",err)}
 loaded,err:=readRegistryLicense(path,id[:]);if err!=nil||!bytes.Equal(raw,loaded){t.Fatal("DPAPI round trip",err)}
 if err=verifyLocalDevice(loaded,id[:],d,keys);err!=nil{t.Fatal(err)}
 altered:=append([]byte(nil),raw...);altered[139]^=1
 if writeRegistryLicense(path,id[:],altered,d,keys)==nil{t.Fatal("Accepted damaged token")}
 loaded,err=readRegistryLicense(path,id[:]);if err!=nil||!bytes.Equal(raw,loaded){t.Fatal("Destroyed valid stored token")}
 sealed,err:=sealLicense(raw,id[:],true);if err!=nil{t.Fatal(err)}
 wrong:=id;wrong[0]^=1
 if _,err=sealLicense(sealed,wrong[:],false);err==nil{t.Fatal("DPAPI wrong product accepted")}
 sealed[len(sealed)/2]^=1
 if _,err=sealLicense(sealed,id[:],false);err==nil{t.Fatal("DPAPI tamper accepted")}
}
