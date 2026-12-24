/*
Copyright 2023- IBM Inc. All Rights Reserved.

SPDX-License-Identifier: Apache-2.0
*/

package ds_test

import (
	"fmt"
	"math/bits"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/np-guard/models/pkg/ds"
	"github.com/np-guard/models/pkg/interval"
)

type lawSet = *interval.CanonicalSet
type lawPair = ds.Product[lawSet, lawSet]
type lawTriple = ds.TripleSet[lawSet, lawSet, lawSet]

func lawPoint(x int64) lawSet { return interval.New(x, x).ToSet() }

func TestRelationEmptyFactor(t *testing.T) {
	empty := interval.New(2, 1).ToSet()
	if !empty.IsEmpty() || !empty.Equal(interval.NewCanonicalSet()) {
		t.Errorf("empty span converted to set with Size=%d, IsEmpty=%t, NumIntervals=%d", empty.Size(), empty.IsEmpty(), empty.NumIntervals())
	}
	if p := ds.CartesianPairLeft(empty, lawPoint(1)); !p.IsEmpty() {
		t.Errorf("empty factor produced %d block(s), Size=%d", p.NumPartitions(), p.Size())
	}
}

func TestRelationLayoutHash(t *testing.T) {
	a := lawPoint(1).Union(lawPoint(3))
	b, c := lawPoint(1), lawPoint(1)
	var left lawTriple = ds.CartesianLeftTriple(a, b, c)
	var right lawTriple = ds.CartesianRightTriple(a, b, c)
	if !left.Equal(right) || !right.Equal(left) {
		t.Fatal("equal triples compare unequal")
	}
	if left.Hash() != right.Hash() {
		t.Errorf("equal triples have different hashes: left=%d, right=%d", left.Hash(), right.Hash())
	}
	if !ds.NewHashSet[lawTriple](left).Contains(right) {
		t.Error("hash set cannot find an equal triple in a different layout")
	}
}

// TestRelationHashIsAdditive checks that the hash is a function of the relation only, and does not
// depend on the orientation or on how the relation is split into disjoint parts.
func TestRelationHashIsAdditive(t *testing.T) {
	var p, q lawPair = ds.NewProductLeft[lawSet, lawSet](), ds.NewProductLeft[lawSet, lawSet]()
	if p.Hash() != 0 {
		t.Errorf("empty product has hash %d", p.Hash())
	}
	for i := int64(0); i < lawN; i++ {
		p = p.Union(ds.CartesianPairLeft(lawPoint(i), interval.New(i, 2*i).ToSet()))
		q = q.Union(ds.CartesianPairLeft(lawPoint(i), interval.New(2*i+1, 3*i+1).ToSet()))
	}
	if p.Union(q).Hash() != p.Hash()+q.Hash() {
		t.Error("hash is not additive")
	}
	if p.Hash() != p.Swap().Hash() {
		t.Error("hash depends on orientation")
	}
}

func TestRelationPartitionSnapshot(t *testing.T) {
	p := ds.CartesianPairLeft(lawPoint(1), lawPoint(1))
	old := p.Copy()
	block := p.Partitions()[0]
	block.Left.AddInterval(interval.New(3, 3))
	block.Right.AddInterval(interval.New(3, 3))
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("Equal panicked after editing the returned partition: %v", r)
		}
	}()
	if p.Size() != old.Size() {
		t.Errorf("editing the returned partition changed product size from %d to %d", old.Size(), p.Size())
	}
	if !p.Equal(old) || !old.Equal(p) {
		t.Error("editing the returned partition changed the product")
	}
}

// TestRelationCardinalityOverflow checks that a count that does not fit in an int is rejected, not wrapped.
func TestRelationCardinalityOverflow(t *testing.T) {
	if bits.UintSize != 64 {
		t.Skip("example assumes 64-bit int")
	}
	ips := interval.New(0, 1<<32-1).ToSet()
	half := interval.New(0, 1<<31-1).ToSet()
	quarter := ds.CartesianPairLeft(half, half) // 2^62 pairs
	if int64(quarter.Size()) != 1<<62 {
		t.Errorf("wrong size: %d", quarter.Size())
	}
	require.Panics(t, func() { ds.CartesianPairLeft(ips, ips).Size() })
	require.Panics(t, func() { ds.NewDisjoint[lawPair, lawPair](quarter, quarter).Size() })
}

const lawN = 3

// lawBits returns s as a bit mask, checking that its elements are in [0, lawN).
func lawBits(t *testing.T, s lawSet) int {
	t.Helper()
	res := 0
	for _, x := range s.Elements() {
		if x < 0 || x >= lawN {
			t.Fatalf("unexpected coordinate %d", x)
		}
		res |= 1 << x
	}
	return res
}

// checkLawPair checks that p denotes the bit matrix want, and that it is in normal form:
// left labels are pairwise disjoint, and right labels are distinct (though they may overlap).
func checkLawPair(t *testing.T, p lawPair, want int, op string, a, b int) {
	t.Helper()
	var seenLeft, seenRows, got int
	for _, block := range p.Partitions() {
		xs, ys := lawBits(t, block.Left), lawBits(t, block.Right)
		if xs == 0 || ys == 0 || xs&seenLeft != 0 || seenRows&(1<<ys) != 0 {
			t.Fatalf("%s(%09b,%09b) violates the normal form: %v", op, a, b, p)
		}
		seenLeft |= xs
		seenRows |= 1 << ys
		for i := 0; i < lawN; i++ {
			if xs&(1<<i) != 0 {
				got |= ys << (i * lawN)
			}
		}
	}
	if got != want || p.Size() != bits.OnesCount(uint(want)) || p.IsEmpty() != (want == 0) {
		t.Fatalf("%s(%09b,%09b) got %09b, size %d, empty %t, want %09b", op, a, b, got, p.Size(), p.IsEmpty(), want)
	}
}

// TestRelationExhaustive3x3 compares every pair of 3x3 relations to a bit matrix. Use -short to skip it.
func TestRelationExhaustive3x3(t *testing.T) {
	if testing.Short() {
		t.Skip("exhaustive 3x3 relation algebra")
	}
	rel := make([]lawPair, 1<<(lawN*lawN))
	for a := range rel {
		var p lawPair = ds.NewProductLeft[lawSet, lawSet]()
		transpose := 0
		for i := 0; i < lawN; i++ {
			for j := 0; j < lawN; j++ {
				if a&(1<<(i*lawN+j)) != 0 {
					p = p.Union(ds.CartesianPairLeft(lawPoint(int64(i)), lawPoint(int64(j))))
					transpose |= 1 << (j*lawN + i)
				}
			}
		}
		checkLawPair(t, p, a, "build", a, 0)
		checkLawPair(t, p.Swap(), transpose, "swap", a, 0)
		rel[a] = p
	}
	const shards = 8
	for shard := 0; shard < shards; shard++ {
		t.Run(fmt.Sprintf("shard-%d", shard), func(t *testing.T) {
			t.Parallel()
			for a := shard; a < len(rel); a += shards {
				checkLawOperations(t, rel, a)
			}
		})
	}
}

// checkLawOperations checks the operations on rel[a] and each element of rel, where rel[i] denotes the bit matrix i.
func checkLawOperations(t *testing.T, rel []lawPair, a int) {
	t.Helper()
	p := rel[a]
	for b, q := range rel {
		checkLawPair(t, p.Union(q), a|b, "union", a, b)
		checkLawPair(t, p.Intersect(q), a&b, "intersect", a, b)
		checkLawPair(t, p.Subtract(q), a&^b, "subtract", a, b)
		if p.IsSubset(q) != (a&^b == 0) || p.Equal(q) != (a == b) {
			t.Fatalf("incorrect inclusion or equality for %09b and %09b", a, b)
		}
	}
}

// The right intervals form a sliding window. After transposition their
// fibers contain distinct even numbers, each requiring a separate interval.
func TestRelationSwapGrowth(t *testing.T) {
	for _, k := range []int64{3, 8, 16, 32, 64} {
		var r lawPair = ds.NewProductLeft[lawSet, lawSet]()
		for i := int64(1); i <= k; i++ {
			r = r.Union(ds.CartesianPairLeft(lawPoint(2*i), interval.New(i, i+k-1).ToSet()))
		}
		s := r.Swap()
		ct := 0
		for _, b := range s.Partitions() {
			ct += b.Right.NumIntervals()
		}
		t.Logf("k=%d pre=%d post=%d postRightIntervals=%d", k, r.NumPartitions(), s.NumPartitions(), ct)
		if int64(ct) != k*k || int64(s.NumPartitions()) != 2*k-1 {
			t.Fatal(k)
		}
	}
}
