package main

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const good = "https://captive4.tokuyama.ac.jp:1003/fgtauth?0123456789abcdef"

func TestPortalValidation(t *testing.T) {
	for _, s := range []string{good, strings.Replace(good, "?", "?magic=", 1)} {
		if _, ok := parsePortal(s); !ok {
			t.Errorf("valid portal rejected: %s", s)
		}
	}
	for _, s := range []string{
		strings.Replace(good, "https:", "http:", 1), strings.Replace(good, portalHost, portalHost+".evil.example", 1), strings.Replace(good, portalHost, "evil.example/"+portalHost, 1), strings.Replace(good, portalHost, "evil@"+portalHost, 1), strings.Replace(good, ":1003", ":443", 1), strings.Replace(good, "/fgtauth", "/other", 1), good + "&other=x", good + "#x", strings.Replace(good, "0123456789abcdef", "invalid", 1),
	} {
		if _, ok := parsePortal(s); ok {
			t.Errorf("invalid portal accepted: %s", s)
		}
	}
	if p, ok := findPortal(reply{body: `<script>window.location="` + good + `";</script>`}); !ok || p.Magic != "0123456789abcdef" {
		t.Fatal("HTML discovery failed")
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(r *http.Request, code int, body, location string) *http.Response {
	h := make(http.Header)
	if location != "" {
		h.Set("Location", location)
	}
	return &http.Response{StatusCode: code, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: r}
}
func fakeEngine(f transportFunc) *engine {
	return &engine{client: &http.Client{Transport: f, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, probe: "http://probe.example/test", secureProbe: "https://probe.example/204"}
}
func TestDiscover(t *testing.T) {
	for _, tc := range []struct {
		name, location, body            string
		secure                          int
		wantPortal, wantOnline, wantErr bool
	}{
		{"online", "", "", 204, false, true, false}, {"captive", good, "", 403, true, false, false}, {"html", "", `window.location="` + good + `"`, 403, true, false, false}, {"unexpected", "https://evil.example/", "", 403, false, false, true}, {"http-only", "", "Microsoft Connect Test", 403, false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := fakeEngine(func(r *http.Request) (*http.Response, error) {
				if r.URL.Scheme == "https" {
					return response(r, tc.secure, "", ""), nil
				}
				return response(r, 200, tc.body, tc.location), nil
			})
			p, online, err := e.discover(context.Background())
			if (p.URL != nil) != tc.wantPortal || online != tc.wantOnline || (err != nil) != tc.wantErr {
				t.Fatalf("unexpected discovery: portal=%v online=%v err=%v", p.URL != nil, online, err)
			}
		})
	}
}
func TestAuthentication(t *testing.T) {
	for _, tc := range []struct {
		name                string
		beforeError         bool
		postCode, wantPosts int
		wantErr             bool
	}{{"success", false, 302, 1, false}, {"failed state write", true, 200, 0, true}, {"rejected", false, 401, 1, true}} {
		t.Run(tc.name, func(t *testing.T) {
			posts := 0
			prepared := false
			e := fakeEngine(func(r *http.Request) (*http.Response, error) {
				if r.URL.Hostname() == "probe.example" {
					return response(r, 204, "", ""), nil
				}
				if r.URL.String() != good {
					t.Fatalf("unexpected destination: %s", r.URL)
				}
				if r.Method == http.MethodGet {
					return response(r, 200, "portal", ""), nil
				}
				posts++
				if !prepared {
					t.Fatal("POST occurred before state was saved")
				}
				b, _ := io.ReadAll(r.Body)
				v, _ := url.ParseQuery(string(b))
				if v.Get("username") != "test-user" || v.Get("password") != "test&pass" || v.Get("magic") != "0123456789abcdef" {
					t.Fatal("form data mismatch")
				}
				return response(r, tc.postCode, "", "https://evil.example/"), nil
			})
			p, _ := parsePortal(good)
			err := e.authenticate(context.Background(), p, "test-user", "test&pass", func() error {
				if tc.beforeError {
					return errors.New("write failed")
				}
				prepared = true
				return nil
			})
			if posts != tc.wantPosts || (err != nil) != tc.wantErr {
				t.Fatalf("posts=%d err=%v", posts, err)
			}
		})
	}
}
func TestTLSAndRedirectPolicy(t *testing.T) {
	e := newEngine()
	defer e.client.CloseIdleConnections()
	tr := e.client.Transport.(*http.Transport)
	if tr.TLSClientConfig.InsecureSkipVerify || tr.TLSClientConfig.MinVersion < tls.VersionTLS12 || tr.Proxy != nil {
		t.Fatal("insecure transport configuration")
	}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) }))
	defer s.Close()
	if _, err := e.request(context.Background(), http.MethodGet, s.URL, nil); err == nil {
		t.Fatal("untrusted certificate accepted")
	}
}
