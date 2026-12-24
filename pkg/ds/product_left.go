/*
Copyright 2023- IBM Inc. All Rights Reserved.

SPDX-License-Identifier: Apache-2.0
*/

package ds

import (
	"log"
	"math"
	"sort"
	"strings"
)

// ProductLeft is a cartesian product of two sets
// The implementation represents the sets succinctly, merging keys with equivalent values to a single key,
// so the mapping is injective (one-to-one).
type ProductLeft[K Set[K], V Set[V]] struct {
	m *HashMap[K, V]
}

// NewProductLeft with parameters [K, V] creates an empty Product[K, V] object,
// implemented using K sets are keys and V sets as values.
func NewProductLeft[K Set[K], V Set[V]]() *ProductLeft[K, V] {
	return &ProductLeft[K, V]{m: NewHashMap[K, V]()}
}

// CartesianPairLeft returns a new Product object holding the cartesian product of the input sets k x v.
// If either k or v is empty, the result is an empty Product object.
func CartesianPairLeft[K Set[K], V Set[V]](k K, v V) *ProductLeft[K, V] {
	m := NewProductLeft[K, V]()
	if !k.IsEmpty() && !v.IsEmpty() {
		m.m.Insert(k, v)
	}
	return m
}

// Left returns the projection Product[K, V] on the set K.
func (m *ProductLeft[K, V]) Left(empty K) K {
	res := empty.Copy()
	for _, p := range m.m.Pairs() {
		res = res.Union(p.Left)
	}
	return res
}

// Right returns the projection Product[K, V] on the set V.
func (m *ProductLeft[K, V]) Right(empty V) V {
	res := empty.Copy()
	for _, p := range m.m.Pairs() {
		res = res.Union(p.Right)
	}
	return res
}

func asLeftProduct[K Set[K], V Set[V]](m Product[K, V]) *ProductLeft[K, V] {
	p, ok := m.(*ProductLeft[K, V])
	if ok {
		return p
	}
	res := NewProductLeft[K, V]()
	for _, pair := range m.Partitions() {
		res.m.Insert(pair.Left, pair.Right)
	}
	res.canonicalize()
	return res
}

// Equal returns true if this and other are equivalent Product object.
func (m *ProductLeft[K, V]) Equal(other Product[K, V]) bool {
	return m.m.Equal(asLeftProduct(other).m)
}

// Copy returns a deep copy of the Product object.
func (m *ProductLeft[K, V]) Copy() Product[K, V] {
	return &ProductLeft[K, V]{m: m.m.Copy()}
}

// Hash returns the hash value of the Product object.
// Since the hash of a set is additive, distributivity makes this sum independent of the choice of partitions,
// and associativity makes it independent of the nesting of products.
func (m *ProductLeft[K, V]) Hash() int {
	res := 0
	for _, p := range m.m.Pairs() {
		res += p.Left.Hash() * p.Right.Hash()
	}
	return res
}

// IsEmpty returns true if the Product object is empty.
func (m *ProductLeft[K, V]) IsEmpty() bool {
	return m.m.IsEmpty()
}

const sizeOverflow = "size of set exceeds int"

// addSizes returns a + b for non-negative a and b. It panics on overflow.
func addSizes(a, b int) int {
	if a > math.MaxInt-b {
		log.Panic(sizeOverflow)
	}
	return a + b
}

// mulSizes returns a * b for non-negative a and b. It panics on overflow.
func mulSizes(a, b int) int {
	if b != 0 && a > math.MaxInt/b {
		log.Panic(sizeOverflow)
	}
	return a * b
}

// Size returns the number of unique pairs in the Product object. It panics if the number exceeds int.
func (m *ProductLeft[K, V]) Size() int {
	res := 0
	for _, p := range m.m.Pairs() {
		res = addSizes(res, mulSizes(p.Left.Size(), p.Right.Size()))
	}
	return res
}

// IsSubset returns true if m is a subset of other.
func (m *ProductLeft[K, V]) IsSubset(other Product[K, V]) bool {
	subsetCount := 0
	for _, pair := range m.m.Pairs() {
		LeftoverKey := pair.Left.Copy()
		for _, otherPair := range partitionsOf(other) {
			commonKey := otherPair.Left.Intersect(LeftoverKey)
			if commonKey.IsEmpty() {
				continue
			}
			if !pair.Right.IsSubset(otherPair.Right) {
				return false
			}
			LeftoverKey = LeftoverKey.Subtract(commonKey)
			if LeftoverKey.IsEmpty() {
				subsetCount += 1
				break
			}
		}
	}
	return subsetCount == m.m.Size()
}

// Union returns a new Product object that results from union of m with other.
func (m *ProductLeft[K, V]) Union(other Product[K, V]) Product[K, V] {
	if m == other {
		return m.Copy()
	}
	if m.IsEmpty() {
		return other.Copy()
	}
	if other.IsEmpty() {
		return m.Copy()
	}
	remainingFromSelf := NewHashMap[K, K]()
	for _, k := range m.m.Keys() {
		remainingFromSelf.Insert(k, k)
	}
	res := NewProductLeft[K, V]()
	for _, otherPair := range partitionsOf(other) {
		LeftoverKey := otherPair.Left // copy will happen upon insertion
		for _, selfPair := range m.m.Pairs() {
			commonElem := otherPair.Left.Intersect(selfPair.Left)
			if commonElem.IsEmpty() {
				continue
			}
			if v, ok := remainingFromSelf.At(selfPair.Left); ok {
				remainingFromSelf.Insert(selfPair.Left, v.Subtract(commonElem))
			}
			LeftoverKey = LeftoverKey.Subtract(commonElem)
			newSubElem := otherPair.Right.Union(selfPair.Right)
			res.m.Insert(commonElem, newSubElem)
		}
		if !LeftoverKey.IsEmpty() {
			res.m.Insert(LeftoverKey, otherPair.Right)
		}
	}
	for _, pair := range remainingFromSelf.Pairs() {
		if !pair.Right.IsEmpty() {
			if selfValue, ok := m.m.At(pair.Left); ok {
				res.m.Insert(pair.Right, selfValue)
			}
		}
	}
	res.canonicalize()
	return res
}

// Intersect returns a new Product object that results from intersection of m with other.
func (m *ProductLeft[K, V]) Intersect(other Product[K, V]) Product[K, V] {
	if m == other {
		return m.Copy()
	}
	res := NewProductLeft[K, V]()
	for _, pair := range m.m.Pairs() {
		for _, otherPair := range partitionsOf(other) {
			commonELem := pair.Left.Intersect(otherPair.Left)
			if commonELem.IsEmpty() {
				continue
			}
			newSubElem := pair.Right.Intersect(otherPair.Right)
			if !newSubElem.IsEmpty() {
				res.m.Insert(commonELem, newSubElem)
			}
		}
	}
	res.canonicalize()
	return res
}

// Subtract returns a new Product object that results from subtraction other from m.
func (m *ProductLeft[K, V]) Subtract(other Product[K, V]) Product[K, V] {
	if m == other {
		return NewProductLeft[K, V]()
	}
	if other.IsEmpty() {
		return m.Copy()
	}
	res := NewProductLeft[K, V]()
	for _, pair := range m.m.Pairs() {
		LeftoverKey := pair.Left // copy will happen upon insertion
		for _, otherPair := range partitionsOf(other) {
			commonELem := pair.Left.Intersect(otherPair.Left)
			if commonELem.IsEmpty() {
				continue
			}
			LeftoverKey = LeftoverKey.Subtract(commonELem)
			newSubElem := pair.Right.Subtract(otherPair.Right)
			if !newSubElem.IsEmpty() {
				res.m.Insert(commonELem, newSubElem)
			}
		}
		if !LeftoverKey.IsEmpty() {
			res.m.Insert(LeftoverKey, pair.Right)
		}
	}
	res.canonicalize()
	return res
}

// canonicalize unions keys with equivalent values to a single key
func (m *ProductLeft[K, V]) canonicalize() {
	for _, k := range m.m.Keys() {
		if k.IsEmpty() {
			m.m.Delete(k)
		}
	}
	newM := NewHashMap[K, V]()
	for _, p := range InverseMap(m.m).MultiPairs() {
		items := p.Right.Items()
		if len(items) == 0 {
			continue
		}
		newKey := items[0]
		for _, v := range items[1:] {
			newKey = newKey.Union(v)
		}
		newM.Insert(newKey, p.Left)
	}
	m.m = newM
}

// NumPartitions returns the number of unique partitions in the Product object
func (m *ProductLeft[K, V]) NumPartitions() int {
	return len(m.m.Pairs())
}

// Partitions returns a slice of all unique partitions in the Product object.
// The partitions are copies, so modifying them does not affect m.
func (m *ProductLeft[K, V]) Partitions() []Pair[K, V] {
	pairs := m.m.Pairs()
	for i, p := range pairs {
		pairs[i] = Pair[K, V]{Left: p.Left.Copy(), Right: p.Right.Copy()}
	}
	return pairs
}

// partitionsOf returns the partitions of m, avoiding copies if possible.
// The result might share sets with m, so it must not be modified or exposed to users of the package.
func partitionsOf[K Set[K], V Set[V]](m Product[K, V]) []Pair[K, V] {
	if p, ok := m.(*ProductLeft[K, V]); ok {
		return p.m.Pairs()
	}
	return m.Partitions()
}

// Swap returns a new Product object, built from the input Product object,
// with left and right swapped
func (m *ProductLeft[K, V]) Swap() Product[V, K] {
	if m.IsEmpty() {
		return NewProductLeft[V, K]()
	}
	var res Product[V, K] = NewProductLeft[V, K]()
	for _, pair := range m.m.Pairs() {
		res = res.Union(CartesianPairLeft(pair.Right, pair.Left))
	}
	res.(*ProductLeft[V, K]).canonicalize()
	return res
}

func (m *ProductLeft[K, V]) String() string {
	partitions := m.m.Pairs()
	partitionsStrings := make([]string, len(partitions))
	for i, pair := range partitions {
		partitionsStrings[i] = tupleString(pair.Left.String(), pair.Right.String())
	}
	return setString(partitionsStrings)
}

func tupleString(s ...string) string {
	return "(" + strings.Join(s, " x ") + ")"
}

func setString(elementsStr []string) string {
	sort.Strings(elementsStr)
	return "{" + strings.Join(elementsStr, " | ") + "}"
}
