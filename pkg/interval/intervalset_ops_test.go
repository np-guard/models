/*
Copyright 2023- IBM Inc. All Rights Reserved.

SPDX-License-Identifier: Apache-2.0
*/

package interval_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/np-guard/models/pkg/interval"
)

// opsPoints is a sample of numbers, some of which are adjacent, that includes the bounds of int64.
var opsPoints = []int64{math.MinInt64, math.MinInt64 + 1, -1, 0, 1, 3, math.MaxInt64 - 1, math.MaxInt64}

// opsIntervals returns the expected canonical intervals of the subset of opsPoints given by mask.
func opsIntervals(mask int) []interval.Interval {
	res := []interval.Interval{}
	for i, x := range opsPoints {
		if mask&(1<<i) == 0 {
			continue
		}
		if i > 0 && mask&(1<<(i-1)) != 0 && opsPoints[i-1] == x-1 {
			res[len(res)-1] = interval.New(res[len(res)-1].Start(), x)
		} else {
			res = append(res, interval.New(x, x))
		}
	}
	return res
}

// TestCanonicalSetOperations compares the operations on all pairs of subsets of opsPoints to operations on bit masks.
func TestCanonicalSetOperations(t *testing.T) {
	sets := make([]*interval.CanonicalSet, 1<<len(opsPoints))
	for mask := range sets {
		up, down := interval.NewCanonicalSet(), interval.NewCanonicalSet()
		for i := range opsPoints {
			if mask&(1<<i) != 0 {
				up.AddInterval(interval.New(opsPoints[i], opsPoints[i]))
			}
			if j := len(opsPoints) - 1 - i; mask&(1<<j) != 0 {
				down.AddInterval(interval.New(opsPoints[j], opsPoints[j]))
			}
		}
		require.Equal(t, opsIntervals(mask), up.Intervals())
		require.Equal(t, opsIntervals(mask), down.Intervals())
		sets[mask] = up
	}
	check := func(op string, a, b, want int, got *interval.CanonicalSet) {
		if !got.Equal(sets[want]) {
			t.Fatalf("%s(%v; %v) = %v, want %v", op, sets[a], sets[b], got, sets[want])
		}
	}
	for a, x := range sets {
		for b, y := range sets {
			check("union", a, b, a|b, x.Union(y))
			check("intersect", a, b, a&b, x.Intersect(y))
			check("subtract", a, b, a&^b, x.Subtract(y))
			if x.Overlap(y) != (a&b != 0) || x.IsSubset(y) != (a&^b == 0) {
				t.Fatalf("incorrect overlap or inclusion for %v and %v", x, y)
			}
		}
	}
	for mask, s := range sets {
		require.Equal(t, opsIntervals(mask), s.Intervals(), "operand was modified")
	}
}

// TestCanonicalSetOperationsLong covers intervals that span several intervals of the other operand.
func TestCanonicalSetOperationsLong(t *testing.T) {
	const n = 7
	fromMask := func(mask int) *interval.CanonicalSet {
		res := interval.NewCanonicalSet()
		for i := int64(0); i < n; i++ {
			if mask&(1<<i) != 0 {
				res.AddInterval(interval.New(i, i))
			}
		}
		return res
	}
	for a := 0; a < 1<<n; a++ {
		for b := 0; b < 1<<n; b++ {
			x, y := fromMask(a), fromMask(b)
			if !x.Union(y).Equal(fromMask(a|b)) || !x.Intersect(y).Equal(fromMask(a&b)) ||
				!x.Subtract(y).Equal(fromMask(a&^b)) || x.Overlap(y) != (a&b != 0) {
				t.Fatalf("incorrect operation on %v and %v", x, y)
			}
		}
	}
}

// BenchmarkCanonicalSet measures operations on interleaved disjoint sets.
func BenchmarkCanonicalSet(b *testing.B) {
	for _, n := range []int64{1, 4, 64, 1024} {
		x, y := interval.NewCanonicalSet(), interval.NewCanonicalSet()
		for i := int64(0); i < n; i++ {
			x.AddInterval(interval.New(4*i, 4*i))
			y.AddInterval(interval.New(4*i+2, 4*i+2))
		}
		for name, op := range map[string]func(){
			"union":     func() { x.Union(y) },
			"intersect": func() { x.Intersect(y) },
			"subtract":  func() { x.Subtract(y) },
			"overlap":   func() { x.Overlap(y) },
		} {
			b.Run(fmt.Sprintf("%s-%d", name, n), func(b *testing.B) {
				for b.Loop() {
					op()
				}
			})
		}
	}
}
