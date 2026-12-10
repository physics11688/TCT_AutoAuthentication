package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStateAndLock(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "state.json")
	s := state{time.Now().Add(time.Minute).Round(0)}
	if err := saveJSON(p, s); err != nil {
		t.Fatal(err)
	}
	var got state
	if err := loadJSON(p, &got); err != nil || !got.NextAttempt.Equal(s.NextAttempt) {
		t.Fatal("state round trip failed", err)
	}
	if err := saveJSON(p, s); err != nil {
		t.Fatal("overwrite failed", err)
	}
	unlock, err := acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	if second, e := acquire(dir); e == nil {
		second()
		t.Fatal("second lock acquired")
	}
	unlock()
	unlock, err = acquire(dir)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	if err = os.WriteFile(p, []byte(`{"next_attempt":"bad"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if loadJSON(p, &got) == nil {
		t.Fatal("invalid state accepted")
	}
}
