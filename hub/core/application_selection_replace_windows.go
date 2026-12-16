//go:build windows
package core
import ("syscall";"unsafe";"fmt")

// Same-volume replacement; no delete-first fallback. WRITE_THROUGH requests
// completion before returning, but is not a physical power-loss guarantee.
func replaceApplicationSelection(source,target string)error{
 a,err:=syscall.UTF16PtrFromString(source);if err!=nil{return err}
 b,err:=syscall.UTF16PtrFromString(target);if err!=nil{return err}
 return moveSelectionFile(a,b)
}

func moveSelectionFile(a,b *uint16)error{
 r,_,err:=syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileExW").Call(uintptr(unsafe.Pointer(a)),uintptr(unsafe.Pointer(b)),0x1|0x8)
 if r==0{return fmt.Errorf("replace application selection: %w",err)}
 return nil
}
