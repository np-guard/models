/*
Copyright 2023- IBM Inc. All Rights Reserved.

SPDX-License-Identifier: Apache-2.0
*/

package interval

import (
	"log"
	"math"
	"slices"
	"sort"
)

// CanonicalSet is a set of int64 integers, implemented using an ordered slice of non-overlapping, non-touching interval
type CanonicalSet struct {
	intervalSet []Interval
}

func NewCanonicalSet() *CanonicalSet {
	return &CanonicalSet{
		intervalSet: []Interval{},
	}
}

// prefixHash is a bijective mix of the bits of x (the finalizer of SplitMix64).
func prefixHash(x uint64) uint64 {
	const (
		shift1, shift2, shift3 = 30, 27, 31
		factor1, factor2       = 0xbf58476d1ce4e5b9, 0x94d049bb133111eb
	)
	x = (x ^ (x >> shift1)) * factor1
	x = (x ^ (x >> shift2)) * factor2
	return x ^ (x >> shift3)
}

// Hash returns the hash value of the CanonicalSet.
// It is the sum of prefixHash(x+1)-prefixHash(x) over all elements x, which telescopes on each interval.
// It is therefore additive over disjoint unions.
func (c *CanonicalSet) Hash() int {
	var res uint64
	for _, i := range c.intervalSet {
		res += prefixHash(uint64(i.end)+1) - prefixHash(uint64(i.start)) //nolint:gosec // wraparound is intended
	}
	return int(res)
}

func (c *CanonicalSet) Intervals() []Interval {
	return slices.Clone(c.intervalSet)
}

func (c *CanonicalSet) NumIntervals() int {
	return len(c.intervalSet)
}

func (c *CanonicalSet) Min() int64 {
	if len(c.intervalSet) == 0 {
		log.Panic("cannot take min from empty interval set")
	}
	return c.intervalSet[0].Start()
}

func (c *CanonicalSet) Max() int64 {
	if len(c.intervalSet) == 0 {
		log.Panic("cannot take max from empty interval set")
	}
	return c.intervalSet[c.NumIntervals()-1].End()
}

// IsEmpty returns true if the CanonicalSet is empty
func (c *CanonicalSet) IsEmpty() bool {
	return len(c.intervalSet) == 0
}

// CalculateSize returns the number of elements in the set. It panics if the number exceeds int64.
func (c *CanonicalSet) CalculateSize() int64 {
	var res int64 = 0
	for _, r := range c.intervalSet {
		size := r.Size()
		if res > math.MaxInt64-size {
			log.Panic("size of CanonicalSet exceeds int64")
		}
		res += size
	}
	return res
}

// Size returns the number of elements in the set. It panics if the number exceeds int.
func (c *CanonicalSet) Size() int {
	res := c.CalculateSize()
	if res > math.MaxInt {
		log.Panic("size of CanonicalSet exceeds int")
	}
	return int(res)
}

// Equal returns true if the CanonicalSet equals the input CanonicalSet
func (c *CanonicalSet) Equal(other *CanonicalSet) bool {
	if c == other {
		return true
	}
	if len(c.intervalSet) != len(other.intervalSet) {
		return false
	}
	for index := range c.intervalSet {
		if !(c.intervalSet[index].Equal(other.intervalSet[index])) {
			return false
		}
	}
	return true
}

// AddInterval adds a new interval range to the set
func (c *CanonicalSet) AddInterval(v Interval) {
	if v.IsEmpty() {
		return
	}
	set := c.intervalSet
	left := sort.Search(len(set), func(i int) bool {
		return set[i].End() >= v.Start()-1
	})
	if left < len(set) && set[left].Start() <= v.End() {
		v = New(min(v.Start(), set[left].Start()), v.End())
	}
	right := sort.Search(len(set), func(j int) bool {
		return set[j].Start() > v.End()+1
	})
	if right > 0 && set[right-1].End() >= v.Start() {
		v = New(v.Start(), max(v.End(), set[right-1].End()))
	}
	c.intervalSet = slices.Replace(c.intervalSet, left, right, v)
}

// AddHole updates the current CanonicalSet object by removing the input Interval from the set
func (c *CanonicalSet) AddHole(hole Interval) {
	if hole.IsEmpty() {
		return
	}
	var newIntervalSet []Interval
	for _, interval := range c.intervalSet {
		newIntervalSet = append(newIntervalSet, interval.SubtractSplit(hole)...)
	}
	c.intervalSet = newIntervalSet
}

// Union returns the union of the two sets
func (c *CanonicalSet) Union(other *CanonicalSet) *CanonicalSet {
	res := c.Copy()
	if c == other {
		return res
	}
	for _, v := range other.intervalSet {
		res.AddInterval(v)
	}
	return res
}

// Copy returns a new copy of the CanonicalSet object
func (c *CanonicalSet) Copy() *CanonicalSet {
	return &CanonicalSet{intervalSet: slices.Clone(c.intervalSet)}
}

func (c *CanonicalSet) Contains(n int64) bool {
	return New(n, n).ToSet().IsSubset(c)
}

// IsSubset returns true of the current CanonicalSet is contained in the input CanonicalSet
func (c *CanonicalSet) IsSubset(other *CanonicalSet) bool {
	if c == other {
		return true
	}
	larger := other.intervalSet
	for _, target := range c.intervalSet {
		left := sort.Search(len(larger), func(i int) bool {
			return larger[i].End() >= target.End()
		})
		if left == len(larger) || larger[left].Start() > target.Start() {
			return false
		}
		// Optimization
		larger = larger[left:]
	}
	return true
}

// Intersect returns the intersection of the current set with the input set
func (c *CanonicalSet) Intersect(other *CanonicalSet) *CanonicalSet {
	if c == other {
		return c.Copy()
	}
	res := NewCanonicalSet()
	for _, left := range c.intervalSet {
		for _, right := range other.intervalSet {
			res.AddInterval(left.Intersect(right))
		}
	}
	return res
}

// Overlap returns true if current CanonicalSet overlaps with input CanonicalSet
func (c *CanonicalSet) Overlap(other *CanonicalSet) bool {
	if c == other {
		return !c.IsEmpty()
	}
	for _, selfInterval := range c.intervalSet {
		for _, otherInterval := range other.intervalSet {
			if selfInterval.Overlap(otherInterval) {
				return true
			}
		}
	}
	return false
}

// Subtract returns the subtraction result of input CanonicalSet
func (c *CanonicalSet) Subtract(other *CanonicalSet) *CanonicalSet {
	if c == other {
		return NewCanonicalSet()
	}
	res := c.Copy()
	for _, i := range other.intervalSet {
		res.AddHole(i)
	}
	return res
}

func (c *CanonicalSet) IsSingleNumber() bool {
	return len(c.intervalSet) == 1 && c.intervalSet[0].start == c.intervalSet[0].end
}

// Elements returns a slice with all the numbers contained in the set.
// USE WITH CARE. It can easily run out of memory for large sets.
func (c *CanonicalSet) Elements() []int64 {
	// allocate memory up front, to fail early
	res := make([]int64, c.CalculateSize())
	i := 0
	for _, interval := range c.intervalSet {
		for v := interval.Start(); v <= interval.End(); v++ {
			res[i] = v
			i++
		}
	}
	return res
}

// NewSetFromInterval returns the set of all numbers in span. An empty span yields the empty set.
func NewSetFromInterval(span Interval) *CanonicalSet {
	if span.IsEmpty() {
		return NewCanonicalSet()
	}
	return &CanonicalSet{intervalSet: []Interval{span}}
}

// String returns a string representation of the current CanonicalSet object
func (c *CanonicalSet) String() string {
	if c.IsEmpty() {
		return "Empty"
	}
	res := ""
	for _, interval := range c.intervalSet {
		res += interval.ShortString() + ","
	}
	return res[:len(res)-1]
}
