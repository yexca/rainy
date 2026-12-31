package artwork

import (
	"image"
	"image/color"
	"math"
	"testing"
)

var (
	navy  = color.NRGBA{20, 40, 110, 255}
	red   = color.NRGBA{230, 40, 40, 255}
	clear = color.NRGBA{255, 0, 0, 0}
)

func paint(size int, at func(x, y int) color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			img.SetNRGBA(x, y, at(x, y))
		}
	}
	return img
}

func hueOf(c color.NRGBA) float64 {
	return rgbToOklab(float64(c.R), float64(c.G), float64(c.B)).lch().H
}

func sameHue(a, b float64) bool {
	d := math.Mod(math.Abs(a-b), 360)
	return min(d, 360-d) < 10
}

func TestExtractColors(t *testing.T) {
	grey := func(v uint8) color.NRGBA { return color.NRGBA{v, v, v, 255} }
	for _, tc := range []struct {
		name        string
		size        int
		at          func(x, y int) color.NRGBA
		main, vivid *color.NRGBA // by hue
	}{
		{"a vivid color of some size", 40, func(x, y int) color.NRGBA {
			if x >= 14 && x < 26 && y >= 14 && y < 26 {
				return red
			}
			return navy
		}, &navy, &red},
		{"a speck is too small to be the vivid color", 40, func(x, y int) color.NRGBA {
			if x == 20 && y == 20 {
				return red
			}
			return navy
		}, &navy, &navy},
		{"a grey cover has no vivid color", 32, func(x, _ int) color.NRGBA {
			if x < 16 {
				return grey(30)
			}
			return grey(200)
		}, nil, nil},
		{"the frame has fewer pixels, but edges count double", 48, func(x, y int) color.NRGBA {
			if x < 6 || y < 6 || x >= 42 || y >= 42 {
				return red
			}
			return navy
		}, &red, &red},
		{"transparent pixels do not count", 8, func(x, _ int) color.NRGBA {
			if x < 4 {
				return clear
			}
			return navy
		}, &navy, &navy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := extractColors(paint(tc.size, tc.at))
			if got == nil {
				t.Fatal("no colors")
			}
			if tc.main == nil {
				if got.Main.C != 0 || got.Main.H != 0 {
					t.Errorf("main %+v, want a grey", got.Main)
				}
			} else if !sameHue(got.Main.H, hueOf(*tc.main)) {
				t.Errorf("main %+v, want hue %v", got.Main, hueOf(*tc.main))
			}
			if tc.vivid == nil {
				if got.Vivid != nil {
					t.Errorf("vivid %+v, want none", *got.Vivid)
				}
			} else if got.Vivid == nil || !sameHue(got.Vivid.H, hueOf(*tc.vivid)) {
				t.Errorf("vivid %+v, want hue %v", got.Vivid, hueOf(*tc.vivid))
			}
		})
	}
}

func TestExtractColorsOfNothing(t *testing.T) {
	if got := extractColors(paint(8, func(int, int) color.NRGBA { return clear })); got != nil {
		t.Errorf("transparent: %+v", got)
	}
	if got := extractColors(image.NewNRGBA(image.Rectangle{})); got != nil {
		t.Errorf("empty: %+v", got)
	}
}

// Two colors with the same weight: the place of a color in the cover does not decide.
func TestExtractColorsBreaksTiesByColor(t *testing.T) {
	halves := func(left, right color.NRGBA) Oklch {
		return extractColors(paint(48, func(x, _ int) color.NRGBA {
			if x < 24 {
				return left
			}
			return right
		})).Main
	}
	if a, b := halves(navy, red), halves(red, navy); a != b || !sameHue(a.H, hueOf(navy)) {
		t.Errorf("main %+v and mirrored %+v, want navy, whose bucket comes first", a, b)
	}
}

func TestExtractColorsGlow(t *testing.T) {
	white := color.NRGBA{255, 255, 255, 255}
	black := color.NRGBA{0, 0, 0, 255}
	got := extractColors(paint(48, func(x, y int) color.NRGBA {
		switch col, row := x/12, y/12; {
		case row == 0 && col == 1:
			return red
		case row == 1 && col == 0:
			return clear
		case row == 3 && col == 3:
			// Half black, half white: the mean is taken in OKLab, not of the bytes.
			if x%2 == 0 {
				return black
			}
			return white
		}
		return navy
	}))
	if len(got.Glow) != 16 {
		t.Fatalf("%d cells", len(got.Glow))
	}
	redCell := rgbToOklab(230, 40, 40).lch()
	navyCell := rgbToOklab(20, 40, 110).lch()
	for i, want := range map[int]Oklch{0: navyCell, 1: redCell, 4: got.Main, 5: navyCell, 15: {L: 0.5}} {
		if got.Glow[i] != want {
			t.Errorf("cell %d: %+v, want %+v", i, got.Glow[i], want)
		}
	}
}

func TestOklchStaysBelow360Degrees(t *testing.T) {
	if got, want := (oklab{0.5, 0.1, -1e-7}).lch(), (Oklch{0.5, 0.1, 0}); got != want {
		t.Errorf("%+v, want %+v", got, want)
	}
}
