package arch

// The roles of an omnipresent package.
const (
	// OmnipresentClient imports far more packages than the mean.
	OmnipresentClient OmnipresentRole = "client"
	// OmnipresentSupplier is imported by far more packages than the mean.
	OmnipresentSupplier OmnipresentRole = "supplier"
	// OmnipresentCentral is both.
	OmnipresentCentral OmnipresentRole = "central"
)

// A package is omnipresent with more distinct importers, or imports, than
// omnipresentFactor times the mean, Bunch's rule (bunch/engine/
// BunchEngine.java), and at least minOmnipresent, arcade-agent's floor, so a
// small graph's main importing two packages is not one (IMPROVEMENTS.md 11.1).
const (
	omnipresentFactor = 3
	minOmnipresent    = 3
)

// OmnipresentRole says which way a package is omnipresent.
type OmnipresentRole string

// Omnipresent is a package used by or using far more packages than the
// mean: one that distorts every cohesion measure, since it sits on most
// boundaries (docs/adr/0021). It is advice: setting it aside is the model's
// choice, so it never gates.
type Omnipresent struct {
	Package string          `json:"package"`
	Role    OmnipresentRole `json:"role"`
	// Importers and Imports count the distinct packages that import it and
	// that it imports.
	Importers int `json:"importers"`
	Imports   int `json:"imports"`
}

// omnipresentOf returns the packages whose distinct importers or imports
// exceed omnipresentFactor times the mean, and number minOmnipresent or
// more, by package. Every edge has one
// source and one target, so both means are the edges over the nodes. Unlike
// Bunch, a package that imports nothing can be a supplier: in Go that is the
// typical util package, the one that distorts cohesion most.
func omnipresentOf(packages *Graph) []Omnipresent {
	out := make([]Omnipresent, 0)
	n, edges := packages.Len(), 0
	importers := make([]int, n)
	for _, arcs := range packages.out {
		edges += len(arcs)
		for _, a := range arcs {
			importers[a.to]++
		}
	}
	// count > factor × edges ÷ n, in integers.
	above := func(count int) bool {
		return count >= minOmnipresent && count*n > omnipresentFactor*edges
	}
	for v, name := range packages.nodes {
		o := Omnipresent{Package: name, Importers: importers[v], Imports: len(packages.out[v])}
		switch supplier, client := above(o.Importers), above(o.Imports); {
		case supplier && client:
			o.Role = OmnipresentCentral
		case supplier:
			o.Role = OmnipresentSupplier
		case client:
			o.Role = OmnipresentClient
		default:
			continue
		}
		out = append(out, o)
	}
	return out
}
