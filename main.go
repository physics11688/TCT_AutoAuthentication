package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const version = "0.2.0-dev"
const cooldown = 15 * time.Minute
const lockLifetime = 5 * time.Minute

type config struct {
	Username string `json:"username"`
	Secret   string `json:"secret,omitempty"`
}
type state struct {
	NextAttempt time.Time `json:"next_attempt"`
}

func configDir() (string, error) {
	if runtime.GOOS == "linux" {
		if os.Geteuid() != 0 {
			return "", errors.New("Linuxではsudoで実行してください")
		}
		return "/etc/tct-autoauth", nil
	}
	if runtime.GOOS == "windows" {
		if p := os.Getenv("LOCALAPPDATA"); p != "" {
			return filepath.Join(p, "TCTAutoAuth"), nil
		}
	}
	p, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(p, "TCTAutoAuth"), nil
}
func saveJSON(path string, value any) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if err = json.NewEncoder(f).Encode(value); err != nil {
		f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
func loadJSON(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 65536))
	d.DisallowUnknownFields()
	if err = d.Decode(v); err != nil {
		return err
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errors.New("設定ファイルが不正")
	}
	return nil
}
func acquire(dir string) (func(), error) {
	p := filepath.Join(dir, "run.lock")
	if err := os.Mkdir(p, 0700); err != nil {
		if !os.IsExist(err) {
			return nil, err
		}
		st, e := os.Stat(p)
		if e != nil || time.Since(st.ModTime()) < lockLifetime {
			return nil, errors.New("別の処理が実行中です")
		}
		// Only remove an empty stale directory, never recursively delete.
		if e = os.Remove(p); e != nil {
			return nil, e
		}
		if e = os.Mkdir(p, 0700); e != nil {
			return nil, e
		}
	}
	return func() { _ = os.Remove(p) }, nil
}
func logLine(dir, msg string) {
	fmt.Println(msg)
	p := filepath.Join(dir, "auth.log")
	if st, e := os.Stat(p); e == nil && st.Size() > 256*1024 {
		_ = os.Remove(p + ".1")
		_ = os.Rename(p, p+".1")
	}
	f, e := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if e == nil {
		defer f.Close()
		fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.RFC3339), msg)
	}
}
func line(r *bufio.Reader) (string, error) {
	s, e := r.ReadString('\n')
	if e != nil && !(e == io.EOF && len(s) > 0) {
		return "", e
	}
	return strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r"), nil
}
func configure(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	unlock, err := acquire(dir)
	if err != nil {
		return err
	}
	defer unlock()
	r := bufio.NewReader(os.Stdin)
	fmt.Print("ユーザー名: ")
	user, err := line(r)
	if err != nil {
		return err
	}
	user = strings.TrimSpace(user)
	if user == "" || len(user) > 512 {
		return errors.New("ユーザー名が不正")
	}
	pw, err := readPassword(r, "パスワード: ")
	if err != nil {
		return err
	}
	again, err := readPassword(r, "確認: ")
	if err != nil {
		return err
	}
	if pw == "" || pw != again || len(pw) > 4096 {
		return errors.New("パスワードが空、長すぎる、または一致しません")
	}
	secret, err := protect(pw)
	if err != nil {
		return err
	}
	if err = saveJSON(filepath.Join(dir, "config.json"), config{user, secret}); err != nil {
		return err
	}
	if err = os.Remove(filepath.Join(dir, "state.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	logLine(dir, "設定を保存しました")
	return nil
}
func run(ctx context.Context, dir string) error {
	unlock, err := acquire(dir)
	if err != nil {
		return err
	}
	defer unlock()
	e := newEngine()
	defer e.client.CloseIdleConnections()
	// Wait for IP/DNS readiness, but never retry credential POSTs within an invocation.
	var p portal
	var online bool
	for i := 0; i < 3; i++ {
		p, online, err = e.discover(ctx)
		if err == nil {
			break
		}
		if !errors.Is(err, errNotReady) {
			return err
		}
		if i < 2 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(i+1) * time.Second):
			}
		}
	}
	if err != nil {
		return err
	}
	if online {
		logLine(dir, "インターネット接続済み")
		return nil
	}
	var c config
	if err = loadJSON(filepath.Join(dir, "config.json"), &c); err != nil {
		return errors.New("未設定、または設定を読み込めません。configureを実行してください")
	}
	if c.Username == "" {
		return errors.New("ユーザー名が未設定")
	}
	var s state
	sp := filepath.Join(dir, "state.json")
	if err = loadJSON(sp, &s); err != nil && !os.IsNotExist(err) {
		return errors.New("再試行状態が不正。configureで再設定してください")
	}
	if time.Now().Before(s.NextAttempt) {
		return fmt.Errorf("認証再試行を抑制中: %s まで", s.NextAttempt.Format(time.RFC3339))
	}
	pw, err := unprotect(c.Secret)
	if err != nil {
		return err
	}
	if pw == "" {
		return errors.New("パスワードが未設定")
	}
	err = e.authenticate(ctx, p, c.Username, pw, func() error { return saveJSON(sp, state{time.Now().Add(cooldown)}) })
	if err != nil {
		return err
	}
	if err = os.Remove(sp); err != nil && !os.IsNotExist(err) {
		return err
	}
	logLine(dir, "認証成功: HTTPS接続を確認しました")
	return nil
}
func forget(dir string) error {
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	}
	unlock, err := acquire(dir)
	if err != nil {
		return err
	}
	defer unlock()
	if err = forgetSecret(); err != nil {
		return err
	}
	for _, name := range []string{"config.json", "state.json", "auth.log", "auth.log.1"} {
		if err = os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
func execute() error {
	if len(os.Args) != 2 {
		return errors.New("使い方: tct-autoauth configure | run | status | forget | version")
	}
	if os.Args[1] == "version" {
		fmt.Println(version)
		return nil
	}
	if os.Args[1] == "status" {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		e := newEngine()
		defer e.client.CloseIdleConnections()
		_, online, err := e.discover(ctx)
		if err != nil {
			return err
		}
		if online {
			fmt.Println("HTTPS接続済み")
		} else {
			fmt.Println("対象認証ページを検出（資格情報は未送信）")
		}
		return nil
	}
	dir, err := configDir()
	if err != nil {
		return err
	}
	switch os.Args[1] {
	case "configure":
		return configure(dir)
	case "forget":
		return forget(dir)
	case "run":
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		defer cancel()
		if _, err = os.Stat(filepath.Join(dir, "config.json")); err != nil {
			return errors.New("未設定。configureを実行してください")
		}
		if err = run(ctx, dir); err != nil {
			logLine(dir, err.Error())
			return err
		}
		return nil
	default:
		return errors.New("不明なコマンド")
	}
}
func main() {
	if err := execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
