package main

// Linux headless: credential file lives in a root-only 0700 directory, mode 0600.
// This is filesystem protection, not encryption at rest.
func protect(p string) (string, error)   { return p, nil }
func unprotect(p string) (string, error) { return p, nil }
func forgetSecret() error                { return nil }
