package cmd

import (
	"cmp"
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// compareNumbers refines ties where float64 cannot distinguish adjacent integers.
func compareNumbers(x, y string, a, b float64) int {
	if a == b && math.Abs(a) >= 1<<53 && x != y {
		return compareLargeNumbers(x, y)
	}
	return cmp.Compare(a, b)
}

// Most collisions are adjacent integer IDs. Compare their magnitudes
// without allocating, including unsigned IDs beyond the signed range.
func compareLargeNumbers(x, y string) int {
	a, errA := strconv.ParseUint(strings.TrimLeft(x, "+-"), 10, 64)
	b, errB := strconv.ParseUint(strings.TrimLeft(y, "+-"), 10, 64)
	if errA == nil && errB == nil {
		if x[0] == '-' {
			return cmp.Compare(b, a)
		}
		return cmp.Compare(a, b)
	}

	return exactNumber(x).Cmp(exactNumber(y))
}

// Rat treats unprefixed integers with leading zeros as octal.
// parseNumber has already validated the literal and its separators.
func exactNumber(s string) *big.Rat {
	s = strings.ReplaceAll(s, ",", "")
	if !strings.ContainsAny(s, ".eExXbBoO") {
		s += ".0"
	}
	n, ok := new(big.Rat).SetString(s)
	if !ok {
		checkError(fmt.Errorf("cannot represent numeric value %q exactly", s))
	}
	return n
}
