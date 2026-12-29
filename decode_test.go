package main

import (
	"strings"
	"testing"
)

func TestDecoderUTF8Split(t *testing.T) {
	text := "Grüße ✓ 日本 😀 ende"
	data := []byte(text)
	// every way to cut the bytes in two gives the same text
	for cut := 0; cut <= len(data); cut++ {
		d := &decoder{}
		got := d.write(data[:cut]) + d.write(data[cut:]) + d.finish()
		if got != text {
			t.Fatalf("cut at %d: %q", cut, got)
		}
	}
	// in three pieces, byte by byte
	d := &decoder{}
	var sb strings.Builder
	for _, b := range data {
		sb.WriteString(d.write([]byte{b}))
	}
	sb.WriteString(d.finish())
	if sb.String() != text {
		t.Errorf("byte by byte: %q", sb.String())
	}
}

func TestDecoderCodePages(t *testing.T) {
	bytes := []byte{'g', 0x84, 'n', 'g', 0x81, 0xe1, ' ', 0x8e, ' ', 0x99, ' ', 0x9a}
	if got := (&decoder{oem: true}).write(bytes); got != "gängüß Ä Ö Ü" {
		t.Errorf("code page 850: %q", got)
	}
	if got := (&decoder{}).write([]byte{0xe4, 0xfc}); got != "äü" { // Latin-1
		t.Errorf("Latin-1: %q", got)
	}
	// valid and invalid mixed
	if got := (&decoder{oem: true}).write([]byte("ä\x84")); got != "ää" {
		t.Errorf("mixed: %q", got)
	}
	// a cut character that never ends is not lost
	d := &decoder{}
	d.write([]byte("a\xe2\x82"))
	if rest := d.finish(); rest == "" {
		t.Error("the rest at the end is lost")
	}
	if len(cp850) != 128 {
		t.Errorf("the table has %d characters", len(cp850))
	}
}
