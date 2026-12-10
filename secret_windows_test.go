package main

import "testing"

func TestDPAPI(t *testing.T) {
	p := "test-秘密-&-0123456789012345678901234567890123456789"
	s, e := protect(p)
	if e != nil || s == p {
		t.Fatal("DPAPI protect failed", e)
	}
	g, e := unprotect(s)
	if e != nil || g != p {
		t.Fatal("DPAPI round trip failed", e)
	}
}
