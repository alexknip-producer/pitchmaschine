package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func fixture(tag string) (engineVersion, []byte) {
	b := []byte(tag)
	return engineVersion{tag, 1, fmt.Sprintf("%x", sha256.Sum256(b)), len(b)}, b
}
func TestReleaseLifecycle(t *testing.T) {
	v, b := fixture("live-1")
	failProbe := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/releases/latest"):
			json.NewEncoder(w).Encode(map[string]string{"tag_name": v.Tag})
		case strings.HasSuffix(r.URL.Path, "/manifest.json"):
			json.NewEncoder(w).Encode(v)
		case strings.HasSuffix(r.URL.Path, "/"+moduleName):
			w.Write(b)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	u := updater{t.TempDir(), server.URL, server.URL, server.Client(), func(_ string) error {
		if failProbe {
			return fmt.Errorf("ABI")
		}
		return nil
	}}
	update := func(ok bool) history {
		t.Helper()
		h, e := u.latest(context.Background(), u.saved())
		if (e == nil) != ok {
			t.Fatalf("unexpected update %v", e)
		}
		return h
	}
	first := update(true)
	if first.Current != v {
		t.Fatal(first)
	}
	v, b = fixture("live-2")
	second := update(true)
	if second.Previous != first.Current {
		t.Fatal(second)
	}
	v, b = fixture("live-3")
	b[0] ^= 1
	update(false)
	v, b = fixture("live-4")
	failProbe = true
	update(false)
	server.Close()
	update(false)
	if u.saved() != second {
		t.Fatal("last good release lost")
	}
	os.WriteFile(u.path(second.Current), []byte("broken"), 0600)
	if u.saved().Current != first.Current {
		t.Fatal("rollback failed")
	}
}
