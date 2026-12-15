//go:build windows

package main

import (
 "bytes"
 "crypto/ed25519"
 "crypto/rand"
 "crypto/sha256"
 "encoding/binary"
 "encoding/hex"
 "os"
 "os/exec"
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

// Opt-in hosted Windows gate: Go stores a fixture token, the actual C++
// SkellCore consumer opens the same key and registry value, verifies and
// rewrites it, then Go independently verifies the round trip.
func TestSkellCoreRegistryInterop(t *testing.T){
 consumer:=os.Getenv("SKELL_CPP_LICENSE_CONSUMER")
 if consumer==""{t.Skip("requires compiled SkellCore Windows consumer")}
 if os.Getenv("GITHUB_ACTIONS")!="true"{t.Fatal("Registry interoperability fixture is restricted to hosted CI")}
 var id [16]byte;if _,err:=rand.Read(id[:]);err!=nil{t.Fatal(err)}
 name:="SkellLicense.v1.qa-interop-"+hex.EncodeToString(id[:])
 d,err:=openWindowsDevice("software",name,true);if err!=nil{t.Fatal(err)}
 defer func(){
  r,_,_:=cng.NewProc("NCryptDeleteKey").Call(d.key,cngSilent)
  if r==0{d.key=0}else{t.Errorf("QA key cleanup: %x",r)}
  d.Close()
 }()
 if _,err=readRegistryLicense(licenseRegistryPath,id[:]);err!=syscall.ERROR_FILE_NOT_FOUND{t.Fatal("QA product unexpectedly exists or inaccessible",err)}
 issuer,priv,err:=ed25519.GenerateKey(rand.Reader);if err!=nil{t.Fatal(err)}
 raw:=make([]byte,76);copy(raw,[]byte("SKELLIC1"));binary.BigEndian.PutUint32(raw[8:12],7);copy(raw[12:28],id[:]);raw[28]=1
 digest:=sha256.Sum256(append([]byte("SKELL-DEVICE-P256-V1\x00"),d.PublicKey()...));copy(raw[44:76],digest[:]);raw=append(raw,ed25519.Sign(priv,raw)...)
 keys:=map[uint32]ed25519.PublicKey{7:issuer}
 if err=writeRegistryLicense(licenseRegistryPath,id[:],raw,d,keys);err!=nil{t.Fatal(err)}
 defer func(){
  var h syscall.Handle
  if err:=syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER,wstr(licenseRegistryPath),0,syscall.KEY_SET_VALUE,&h);err!=nil{t.Error(err);return}
  defer syscall.RegCloseKey(h)
  r,_,_:=registry.NewProc("RegDeleteValueW").Call(uintptr(h),uintptr(unsafe.Pointer(wstr(hex.EncodeToString(id[:])))))
  if r!=0{t.Errorf("QA value cleanup: %d",r)}
 }()
 cmd:=exec.Command(consumer,name,hex.EncodeToString(id[:]),hex.EncodeToString(issuer))
 if out,err:=cmd.CombinedOutput();err!=nil{t.Fatalf("C++ registry verification: %v %s",err,out)}else{t.Log(string(out))}
 loaded,err:=readRegistryLicense(licenseRegistryPath,id[:]);if err!=nil||!bytes.Equal(loaded,raw){t.Fatal("Go could not read C++-saved token",err)}
 if err=verifyLocalDevice(loaded,id[:],d,keys);err!=nil{t.Fatal(err)}
 t.Log("Go -> C++ SkellCore -> Go registry and persisted CNG interoperability passed")
}
