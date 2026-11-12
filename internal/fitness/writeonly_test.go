package fitness_test

import (
	"testing"

	"github.com/StevenACoffman/anarch-lint/internal/arch"
	"github.com/StevenACoffman/anarch-lint/internal/fitness"
)

// A field whose every reference in the build writes it is never read, so it
// is reported; one read anywhere is not, nor an exported field of a type
// with wire names, which an encoder reads, nor an embedded field, read
// through what it promotes, nor a field outside the rule's packages. An
// unexported field of an encoded type is still reported: no encoder reads
// it.
func TestWriteOnlyFields(t *testing.T) {
	t.Parallel()
	// field is the build's references to a field of a type of m/lib.
	field := func(owner, name string, exported bool, reads, writes int) arch.FieldRef {
		return arch.FieldRef{
			Field:    owner + "." + name,
			Owner:    owner,
			Package:  "m/lib",
			Exported: exported,
			Reads:    reads,
			Writes:   writes,
			Site:     arch.Site{File: "lib/lib.go", Line: 1, Package: "m/lib"},
		}
	}
	p := arch.Program{
		Packages: []arch.Package{{Path: "m/lib", Name: "lib"}, {Path: "m/other", Name: "other"}},
		Types: []arch.Type{
			{ID: "m/lib.Conf", Package: "m/lib", Name: "Conf"},
			{ID: "m/lib.Wire", Package: "m/lib", Name: "Wire", WireNames: []string{"json:id"}},
			{ID: "m/lib.Cmd", Package: "m/lib", Name: "Cmd", Embeds: []string{"m/lib.Conf"}},
			{ID: "m/other.T", Package: "m/other", Name: "T"},
		},
		Facts: arch.Facts{FieldRefs: []arch.FieldRef{
			field("m/lib.Cmd", "Conf", true, 0, 1),
			field("m/lib.Conf", "debug", false, 0, 3),
			field("m/lib.Conf", "name", false, 1, 1),
			field("m/lib.Wire", "ID", true, 0, 1),
			field("m/lib.Wire", "cache", false, 0, 1),
			{
				Field: "m/other.T.x", Owner: "m/other.T", Package: "m/other", Writes: 1,
				Site: arch.Site{File: "other/t.go", Line: 1, Package: "m/other"},
			},
		}},
	}
	m := arch.Model{Version: 1, Fitness: arch.Fitness{WriteOnlyFields: []arch.WriteOnlyFields{{
		RuleOptions: arch.RuleOptions{Name: "lib", Reason: "r"}, Packages: []string{"m/lib"},
	}}}}
	r := fitness.Analyze(&arch.Input{Program: p, Model: m})
	equals(t, []string{
		"write-only-field m/lib.Conf.debug lib",
		"write-only-field m/lib.Wire.cache lib",
	}, rules(&r))
	equals(t, 3, r.Rules[0].Matched) // Wire.ID and Cmd.Conf are skipped, T.x outside
	for i := range r.Findings {
		if f := &r.Findings[i]; f.Subject == "m/lib.Conf.debug" {
			equals(t, "m/lib.Conf.debug is written in 3 places but never read in the build: r",
				f.Message)
		}
	}
}
