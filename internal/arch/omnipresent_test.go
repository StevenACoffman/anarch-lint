package arch_test

import (
	"cmp"
	"slices"
	"testing"

	"github.com/StevenACoffman/anarch-lint/internal/arch"
)

// A package with more distinct importers than three times the mean is a
// supplier, even one that imports nothing, unlike Bunch's libraries; one
// with more distinct imports is a client; one with both is central; fewer
// than three is never either. The rest, and a graph with no imports, have
// none.
func TestOmnipresent(t *testing.T) {
	t.Parallel()
	program := func(imports ...[2]string) *arch.Program {
		p := &arch.Program{}
		seen := map[string]bool{}
		for _, im := range imports {
			p.Imports = append(p.Imports, arch.Import{From: im[0], To: im[1]})
			seen[im[0]], seen[im[1]] = true, true
		}
		for path := range seen {
			p.Packages = append(p.Packages, arch.Package{Path: path})
		}
		slices.SortFunc(
			p.Packages,
			func(x, y arch.Package) int { return cmp.Compare(x.Path, y.Path) },
		)
		slices.SortFunc(p.Imports, func(x, y arch.Import) int {
			return cmp.Or(cmp.Compare(x.From, y.From), cmp.Compare(x.To, y.To))
		})
		return p
	}
	// star has n leaves around hub: in, the leaves import it; out, it
	// imports them.
	star := func(hub string, in bool, leaves ...string) [][2]string {
		var out [][2]string
		for _, l := range leaves {
			if in {
				out = append(out, [2]string{l, hub})
			} else {
				out = append(out, [2]string{hub, l})
			}
		}
		return out
	}
	leaves := []string{"m/a", "m/b", "m/c", "m/d", "m/e", "m/f", "m/g", "m/h"}
	cases := map[string]struct {
		program *arch.Program
		want    []arch.Omnipresent
	}{
		// 8 edges over 9 packages: a mean under 1, so 3 × it is under 3.
		"supplier": {
			program: program(star("m/util", true, leaves...)...),
			want: []arch.Omnipresent{
				{Package: "m/util", Role: arch.OmnipresentSupplier, Importers: 8},
			},
		},
		"client": {
			program: program(star("m/main", false, leaves...)...),
			want: []arch.Omnipresent{
				{Package: "m/main", Role: arch.OmnipresentClient, Imports: 8},
			},
		},
		"central": {
			program: program(slices.Concat(
				star("m/hub", true, leaves[:5]...), star("m/hub", false, leaves[5:]...),
				star("m/x", true, "m/y"),
			)...),
			want: []arch.Omnipresent{
				{Package: "m/hub", Role: arch.OmnipresentCentral, Importers: 5, Imports: 3},
			},
		},
		// main imports 2 of 5 packages over 3 edges: above 3 × the mean,
		// but below the floor of 3.
		"below the floor": {
			program: program(
				[2]string{"m/main", "m/a"}, [2]string{"m/main", "m/b"}, [2]string{"m/c", "m/d"},
			),
			want: []arch.Omnipresent{},
		},
		"none": {
			program: program([2]string{"m/a", "m/b"}, [2]string{"m/b", "m/c"}),
			want:    []arch.Omnipresent{},
		},
		"no imports": {program: &arch.Program{}, want: []arch.Omnipresent{}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := arch.Analyze(&arch.Input{Program: *tc.program, Model: arch.Model{Version: 1}})
			equals(t, tc.want, r.Communities.Omnipresent)
		})
	}
}
