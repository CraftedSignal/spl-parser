//go:build race

package spl

import (
	"testing"
	"time"
)

// The long parser stress query is intentionally expensive under -race. Give
// only its focused test additional per-call headroom; production defaults and
// non-race test behavior remain unchanged.
func allowRaceParseTime(t *testing.T) {
	t.Helper()
	old := MaxParseTime
	MaxParseTime = 10 * time.Second
	t.Cleanup(func() { MaxParseTime = old })
}
