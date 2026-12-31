// Package qrsvg draws a QR code as one SVG path: docs/architecture/contract.md §5.3.
package qrsvg

import (
	"strconv"
	"strings"

	"rsc.io/qr"
)

type Picture struct {
	Size int    `json:"size"`
	Path string `json:"path"`
}

const quiet = 4

func Encode(text string) (*Picture, error) {
	code, err := qr.Encode(text, qr.M)
	if err != nil {
		return nil, err
	}
	var path strings.Builder
	for y := 0; y < code.Size; y++ {
		for x := 0; x < code.Size; {
			if !code.Black(x, y) {
				x++
				continue
			}
			start := x
			for x < code.Size && code.Black(x, y) {
				x++
			}
			run := strconv.Itoa(x - start)
			path.WriteString("M" + strconv.Itoa(start+quiet) + " " + strconv.Itoa(y+quiet) + "h" + run + "v1h-" + run + "z")
		}
	}
	return &Picture{Size: code.Size + 2*quiet, Path: path.String()}, nil
}
