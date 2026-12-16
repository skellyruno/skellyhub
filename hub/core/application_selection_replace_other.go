//go:build !windows
package core
import "os"
func replaceApplicationSelection(source,target string)error{return os.Rename(source,target)}
