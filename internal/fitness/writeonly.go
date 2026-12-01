package fitness

import (
	"fmt"
	"strings"

	"github.com/StevenACoffman/anarch-lint/internal/arch"
)

// unnamedReads are the fields the build may read without naming them: the
// exported fields of a type with wire names, which an encoder reads, and
// embedded fields, read through the fields and methods they promote.
type unnamedReads struct {
	encoded, embedded map[string]bool
}

// unnamedReadsOf finds the unnamed reads of the program's types.
func unnamedReadsOf(types []arch.Type) unnamedReads {
	u := unnamedReads{encoded: map[string]bool{}, embedded: map[string]bool{}}
	for i := range types {
		t := &types[i]
		u.encoded[t.ID] = len(t.WireNames) > 0
		for _, e := range t.Embeds {
			u.embedded[t.ID+"."+e[strings.LastIndex(e, ".")+1:]] = true
		}
	}
	return u
}

// may reports a field the build may read without naming it.
func (u unnamedReads) may(fr *arch.FieldRef) bool {
	return u.embedded[fr.Field] || (fr.Exported && u.encoded[fr.Owner])
}

// checkWriteOnlyFields reports, for each writeOnlyFields rule, every field
// of its packages' types that the build writes but never reads, leaving out
// those it may read without naming them.
func checkWriteOnlyFields(l *ledger, rules []arch.WriteOnlyFields, p *arch.Program) {
	if len(rules) == 0 {
		return
	}
	unnamed := unnamedReadsOf(p.Types)
	for i := range rules {
		wo := &rules[i]
		r := l.addRule("writeOnlyFields", wo.RuleOptions,
			arch.DefaultRuleName(wo.Name, "writeOnlyFields", i))
		// A read that makes a field read can come from any package.
		r.readsCode = everyPackage
		for j := range p.Facts.FieldRefs {
			fr := &p.Facts.FieldRefs[j]
			if !arch.MatchesAny(wo.Packages, fr.Package) || unnamed.may(fr) {
				continue
			}
			r.result.Matched++
			if fr.Reads == 0 {
				f := writeOnlyFinding(fr, r.result.Name)
				l.violation(r, &f)
			}
		}
	}
}

// writeOnlyFinding reports a field no code reads, under the named rule.
func writeOnlyFinding(fr *arch.FieldRef, rule string) arch.Finding {
	f := arch.NewFinding(arch.FindingID{
		Rule: arch.RuleWriteOnlyField, Subject: fr.Field, Object: rule,
	}, arch.SeverityError)
	f.Location = &arch.Span{File: fr.Site.File, Start: fr.Site.Line, End: fr.Site.Line}
	f.Message = fmt.Sprintf("%s is written in %s but never read in the build",
		fr.Field, arch.Plural(fr.Writes, "place"))
	f.Fix = "delete the field and its writes, or read it where its value should matter"
	return f
}
