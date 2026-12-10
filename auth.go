package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const (
	portalHost     = "captive4.tokuyama.ac.jp"
	probeURL       = "http://www.msftconnecttest.com/connecttest.txt"
	secureProbeURL = "https://www.google.com/generate_204"
)

var urlPattern = regexp.MustCompile(`https://[^\s"'<>\\]+`)
var magicPattern = regexp.MustCompile(`^[0-9a-fA-F]{8,128}$`)
var errNotReady = errors.New("ネットワークの準備未完了、または確認先に接続できません")

type portal struct {
	URL   *url.URL
	Magic string
}
type reply struct {
	code           int
	location, body string
}
type engine struct {
	client             *http.Client
	probe, secureProbe string
}

func newEngine() *engine {
	jar, _ := cookiejar.New(nil)
	return &engine{client: &http.Client{
		Timeout: 5 * time.Second, Jar: jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 3 * time.Second}).DialContext,
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, TLSHandshakeTimeout: 3 * time.Second,
			ResponseHeaderTimeout: 4 * time.Second, MaxIdleConns: 4, IdleConnTimeout: 10 * time.Second},
	}, probe: probeURL, secureProbe: secureProbeURL}
}

// Only the school's exact TLS endpoint may receive credentials. Never follow redirects.
func parsePortal(raw string) (portal, bool) {
	u, err := url.Parse(html.UnescapeString(strings.TrimSpace(raw)))
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), portalHost) || u.Port() != "1003" || u.User != nil || u.Fragment != "" || u.EscapedPath() != "/fgtauth" || u.Opaque != "" {
		return portal{}, false
	}
	magic := u.RawQuery
	if strings.HasPrefix(magic, "magic=") {
		magic = strings.TrimPrefix(magic, "magic=")
	}
	if !magicPattern.MatchString(magic) {
		return portal{}, false
	}
	return portal{u, magic}, true
}
func findPortal(r reply) (portal, bool) {
	if p, ok := parsePortal(r.location); ok {
		return p, true
	}
	for _, s := range urlPattern.FindAllString(html.UnescapeString(r.body), -1) {
		if p, ok := parsePortal(s); ok {
			return p, true
		}
	}
	return portal{}, false
}
func (e *engine) request(ctx context.Context, method, target string, form url.Values) (reply, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return reply{}, errors.New("リクエストの作成に失敗")
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("Cache-Control", "no-cache")
	res, err := e.client.Do(req)
	if err != nil {
		return reply{}, errors.New("通信失敗（経路・DNS・TLS証明書を確認してください）")
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 65537))
	if err != nil || len(b) > 65536 {
		return reply{}, errors.New("応答の取得に失敗")
	}
	return reply{res.StatusCode, res.Header.Get("Location"), string(b)}, nil
}
func (e *engine) online(ctx context.Context) bool {
	r, err := e.request(ctx, http.MethodGet, e.secureProbe, nil)
	return err == nil && r.code == 204 && r.body == "" && r.location == ""
}
func (e *engine) discover(ctx context.Context) (portal, bool, error) {
	// Try HTTPS first to avoid disclosing network information to HTTP on normal networks.
	if e.online(ctx) {
		return portal{}, true, nil
	}
	r, err := e.request(ctx, http.MethodGet, e.probe, nil)
	if err != nil {
		return portal{}, false, errNotReady
	}
	if p, ok := findPortal(r); ok {
		return p, false, nil
	}
	if r.code == 200 && strings.TrimSpace(r.body) == "Microsoft Connect Test" {
		return portal{}, false, errors.New("HTTPは通りますがHTTPS接続を確認できません（認証は送信しません）")
	}
	return portal{}, false, errors.New("対象の認証ページを検出できません（認証は送信しません）")
}
func (e *engine) authenticate(ctx context.Context, p portal, user, password string, beforePost func() error) error {
	// Re-validate immediately before any credential transfer.
	checked, ok := parsePortal(p.URL.String())
	if !ok || checked.Magic != p.Magic {
		return errors.New("許可されていない認証先")
	}
	r, err := e.request(ctx, http.MethodGet, p.URL.String(), nil)
	if err != nil {
		return fmt.Errorf("認証ページを開けません: %w", err)
	}
	if r.code < 200 || r.code >= 300 {
		return fmt.Errorf("認証ページのHTTP状態: %d", r.code)
	}
	if err = beforePost(); err != nil {
		return err
	}
	form := url.Values{"username": {user}, "password": {password}, "4Tredir": {e.probe}, "magic": {p.Magic}}
	r, err = e.request(ctx, http.MethodPost, p.URL.String(), form)
	if err != nil {
		return errors.New("認証送信結果不明。再送せずクールダウンします")
	}
	if r.code >= 400 {
		return fmt.Errorf("認証サーバーのHTTP状態: %d。再送しません", r.code)
	}
	for i := 0; i < 3; i++ {
		if e.online(ctx) {
			return nil
		}
		if i < 2 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Second):
			}
		}
	}
	return errors.New("認証後のHTTPS接続を確認できません。再送しません")
}
