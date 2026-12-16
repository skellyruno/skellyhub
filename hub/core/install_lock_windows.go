//go:build windows
package core

import (
 "errors"
 "os"
 "path/filepath"
 "syscall"
)

// The kernel releases this exclusive handle even if the process is killed.
// Do not delete the lock file; a live handle must never be replaced.
func lockDirectory(root,name string)(func(),error){
 path,err:=syscall.UTF16PtrFromString(filepath.Join(root,name));if err!=nil{return nil,err}
 h,err:=syscall.CreateFile(path,syscall.GENERIC_READ|syscall.GENERIC_WRITE,0,nil,syscall.OPEN_ALWAYS,syscall.FILE_ATTRIBUTE_NORMAL|syscall.FILE_FLAG_OPEN_REPARSE_POINT,0)
 if err!=nil{return nil,errors.New("Another Hub operation holds the folder lock, or access is denied")}
 f:=os.NewFile(uintptr(h),name)
 info,err:=f.Stat()
 if err!=nil||!info.Mode().IsRegular(){f.Close();return nil,errors.New("Invalid folder lock")}
 return func(){f.Close()},nil
}
