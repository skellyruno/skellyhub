//go:build windows

package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const cryptprotectUIForbidden = 0x1

var crypt32 = syscall.NewLazyDLL("crypt32.dll")
var kernel32 = syscall.NewLazyDLL("kernel32.dll")
var cryptProtect = crypt32.NewProc("CryptProtectData")
var cryptUnprotect = crypt32.NewProc("CryptUnprotectData")
var localFree = kernel32.NewProc("LocalFree")

type dataBlob struct {
	size uint32
	ptr  *byte
}

func protectToken(plain []byte) ([]byte, error)    { return dpapi(plain, true) }
func unprotectToken(cipher []byte) ([]byte, error) { return dpapi(cipher, false) }
func dpapi(input []byte, protect bool) ([]byte, error) {
	if len(input) == 0 {
		return []byte{}, nil
	}
	in := dataBlob{size: uint32(len(input)), ptr: &input[0]}
	var out dataBlob
	proc := cryptUnprotect
	if protect {
		proc = cryptProtect
	}
	var ret uintptr
	var e error
	if protect {
		ret, _, e = proc.Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, cryptprotectUIForbidden, uintptr(unsafe.Pointer(&out)))
	} else {
		ret, _, e = proc.Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, cryptprotectUIForbidden, uintptr(unsafe.Pointer(&out)))
	}
	runtime.KeepAlive(input)
	if ret == 0 {
		return nil, fmt.Errorf("Windows DPAPI: %v", e)
	}
	defer localFree.Call(uintptr(unsafe.Pointer(out.ptr)))
	if out.size == 0 {
		return []byte{}, nil
	}
	result := make([]byte, int(out.size))
	copy(result, unsafe.Slice(out.ptr, int(out.size)))
	return result, nil
}
