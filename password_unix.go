//go:build linux || darwin

package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

func readPassword(r *bufio.Reader, prompt string) (string, error) {
	// Fail closed if input is not an interactive terminal.
	cmd := exec.Command("stty", "-g")
	cmd.Stdin = os.Stdin
	b, err := cmd.Output()
	if err != nil {
		return "", errors.New("端末で実行してください")
	}
	fmt.Print(prompt)
	cmd = exec.Command("stty", "-echo")
	cmd.Stdin = os.Stdin
	if err = cmd.Run(); err != nil {
		return "", err
	}
	defer func() {
		c := exec.Command("stty", strings.TrimSpace(string(b)))
		c.Stdin = os.Stdin
		_ = c.Run()
		fmt.Println()
	}()
	return line(r)
}
