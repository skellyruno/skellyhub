//go:build windows
package main
import("context";"encoding/hex";"errors";"syscall")

func persistNativeActivation(ctx context.Context,s *sharedConnection,p nativeLicensePolicy,id string)error{
 product,err:=hex.DecodeString(id);if err!=nil||len(product)!=16{return errors.New("Invalid product identity")}
 // Never silently create a replacement identity if any shared license
 // already exists. A lost device key requires explicit recovery.
 hasLicenses,err:=registryContainsLicenses(licenseRegistryPath);if err!=nil{return err}
 d,err:=openWindowsDevice(p.provider,customerDeviceKeyName,!hasLicenses)
 if err!=nil{return err};defer d.Close()
 old,err:=readRegistryLicense(licenseRegistryPath,product)
 if err==nil{
  // Preserve a valid existing offline license. Server ownership was checked
  // immediately before this worker operation; no unnecessary slot consumed.
  if verifyLocalDevice(old,product,d,p.keys)==nil{return nil}
  return errors.New("Existing shared license needs explicit recovery; it was preserved")
 }
 if err!=syscall.ERROR_FILE_NOT_FOUND{return errors.New("Existing shared license could not be read; it was preserved")}
 token,err:=s.activateBound(ctx,id,d,p.keys);if err!=nil{return err}
 if err=writeRegistryLicense(licenseRegistryPath,product,token,d,p.keys);err!=nil{return errors.New("Activation issued but storage failed; retry with the same device key")}
 return nil
}
