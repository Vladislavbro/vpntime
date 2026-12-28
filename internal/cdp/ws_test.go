package cdp

import (
	"bufio"
	"bytes"
	"testing"
)

func TestFrameRoundTrip(t *testing.T) {
	cases := []struct {
		name    string
		payload []byte
		masked  bool
	}{
		{"empty", []byte{}, true},
		{"short_masked", []byte("hello cdp"), true},
		{"short_unmasked", []byte("server reply"), false},
		{"medium_16bit", bytes.Repeat([]byte("a"), 300), true},
		{"large_16bit_edge", bytes.Repeat([]byte("b"), 70000), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := encodeFrame(0x1, tc.payload, tc.masked)
			fin, op, got, err := readFrame(bufio.NewReader(bytes.NewReader(raw)))
			if err != nil {
				t.Fatalf("readFrame error: %v", err)
			}
			if !fin {
				t.Fatal("expected fin=true")
			}
			if op != 0x1 {
				t.Fatalf("got opcode %d, want 1", op)
			}
			if !bytes.Equal(got, tc.payload) {
				t.Fatalf("payload mismatch: got %d bytes, want %d bytes", len(got), len(tc.payload))
			}
		})
	}
}

func TestIsLoopbackWSURL(t *testing.T) {
	valid := []string{
		"ws://127.0.0.1:9222/devtools/browser/abc",
		"ws://localhost:9222/devtools/browser/abc",
		"ws://[::1]:9222/devtools/browser/abc",
	}
	for _, u := range valid {
		if !isLoopbackWSURL(u) {
			t.Errorf("isLoopbackWSURL(%q) = false, want true", u)
		}
	}

	invalid := []string{
		"wss://127.0.0.1:9222/devtools/browser/abc",
		"ws://192.168.1.10:9222/devtools/browser/abc",
		"ws://evil.example:9222/devtools/browser/abc",
		"http://127.0.0.1:9222/json/version",
		"",
	}
	for _, u := range invalid {
		if isLoopbackWSURL(u) {
			t.Errorf("isLoopbackWSURL(%q) = true, want false", u)
		}
	}
}
