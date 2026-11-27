package main

import (
	"errors"
	"fmt"
	"testing"
)

func TestBrowserURL(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1:8080": "http://127.0.0.1:8080",
		":8080":          "http://127.0.0.1:8080",
		"0.0.0.0:9000":   "http://127.0.0.1:9000",
		"[::]:9000":      "http://127.0.0.1:9000",
		"localhost:8080": "http://localhost:8080",
	}
	for addr, want := range cases {
		if got := browserURL(addr); got != want {
			t.Errorf("browserURL(%q) = %q, want %q", addr, got, want)
		}
	}
}

func TestIsAddressInUse(t *testing.T) {
	if !isAddressInUse(fmt.Errorf("listen tcp :8080: bind: address already in use")) {
		t.Fatal("textual address-in-use error must be recognized")
	}
	if isAddressInUse(errors.New("permission denied")) {
		t.Fatal("unrelated errors must not be treated as address-in-use")
	}
}
