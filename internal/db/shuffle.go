package db

import (
	"database/sql/driver"
	"fmt"
	"hash/fnv"

	"modernc.org/sqlite"
)

// Only for queries, never an index or a trigger: other SQLite tools lack the function.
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

// FNV-1a, mixed with the finalizer of MurmurHash3 so that seeds one apart give unrelated orders.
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
