package db

import (
	"database/sql/driver"
	"fmt"
	"hash/fnv"

	"modernc.org/sqlite"
)

// ShuffleFunc is the SQL function <ShuffleFunc>(id, seed): a pseudo-random integer that
// depends only on the text id and the integer seed. Sorting by it shuffles rows in an order
// that stays the same across queries, connections and restarts, which ORDER BY RANDOM() does
// not. Use it in queries only, never in an index or a trigger: other SQLite tools lack it.
const ShuffleFunc = "rainy_shuffle"

func init() {
	sqlite.MustRegisterDeterministicScalarFunction(ShuffleFunc, 2, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		id, okID := args[0].(string)
		seed, okSeed := args[1].(int64)
		if !okID || !okSeed {
			return nil, fmt.Errorf("%s: want (text, integer)", ShuffleFunc)
		}
		return shuffleKey(id, seed), nil
	})
}

// shuffleKey hashes id with FNV-1a and mixes the seed in with the finalizer of MurmurHash3,
// so that seeds one apart give unrelated orders.
func shuffleKey(id string, seed int64) int64 {
	f := fnv.New64a()
	_, _ = f.Write([]byte(id))
	return int64(mix64(f.Sum64() ^ mix64(uint64(seed)+0x9e3779b97f4a7c15)))
}

func mix64(h uint64) uint64 {
	h ^= h >> 33
	h *= 0xff51afd7ed558ccd
	h ^= h >> 33
	h *= 0xc4ceb9fe1a85ec53
	h ^= h >> 33
	return h
}
