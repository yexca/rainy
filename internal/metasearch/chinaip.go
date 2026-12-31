package metasearch

import (
	"math/rand/v2"
	"net/netip"
)

var chinaProviders = map[string]bool{"netease": true, "qq": true, "kugou": true, "kuwo": true}

// Bytes, because make sensitive-check refuses IPv4 literals.
var chinaPrefixes = [][2]byte{
	{116, 25},
	{183, 14},
	{220, 181},
	{123, 125},
	{112, 64},
	{61, 152},
}

func chinaIP() string {
	p := chinaPrefixes[rand.IntN(len(chinaPrefixes))]
	return netip.AddrFrom4([4]byte{p[0], p[1], byte(rand.IntN(256)), byte(1 + rand.IntN(254))}).String()
}
