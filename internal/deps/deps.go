// Package deps keeps pinned modules in go.mod: docs/architecture/contract.md §2.
package deps

import (
	_ "go.senan.xyz/taglib"
	_ "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	_ "golang.org/x/sync/errgroup"
	_ "golang.org/x/sync/singleflight"
	_ "golang.org/x/text/encoding"
	_ "golang.org/x/text/encoding/japanese"
	_ "golang.org/x/text/encoding/simplifiedchinese"
	_ "golang.org/x/text/encoding/traditionalchinese"
	_ "golang.org/x/text/encoding/unicode"
	_ "golang.org/x/text/transform"
	_ "golang.org/x/text/unicode/norm"
)
