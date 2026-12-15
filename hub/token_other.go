//go:build !windows

package main

func protectToken(plain []byte) ([]byte, error)    { return plain, nil }
func unprotectToken(cipher []byte) ([]byte, error) { return cipher, nil }
