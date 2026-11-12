// Package fieldrefs reads fields without naming them, for the loader's
// field-reference test.
package fieldrefs

// key is a map key: a lookup reads both fields.
type key struct{ a, b string }

// pair is compared by value, which reads its fields and inner's.
type pair struct {
	x  int
	in inner
}

type inner struct{ y int }

// box is only compared by pointer, which reads no field.
type box struct{ v int }

// Index looks a pair of names up.
func Index(m map[key]int, a, b string) int { return m[key{a: a, b: b}] }

// Equal compares two pairs.
func Equal(p, q pair) bool { return p == q }

// Set writes a box.
func Set(b *box) { b.v = 1 }

// Same compares two boxes by identity.
func Same(b, c *box) bool { return b == c }
