package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os/exec"
	"strings"
	"time"
)

const keychainService = "jp.ac.tokuyama.tct-autoauth"
const keychainAccount = "TCTAutoAuth"

func protect(p string) (string, error) {
	// Base64 ensures the interactive command contains only safe token characters;
	// it is not encryption. The password is stored in Keychain, not on argv.
	enc := base64.StdEncoding.EncodeToString([]byte(p))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/security", "-i")
	cmd.Stdin = bytes.NewBufferString("add-generic-password -a " + keychainAccount + " -s " + keychainService + " -U -w " + enc + "\n")
	if err := cmd.Run(); err != nil {
		return "", errors.New("キーチェーンへの保存に失敗")
	}
	got, err := unprotect("")
	if err != nil || got != p {
		return "", errors.New("キーチェーンへの保存を確認できません")
	}
	return "", nil
}
func unprotect(_ string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "/usr/bin/security", "find-generic-password", "-a", keychainAccount, "-s", keychainService, "-w").Output()
	if err != nil {
		return "", errors.New("キーチェーンを読み込めません")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil {
		return "", errors.New("キーチェーンの形式が不正")
	}
	return string(raw), nil
}
func forgetSecret() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := exec.CommandContext(ctx, "/usr/bin/security", "delete-generic-password", "-a", keychainAccount, "-s", keychainService).Run()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok && e.ExitCode() == 44 {
			return nil
		}
		return errors.New("キーチェーンの削除に失敗")
	}
	return nil
}
