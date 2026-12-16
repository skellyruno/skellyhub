//go:build !windows && !linux && !darwin && !freebsd
package core
import "errors"
func lockDirectory(root,name string)(func(),error){return nil,errors.New("Exclusive folder locking unavailable on this platform")}
