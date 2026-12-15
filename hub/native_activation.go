package main

import (
 "context"
 "crypto/ed25519"
 "encoding/hex"
 "errors"
 "strconv"
 "runtime"
)

// Build-time public trust only. The key provider is an explicit release
// policy, not a fallback chosen by the server or a product.
var nativeDeviceProvider string
var licenseTrustKeyID string
var licenseTrustKeyHex string
const customerDeviceKeyName = "SkellLicense.v1.customer"

type nativeLicensePolicy struct{
 provider string
 products map[string]string
 keys map[uint32]ed25519.PublicKey
}

func configuredNativePolicy()(nativeLicensePolicy,error){
 var p nativeLicensePolicy
 if runtime.GOOS!="windows"||nativeDeviceProvider!="software"&&nativeDeviceProvider!="tpm"{return p,errors.New("Windows device provider not configured")}
 _,releaseKey,products,err:=releaseTrustConfig(releaseTrustKeyID,releaseTrustKeyHex,releaseProductMapJSON)
 if err!=nil{return p,err}
 id,err:=strconv.ParseUint(licenseTrustKeyID,10,32)
 pub,e:=hex.DecodeString(licenseTrustKeyHex)
 if err!=nil||id==0||e!=nil||!hexValue(licenseTrustKeyHex,32)||string(pub)==string(releaseKey){return p,errors.New("Independent pinned license issuer required")}
 return nativeLicensePolicy{nativeDeviceProvider,products,map[uint32]ed25519.PublicKey{uint32(id):pub}},nil
}

func(a *Hub) activateNative(ctx context.Context,slug string)error{
 if !isSlug(slug){return errors.New("Invalid product")}
 p,err:=configuredNativePolicy();if err!=nil{return err}
 id:=p.products[slug]
 if !hexValue(id,16){return errors.New("Product not pinned in this build")}
 if a.shared==nil{return errors.New("Shared authority unavailable")}
 lib,err:=a.shared.library(ctx);if err!=nil{return err}
 for _,item:=range lib.Products{
  if item.Slug==slug&&item.ProductID==id&&item.Tier=="paid"&&item.Owned{
   return persistNativeActivation(ctx,a.shared,p,id)
  }
 }
 return errors.New("A verified paid entitlement is required")
}
