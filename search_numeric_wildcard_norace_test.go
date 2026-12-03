//go:build !race

package spl

import "testing"

func allowRaceParseTime(t *testing.T) { t.Helper() }
