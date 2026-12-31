package artwork

import (
	"cmp"
	"context"
	"encoding/json"
	"image"
	"math"
	"slices"

	"golang.org/x/image/draw"
)

const (
	// The colors are those of the cover as clients show it: a thumbnail, with transparency on white.
	colorsCoverSize = 64
	colorsSide      = 48
	glowSide        = 4

	mergeDistance  = 0.09
	minVividShare  = 0.02
	minVividChroma = 0.05
)

type Oklch struct {
	L float64 `json:"l"`
	C float64 `json:"c"`
	H float64 `json:"h"`
}

type Colors struct {
	Main  Oklch   `json:"main"`
	Vivid *Oklch  `json:"vivid"`
	Glow  []Oklch `json:"glow"`
}

func (s *Service) Colors(ctx context.Context, coverArtID string) (*Image, error) {
	colors, err := s.serve(ctx, coverArtID, func(srcs []*source) (*Image, error) {
		return s.cached(srcs, "colors;v1", func() ([]byte, error) {
			cover, err := s.thumbnail(srcs, colorsCoverSize)
			if err != nil {
				return nil, err
			}
			img, _, err := decode(cover.Data)
			if err != nil {
				return nil, err
			}
			return json.Marshal(extractColors(sample(img)))
		})
	})
	if err != nil {
		return nil, err
	}
	return &Image{Data: colors.Data, ContentType: "application/json; charset=utf-8", ModTime: colors.ModTime}, nil
}

func sample(img image.Image) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, colorsSide, colorsSide))
	draw.BiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
	return dst
}

// patch is a weighted mean of colors.
type patch struct {
	weight float64
	oklab
}

func (p *patch) add(c oklab, weight float64) {
	sum := p.weight + weight
	p.l = (p.l*p.weight + c.l*weight) / sum
	p.a = (p.a*p.weight + c.a*weight) / sum
	p.b = (p.b*p.weight + c.b*weight) / sum
	p.weight = sum
}

func extractColors(img *image.NRGBA) *Colors {
	width, height := img.Rect.Dx(), img.Rect.Dy()
	edge := max(1, (min(width, height)+4)/8)

	type bucket struct{ weight, r, g, b int }
	buckets := make([]bucket, 1<<12)
	var cells [glowSide * glowSide]patch
	total := 0
	for y := range height {
		for x := range width {
			i := y*img.Stride + x*4
			if img.Pix[i+3] < 128 {
				continue
			}
			r, g, b := int(img.Pix[i]), int(img.Pix[i+1]), int(img.Pix[i+2])
			weight := 1
			if x < edge || y < edge || x >= width-edge || y >= height-edge {
				weight = 2
			}
			at := &buckets[r>>4<<8|g>>4<<4|b>>4]
			at.weight += weight
			at.r += r * weight
			at.g += g * weight
			at.b += b * weight
			total += weight
			cells[y*glowSide/height*glowSide+x*glowSide/width].add(rgbToOklab(float64(r), float64(g), float64(b)), 1)
		}
	}
	if total == 0 {
		return nil
	}

	// Stable, so that the key decides between equal weights.
	slices.SortStableFunc(buckets, func(a, b bucket) int { return cmp.Compare(b.weight, a.weight) })
	var clusters []patch
	for _, b := range buckets {
		if b.weight == 0 {
			break
		}
		weight := float64(b.weight)
		color := rgbToOklab(float64(b.r)/weight, float64(b.g)/weight, float64(b.b)/weight)
		near := slices.IndexFunc(clusters, func(c patch) bool { return c.distance(color) < mergeDistance })
		if near >= 0 {
			clusters[near].add(color, weight)
		} else {
			clusters = append(clusters, patch{weight, color})
		}
	}
	slices.SortStableFunc(clusters, func(a, b patch) int { return cmp.Compare(b.weight, a.weight) })

	main := clusters[0].oklab
	colors := &Colors{Main: main.lch(), Glow: make([]Oklch, len(cells))}
	best := 0.0
	for _, c := range clusters {
		share, chroma := c.weight/float64(total), c.chroma()
		if share < minVividShare || chroma < minVividChroma {
			continue
		}
		if score := chroma * chroma * math.Sqrt(share) * (1 + 4*c.distance(main)); score > best {
			best = score
			vivid := c.lch()
			colors.Vivid = &vivid
		}
	}
	for i, cell := range cells {
		if cell.weight == 0 {
			colors.Glow[i] = colors.Main
		} else {
			colors.Glow[i] = cell.lch()
		}
	}
	return colors
}

type oklab struct{ l, a, b float64 }

func rgbToOklab(r, g, b float64) oklab {
	r, g, b = toLinear(r/255), toLinear(g/255), toLinear(b/255)
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return oklab{
		0.2104542553*l + 0.793617785*m - 0.0040720468*s,
		1.9779984951*l - 2.428592205*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.808675766*s,
	}
}

func toLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func (c oklab) chroma() float64 { return math.Hypot(c.a, c.b) }

func (c oklab) distance(o oklab) float64 {
	return math.Hypot(c.l-o.l, math.Hypot(c.a-o.a, c.b-o.b))
}

func (c oklab) lch() Oklch {
	lch := Oklch{L: round(c.l, 4), C: round(c.chroma(), 4)}
	if lch.C == 0 {
		return lch // the hue of a grey is noise
	}
	hue := math.Atan2(c.b, c.a) * 180 / math.Pi
	if hue < 0 {
		hue += 360
	}
	lch.H = math.Mod(round(hue, 2), 360)
	return lch
}

func round(v float64, digits int) float64 {
	scale := math.Pow10(digits)
	return math.Round(v*scale) / scale
}
