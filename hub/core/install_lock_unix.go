//go:build linux || darwin || freebsd
package core
import("errors";"os";"path/filepath";"syscall")
func lockDirectory(root,name string)(func(),error){
 fd,err:=syscall.Open(filepath.Join(root,name),syscall.O_RDWR|syscall.O_CREAT|syscall.O_NOFOLLOW|syscall.O_CLOEXEC,0600)
 if err!=nil{return nil,err}
 f:=os.NewFile(uintptr(fd),name)
 info,err:=f.Stat();if err!=nil||!info.Mode().IsRegular(){f.Close();return nil,errors.New("Invalid folder lock")}
 if err=syscall.Flock(fd,syscall.LOCK_EX|syscall.LOCK_NB);err!=nil{f.Close();return nil,errors.New("Another Hub operation holds the folder lock")}
 return func(){_ = syscall.Flock(fd,syscall.LOCK_UN);f.Close()},nil
}
