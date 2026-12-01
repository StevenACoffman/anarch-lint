package arch_test

import (
	"testing"

	"github.com/StevenACoffman/anarch-lint/internal/arch"
)

// Each import the package cut names is paid for by the package graph's
// coupling without it: here the one cut breaks the only cycle, and d's
// reach falls with it. Without a cycle there is nothing to pay for.
func TestCutPayoffs(t *testing.T) {
	t.Parallel()
	program := func(imports ...arch.Import) arch.Program {
		p := arch.Program{Imports: imports}
		for _, path := range []string{"m/a", "m/b", "m/c", "m/d"} {
			p.Packages = append(p.Packages, arch.Package{Path: path})
		}
		return p
	}
	cyclic := program(
		arch.Import{From: "m/a", To: "m/b"}, arch.Import{From: "m/b", To: "m/c"},
		arch.Import{From: "m/c", To: "m/a"}, arch.Import{From: "m/d", To: "m/a"},
	)
	r := arch.Analyze(&arch.Input{Program: cyclic, Model: arch.Model{Version: 1}})
	equals(t, 1, len(r.Coupling.Packages.Cuts))
	cut := r.Coupling.Packages.Cuts[0]
	equals(t, 1, len(r.CutPayoffs))
	got := r.CutPayoffs[0]
	equals(t, [2]string{cut.From, cut.To}, [2]string{got.From, got.To})
	equals(t, 0, got.MaxCycleGroup)
	equals(t, 0.0, got.RelativeCyclicity)
	if got.CCD >= r.Coupling.Packages.CCD ||
		got.PropagationCost >= r.Coupling.Packages.PropagationCost {
		t.Errorf("cutting %s → %s pays nothing: %+v against %+v",
			cut.From, cut.To, got, r.Coupling.Packages)
	}

	acyclic := program(arch.Import{From: "m/a", To: "m/b"}, arch.Import{From: "m/d", To: "m/a"})
	r = arch.Analyze(&arch.Input{Program: acyclic, Model: arch.Model{Version: 1}})
	equals(t, []arch.CutPayoff{}, r.CutPayoffs)
}

// What a cut pays is the coupling of the graph without it, whichever cut it
// is.
func TestCutPayoffIsTheCouplingWithoutTheCut(t *testing.T) {
	t.Parallel()
	edges := []arch.Edge{
		{From: "a", To: "b", Weight: 1},
		{From: "b", To: "a", Weight: 3},
		{From: "b", To: "c", Weight: 1},
		{From: "c", To: "b", Weight: 1},
		{From: "d", To: "a", Weight: 1},
	}
	g := arch.NewGraph(nil, edges)
	c := arch.CouplingOf(g)
	payoffs := arch.CutPayoffsOf(g, c.Cuts)
	equals(t, len(c.Cuts), len(payoffs))
	for i, cut := range c.Cuts {
		var rest []arch.Edge
		for _, e := range edges {
			if e.From != cut.From || e.To != cut.To {
				rest = append(rest, e)
			}
		}
		without := arch.CouplingOf(arch.NewGraph(g.Nodes(), rest))
		equals(t, arch.CutPayoff{
			From: cut.From, To: cut.To, CCD: without.CCD, PropagationCost: without.PropagationCost,
			RelativeCyclicity: without.RelativeCyclicity, MaxCycleGroup: without.MaxCycleGroup,
		}, payoffs[i])
	}
}
