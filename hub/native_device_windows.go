//go:build windows

package main

import (
    "crypto/ed25519"
    "crypto/rand"
    "crypto/sha256"
    "encoding/binary"
    "encoding/hex"
    "errors"
    "fmt"
    "runtime"
    "strings"
    "syscall"
    "unsafe"
)

// Match the public SkellCore WindowsDeviceSigner and WindowsLicenseStorage
// contracts. No automatic provider fallback, export or key replacement.
const cngSilent = 0x40
const cngPersist = 0x80000000
const cngMissingKey = 0x80090016
const licenseRegistryPath = "Software\\Skelly\\LicenseV1"

var cng = syscall.NewLazyDLL("ncrypt.dll")
var cngOpenProvider = cng.NewProc("NCryptOpenStorageProvider")
var cngOpenKey = cng.NewProc("NCryptOpenKey")
var cngCreateKey = cng.NewProc("NCryptCreatePersistedKey")
var cngFinalize = cng.NewProc("NCryptFinalizeKey")
var cngGet = cng.NewProc("NCryptGetProperty")
var cngSet = cng.NewProc("NCryptSetProperty")
var cngExport = cng.NewProc("NCryptExportKey")
var cngSign = cng.NewProc("NCryptSignHash")
var cngFree = cng.NewProc("NCryptFreeObject")
var registry = syscall.NewLazyDLL("advapi32.dll")
var regCreate = registry.NewProc("RegCreateKeyExW")
var regSet = registry.NewProc("RegSetValueExW")

type windowsDevice struct {
    provider,key uintptr
    pub []byte
}

func wstr(s string)*uint16 {p,err:=syscall.UTF16PtrFromString(s);if err!=nil{panic("invalid internal Windows string")};return p}
func cngError(op string, code uintptr)error {return fmt.Errorf("Windows %s failed (0x%08x)",op,uint32(code))}
func cngDWORD(h uintptr,name string)(uint32,error){
    var value,n uint32
    r,_,_:=cngGet.Call(h,uintptr(unsafe.Pointer(wstr(name))),uintptr(unsafe.Pointer(&value)),4,uintptr(unsafe.Pointer(&n)),cngSilent)
    if r!=0{return 0,cngError("key property",r)}
    if n!=4{return 0,errors.New("Unexpected Windows key property size")}
    return value,nil
}
func cngSetDWORD(h uintptr,name string,value uint32)error{
    r,_,_:=cngSet.Call(h,uintptr(unsafe.Pointer(wstr(name))),uintptr(unsafe.Pointer(&value)),4,cngPersist|cngSilent)
    if r!=0{return cngError("key policy",r)}
    return nil
}
func(d *windowsDevice)Close(){
    if d.key!=0{cngFree.Call(d.key);d.key=0}
    if d.provider!=0{cngFree.Call(d.provider);d.provider=0}
    d.pub=nil
}
func validDeviceName(name string)bool{
    if !strings.HasPrefix(name,"SkellLicense.v1.")||len(name)<=len("SkellLicense.v1.")||len(name)>96{return false}
    for _,c:=range name{if !(c>='a'&&c<='z'||c>='A'&&c<='Z'||c>='0'&&c<='9'||c=='.'||c=='-'){return false}}
    return true
}
func openWindowsDevice(provider,name string,create bool)(*windowsDevice,error){
    if !validDeviceName(name){return nil,errors.New("Invalid Windows device key name")}
    var storage string;var required uint32
    switch provider{
    case "software":storage="Microsoft Software Key Storage Provider";required=2
    case "tpm":storage="Microsoft Platform Crypto Provider";required=1
    default:return nil,errors.New("Explicit Windows device provider required")
    }
    d:=&windowsDevice{}
    ok:=false;defer func(){if !ok{d.Close()}}()
    r,_,_:=cngOpenProvider.Call(uintptr(unsafe.Pointer(&d.provider)),uintptr(unsafe.Pointer(wstr(storage))),0)
    if r!=0{return nil,cngError("key provider",r)}
    impl,err:=cngDWORD(d.provider,"Impl Type");if err!=nil||impl&required==0{return nil,errors.New("Windows key provider policy rejected")}
    r,_,_=cngOpenKey.Call(d.provider,uintptr(unsafe.Pointer(&d.key)),uintptr(unsafe.Pointer(wstr(name))),0,cngSilent)
    if r!=0{
        if !create||uint32(r)!=cngMissingKey{return nil,cngError("open device key",r)}
        // No overwrite flag. Concurrent first provisioning may fail safely.
        r,_,_=cngCreateKey.Call(d.provider,uintptr(unsafe.Pointer(&d.key)),uintptr(unsafe.Pointer(wstr("ECDSA_P256"))),uintptr(unsafe.Pointer(wstr(name))),0,cngSilent)
        if r!=0{return nil,cngError("create device key",r)}
        if err=cngSetDWORD(d.key,"Export Policy",0);err!=nil{return nil,err}
        if err=cngSetDWORD(d.key,"Key Usage",2);err!=nil{return nil,err}
        r,_,_=cngFinalize.Call(d.key,cngSilent);if r!=0{return nil,cngError("finalize device key",r)}
    }
    policy,err:=cngDWORD(d.key,"Export Policy");if err!=nil||policy!=0{return nil,errors.New("Exportable Windows device key rejected")}
    usage,err:=cngDWORD(d.key,"Key Usage");if err!=nil||usage!=2{return nil,errors.New("Windows key is not signing-only")}
    blob:=make([]byte,72);var n uint32
    r,_,_=cngExport.Call(d.key,0,uintptr(unsafe.Pointer(wstr("ECCPUBLICBLOB"))),0,uintptr(unsafe.Pointer(&blob[0])),uintptr(len(blob)),uintptr(unsafe.Pointer(&n)),cngSilent)
    runtime.KeepAlive(blob)
    if r!=0||n!=72||binary.LittleEndian.Uint32(blob[:4])!=0x31534345||binary.LittleEndian.Uint32(blob[4:8])!=32{return nil,errors.New("Invalid Windows P-256 public key")}
    d.pub=append([]byte{4},blob[8:]...)
    if _,_,err=sharedDeviceDomains(d.pub);err!=nil{return nil,err}
    ok=true;return d,nil
}
func(d *windowsDevice)PublicKey()[]byte{return append([]byte(nil),d.pub...)}
func(d *windowsDevice)SignProof(message []byte)([]byte,error){
    if d.key==0||len(message)==0||len(message)>4096{return nil,errors.New("Invalid device proof request")}
    digest:=sha256.Sum256(message);sig:=make([]byte,64);var n uint32
    r,_,_:=cngSign.Call(d.key,0,uintptr(unsafe.Pointer(&digest[0])),32,uintptr(unsafe.Pointer(&sig[0])),64,uintptr(unsafe.Pointer(&n)),cngSilent)
    runtime.KeepAlive(digest);runtime.KeepAlive(sig)
    if r!=0||n!=64||!sharedProofValid(d.pub,message,sig){return nil,errors.New("Windows device signature failed")}
    return sig,nil
}

// DPAPI current-user scope; product UUID is optional entropy, exactly as in
// SkellCore. Never use the legacy token encryption format for a plugin license.
func sealLicense(raw,product []byte,protect bool)([]byte,error){
    if len(product)!=16||!hexValue(hex.EncodeToString(product),16)||len(raw)==0||len(raw)>4096||protect&&len(raw)!=140{return nil,errors.New("Invalid protected license input")}
    in:=dataBlob{size:uint32(len(raw)),ptr:&raw[0]}
    entropy:=dataBlob{size:16,ptr:&product[0]}
    var out dataBlob
    proc:=cryptUnprotect;if protect{proc=cryptProtect}
    r,_,e:=proc.Call(uintptr(unsafe.Pointer(&in)),0,uintptr(unsafe.Pointer(&entropy)),0,0,cryptprotectUIForbidden,uintptr(unsafe.Pointer(&out)))
    runtime.KeepAlive(raw);runtime.KeepAlive(product)
    if r==0{return nil,fmt.Errorf("Windows license DPAPI: %v",e)}
    if out.ptr==nil{return nil,errors.New("Empty protected license")}
    defer localFree.Call(uintptr(unsafe.Pointer(out.ptr)))
    if out.size==0||out.size>4096{return nil,errors.New("Protected license exceeds limit")}
    data:=unsafe.Slice(out.ptr,int(out.size));defer clear(data)
    if !protect&&len(data)!=140{return nil,errors.New("Invalid decrypted license length")}
    return append([]byte(nil),data...),nil
}
func verifyLocalDevice(raw,product []byte,signer sharedDeviceSigner,keys map[uint32]ed25519.PublicKey)error{
    pub:=signer.PublicKey()
    if err:=verifySharedLicense(raw,product,pub,keys);err!=nil{return err}
    var nonce [32]byte;if _,err:=rand.Read(nonce[:]);err!=nil{return err}
    msg:=append([]byte("SKELL-LOCAL-PROOF-V1\x00"),nonce[:]...);msg=append(msg,raw...)
    sig,err:=signer.SignProof(msg);if err!=nil||!sharedProofValid(pub,msg,sig){return errors.New("Local device possession proof failed")}
    return nil
}
func readRegistryLicense(path string,product []byte)([]byte,error){
    if len(product)!=16{return nil,errors.New("Invalid product UUID")}
    var h syscall.Handle
    if err:=syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER,wstr(path),0,syscall.KEY_QUERY_VALUE,&h);err!=nil{return nil,err}
    defer syscall.RegCloseKey(h)
    var kind uint32;buf:=make([]byte,4096);n:=uint32(len(buf))
    if err:=syscall.RegQueryValueEx(h,wstr(hex.EncodeToString(product)),nil,&kind,&buf[0],&n);err!=nil{return nil,err}
    if kind!=syscall.REG_BINARY||n==0||n>uint32(len(buf)){return nil,errors.New("Invalid registry license value")}
    return sealLicense(buf[:n],product,false)
}
func writeRegistryLicense(path string,product,raw []byte,signer sharedDeviceSigner,keys map[uint32]ed25519.PublicKey)error{
    if err:=verifyLocalDevice(raw,product,signer,keys);err!=nil{return err}
    sealed,err:=sealLicense(raw,product,true);if err!=nil{return err}
    var h syscall.Handle
    r,_,_:=regCreate.Call(uintptr(syscall.HKEY_CURRENT_USER),uintptr(unsafe.Pointer(wstr(path))),0,0,0,syscall.KEY_SET_VALUE,0,uintptr(unsafe.Pointer(&h)),0)
    if r!=0{return fmt.Errorf("Windows license registry open failed: %d",r)}
    defer syscall.RegCloseKey(h)
    r,_,_=regSet.Call(uintptr(h),uintptr(unsafe.Pointer(wstr(hex.EncodeToString(product)))),0,syscall.REG_BINARY,uintptr(unsafe.Pointer(&sealed[0])),uintptr(len(sealed)))
    runtime.KeepAlive(sealed)
    if r!=0{return fmt.Errorf("Windows license registry write failed: %d",r)}
    return nil
}
func registryContainsLicenses(path string)(bool,error){
    var h syscall.Handle
    err:=syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER,wstr(path),0,syscall.KEY_QUERY_VALUE,&h)
    if err==syscall.ERROR_FILE_NOT_FOUND{return false,nil}
    if err!=nil{return false,err}
    defer syscall.RegCloseKey(h)
    var count uint32
    err=syscall.RegQueryInfoKey(h,nil,nil,nil,nil,nil,nil,&count,nil,nil,nil,nil)
    return count!=0,err
}
