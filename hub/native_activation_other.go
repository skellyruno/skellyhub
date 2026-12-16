//go:build !windows
package main
import("context";"errors")
func persistNativeActivation(context.Context,*sharedConnection,nativeLicensePolicy,string)error{
 return errors.New("Native Windows licensing is unavailable on this platform")
}
