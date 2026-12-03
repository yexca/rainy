package qrsvg

import (
	"strings"
	"testing"
)

func TestEncode(t *testing.T) {
	p, err := Encode("otpauth://totp/Rainy:alice?secret=JBSWY3DPEHPK3PXP&issuer=Rainy")
	if err != nil {
		t.Fatal(err)
	}
	// Version 4 or larger plus the quiet zone on both sides.
	if p.Size < 21+2*quiet || (p.Size-2*quiet-17)%4 != 0 {
		t.Fatalf("size = %d, want a QR version size plus the quiet zone", p.Size)
	}
	if !strings.HasPrefix(p.Path, "M4 4h7v1h-7z") {
		t.Fatalf("path starts %q, want the top-left finder pattern inside the quiet zone", p.Path[:min(len(p.Path), 20)])
	}
}
