package main

import (
	"bufio"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

type dataBlob struct {
	size uint32
	data *byte
}

var crypt32 = syscall.NewLazyDLL("crypt32.dll")
var kernel32 = syscall.NewLazyDLL("kernel32.dll")
var cryptProtect = crypt32.NewProc("CryptProtectData")
var cryptUnprotect = crypt32.NewProc("CryptUnprotectData")
var localFree = kernel32.NewProc("LocalFree")

func crypt(p []byte, encrypt bool) ([]byte, error) {
	if len(p) == 0 {
		return nil, errors.New("資格情報が空です")
	}
	in := dataBlob{uint32(len(p)), &p[0]}
	var out dataBlob
	proc := cryptProtect
	if !encrypt {
		proc = cryptUnprotect
	}
	ret, _, _ := proc.Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(p)
	if ret == 0 {
		return nil, errors.New("DPAPIによる資格情報の処理に失敗")
	}
	if out.data == nil {
		return nil, errors.New("DPAPIの応答が空です")
	}
	defer localFree.Call(uintptr(unsafe.Pointer(out.data)))
	return append([]byte(nil), unsafe.Slice(out.data, int(out.size))...), nil
}
func protect(p string) (string, error) {
	b, e := crypt([]byte(p), true)
	return base64.StdEncoding.EncodeToString(b), e
}
func unprotect(p string) (string, error) {
	b, e := base64.StdEncoding.DecodeString(p)
	if e != nil {
		return "", errors.New("資格情報の形式が不正")
	}
	raw, e := crypt(b, false)
	return string(raw), e
}
func forgetSecret() error { return nil }
func readPassword(r *bufio.Reader, prompt string) (string, error) {
	get := kernel32.NewProc("GetConsoleMode")
	set := kernel32.NewProc("SetConsoleMode")
	h := os.Stdin.Fd()
	var mode uint32
	ret, _, _ := get.Call(h, uintptr(unsafe.Pointer(&mode)))
	if ret == 0 {
		return "", errors.New("コンソールで実行してください")
	}
	fmt.Print(prompt)
	ret, _, _ = set.Call(h, uintptr(mode&^4))
	if ret == 0 {
		return "", errors.New("パスワード入力の設定に失敗")
	}
	defer func() { set.Call(h, uintptr(mode)); fmt.Println() }()
	return line(r)
}
