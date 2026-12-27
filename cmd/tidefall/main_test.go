package main

import (
	"errors"
	"testing"
)

func TestIsWSLDetection(t *testing.T) {
	cases := []struct {
		name     string
		env      string
		proc     string
		procErr  error
		expected bool
	}{
		{"env set", "Ubuntu", "", errors.New("no proc"), true},
		{"env empty, proc read error", "", "", errors.New("no proc"), false},
		{"proc microsoft lower", "", "Linux version 5.15 microsoft-standard-WSL2", nil, true},
		{"proc WSL upper", "", "Linux version 5.15 WSL", nil, true},
		{"native linux", "", "Linux version 6.8.0-generic", nil, false},
		{"proc missing", "", "", errors.New("no proc"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			getenv := func(key string) string {
				if key == "WSL_DISTRO_NAME" {
					return tc.env
				}
				return ""
			}
			readFile := func(string) ([]byte, error) {
				if tc.procErr != nil {
					return nil, tc.procErr
				}
				return []byte(tc.proc), nil
			}
			if got := isWSLWith(getenv, readFile); got != tc.expected {
				t.Fatalf("isWSLWith = %v, want %v", got, tc.expected)
			}
		})
	}
}

func TestWindowTitleFallback(t *testing.T) {
	if got := windowTitleFor(true); got != "Tidefall" {
		t.Fatalf("WSL title = %q", got)
	}
	if got := windowTitleFor(false); got != "潮汐弈 Tidefall" {
		t.Fatalf("default title = %q", got)
	}
}
