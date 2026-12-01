package balance

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/StevenACoffman/anarch-lint/internal/arch"
)

// Co-change thresholds, borrowed from gortex's cochange.Mine and listed among
// the assumptions: a commit touching more files is a sweep (a rename, a
// reformat) that says nothing about coupling; two subsystems couple in time
// when they share at least minShared commits with a score of at least
// hiddenScore. A hidden coupling also needs minCommits commits of each
// subsystem, code-maat's minimum revisions: two subsystems that changed twice,
// together both times, score 1 on too little history to mean anything.
const (
	maxCommitFiles = 40
	minShared      = 2
	hiddenScore    = 0.5
	minCommits     = 5
)

// maxHotspotFuncs is how many of a hotspot's functions its evidence names.
const maxHotspotFuncs = 3

// CoChange is how often two subsystems changed in the same commits of the
// revision range: Shared commits changed both, and Score is Shared ÷
// √(commits of A × commits of B), 1 when every change of each was a change of
// both. It is temporal coupling, which the import graph cannot see.
type CoChange struct {
	A      string  `json:"a"`
	B      string  `json:"b"`
	Shared int     `json:"shared"`
	Score  float64 `json:"score"`
}

// SumOfCoupling is how much one subsystem changed with the others: each
// commit of the range that changed it and n − 1 other declared subsystems adds
// n − 1 to Sum, sweeps left out (code-maat's sum of coupling). Commits counts
// every commit that changed it, sweeps included. One near the top changes with
// everything, which is omnipresence seen in time.
type SumOfCoupling struct {
	Subsystem string `json:"subsystem"`
	Commits   int    `json:"commits"`
	Sum       int    `json:"sum"`
}

// Hotspot is a package that changes often and is complex: Tornhill's
// hotspot, where a change is both likely and costly. Commits counts the
// commits of the range that changed its files, and Complexity sums its
// functions' cyclomatic complexity in the model's variant.
type Hotspot struct {
	Package    string `json:"package"`
	Commits    int    `json:"commits"`
	Complexity int    `json:"complexity"`
	// Authors counts the distinct authors of those commits: a hotspot
	// many people change is harder to keep coherent (Tornhill).
	Authors int `json:"authors"`
}

// history holds what the temporal measures read: the churn of a revision
// range, nil without one, the program, its graphs, the complexity variant
// the model chooses, and the hotspot score above which a package is a
// finding, 0 for none.
type history struct {
	churn      *arch.Churn
	p          *arch.Program
	g          *arch.Graphs
	variant    arch.CCVariant
	maxHotspot int
}

// commitSubsystems are the declared subsystems one commit changed, sorted,
// and whether the commit was a sweep, too large to count toward pairs.
type commitSubsystems struct {
	names []string
	sweep bool
}

// coChangeCounts are what the co-change measures count over the commits of
// the range: each subsystem's commits, sweeps included; the commits each pair
// shared, keyed in sorted order; and each subsystem's sum of coupling. Sweeps
// count toward neither of the last two.
type coChangeCounts struct {
	commits map[string]int
	shared  map[[2]string]int
	sums    map[string]int
}

// countCoChange counts the commits of the range; every map is empty without
// a range.
func (h *history) countCoChange() coChangeCounts {
	cc := coChangeCounts{
		commits: map[string]int{}, shared: map[[2]string]int{}, sums: map[string]int{},
	}
	if h.churn == nil {
		return cc
	}
	for _, subs := range h.subsystemsByCommit() {
		for i, a := range subs.names {
			cc.commits[a]++
			if subs.sweep {
				continue
			}
			cc.sums[a] += len(subs.names) - 1
			for _, b := range subs.names[i+1:] {
				cc.shared[[2]string{a, b}]++
			}
		}
	}
	return cc
}

// pairs returns every pair of subsystems that changed together in at least
// minShared commits, by score, then by shared commits and names.
func (cc *coChangeCounts) pairs() []CoChange {
	out := make([]CoChange, 0)
	for pair, n := range cc.shared {
		if n >= minShared {
			out = append(out, CoChange{
				A: pair[0], B: pair[1], Shared: n,
				Score: round6(float64(n) /
					math.Sqrt(float64(cc.commits[pair[0]]*cc.commits[pair[1]]))),
			})
		}
	}
	slices.SortFunc(out, func(x, y CoChange) int {
		return cmp.Or(cmp.Compare(y.Score, x.Score), cmp.Compare(y.Shared, x.Shared),
			cmp.Compare(x.A, y.A), cmp.Compare(x.B, y.B))
	})
	return out
}

// sumsOfCoupling returns every subsystem that changed, the highest sum of
// coupling first, then by commits and name.
func (cc *coChangeCounts) sumsOfCoupling() []SumOfCoupling {
	out := make([]SumOfCoupling, 0, len(cc.commits))
	for sub, n := range cc.commits {
		out = append(out, SumOfCoupling{Subsystem: sub, Commits: n, Sum: cc.sums[sub]})
	}
	slices.SortFunc(out, func(x, y SumOfCoupling) int {
		return cmp.Or(cmp.Compare(y.Sum, x.Sum), cmp.Compare(y.Commits, x.Commits),
			cmp.Compare(x.Subsystem, y.Subsystem))
	})
	return out
}

// subsystemsByCommit returns, for each commit of the range, the declared
// subsystems whose files it changed.
func (h *history) subsystemsByCommit() map[string]commitSubsystems {
	subOf := h.fileSubsystems()
	files := map[string]int{}
	touched := map[string][]string{}
	for file, hashes := range h.churn.Commits {
		sub, declared := subOf[file]
		for _, c := range hashes {
			files[c]++
			if declared {
				touched[c] = append(touched[c], sub)
			}
		}
	}
	out := map[string]commitSubsystems{}
	for c, subs := range touched {
		slices.Sort(subs)
		out[c] = commitSubsystems{names: slices.Compact(subs), sweep: files[c] > maxCommitFiles}
	}
	return out
}

// fileSubsystems maps each file of a package in a declared subsystem to that
// subsystem.
func (h *history) fileSubsystems() map[string]string {
	subOf := map[string]string{}
	for _, pkg := range h.p.Packages {
		if sub, ok := h.g.SubsystemAssignment.Of[pkg.Path]; ok {
			for _, f := range pkg.Files {
				subOf[f] = sub
			}
		}
	}
	return subOf
}

// hiddenCouplings returns a candidate for each pair that changes together
// above the threshold, each side in at least minCommits commits, although
// neither imports the other: coupling the code does not show, through a
// shared schema, a wire format or a copied algorithm. It may be coincidence,
// so it is a candidate, never a finding.
func (h *history) hiddenCouplings(pairs []CoChange, commits map[string]int) []Candidate {
	var out []Candidate
	for _, c := range pairs {
		if c.Score < hiddenScore || min(commits[c.A], commits[c.B]) < minCommits ||
			h.g.Subsystems.Weight(c.A, c.B) > 0 || h.g.Subsystems.Weight(c.B, c.A) > 0 {
			continue
		}
		out = append(out, fingerprinted(&Candidate{
			Rule:    arch.RuleHiddenCoupling,
			Subject: c.A,
			Object:  c.B,
			Message: fmt.Sprintf("%s and %s changed together in %d commits (score %g), "+
				"yet neither imports the other", c.A, c.B, c.Shared, c.Score),
			Fix: "find what both depend on without importing it, such as a schema, a wire " +
				"format or a copied algorithm, and make it explicit in one place, or merge them",
			Evidence: []string{
				fmt.Sprintf("co-change from %s to %s", short(h.churn.Since), short(h.churn.Head)),
				fmt.Sprintf("%s changed in %d commits, %s in %d",
					c.A, commits[c.A], c.B, commits[c.B]),
			},
		}))
	}
	return out
}

// hotspots returns the packages that changed and have complexity, by
// commits times complexity and then by path; it is empty without a range.
func (h *history) hotspots() []Hotspot {
	out := make([]Hotspot, 0)
	if h.churn == nil {
		return out
	}
	complexity := map[string]int{}
	for i := range h.p.Funcs {
		fn := &h.p.Funcs[i]
		complexity[fn.Package] += fn.Complexity.Of(h.variant)
	}
	for _, pkg := range h.p.Packages {
		commits := h.commitsTo(pkg.Files)
		if len(commits) > 0 && complexity[pkg.Path] > 0 {
			out = append(out, Hotspot{
				Package: pkg.Path, Commits: len(commits), Complexity: complexity[pkg.Path],
				Authors: h.authorsOf(commits),
			})
		}
	}
	slices.SortFunc(out, func(x, y Hotspot) int {
		return cmp.Or(cmp.Compare(y.Commits*y.Complexity, x.Commits*x.Complexity),
			cmp.Compare(x.Package, y.Package))
	})
	return out
}

// hotspotFindings reports each hotspot whose score, commits times
// complexity, is above the model's limit, located at its most complex
// function and resting on every function with complexity, so a change to
// any of them scopes it (docs/adr/0011, docs/adr/0017).
//
// Requires: hotspots is sorted by score, highest first, as hotspots returns.
func (h *history) hotspotFindings(hotspots []Hotspot, sev arch.Severity) []arch.Finding {
	var out []arch.Finding
	for _, hs := range hotspots {
		score := hs.Commits * hs.Complexity
		if h.maxHotspot == 0 || score <= h.maxHotspot {
			break // the rest score no higher
		}
		funcs := h.complexFuncs(hs.Package)
		f := arch.NewFinding(arch.FindingID{Rule: arch.RuleHotspot, Subject: hs.Package}, sev)
		f.Message = fmt.Sprintf("%s changed in %d commits of the window and has complexity %d: "+
			"a hotspot score of %d, above the limit of %d",
			hs.Package, hs.Commits, hs.Complexity, score, h.maxHotspot)
		f.Fix = "split its most complex functions, or move what changes often away from them"
		for _, fn := range funcs[:min(len(funcs), maxHotspotFuncs)] {
			f.Evidence = append(f.Evidence, fmt.Sprintf("%s has complexity %d",
				fn.ID, fn.Complexity.Of(h.variant)))
		}
		if hs.Authors > 0 {
			f.Evidence = append(f.Evidence, fmt.Sprintf("%d authors changed it", hs.Authors))
		}
		f.Location = &funcs[0].Span
		for i := range funcs[1:] {
			f.RestOn(funcs[1+i].Span)
		}
		out = append(out, f)
	}
	return out
}

// complexFuncs returns the package's functions with complexity, the most
// complex first, then by ID.
func (h *history) complexFuncs(pkg string) []*arch.Func {
	var out []*arch.Func
	for i := range h.p.Funcs {
		if fn := &h.p.Funcs[i]; fn.Package == pkg && fn.Complexity.Of(h.variant) > 0 {
			out = append(out, fn)
		}
	}
	slices.SortFunc(out, func(a, b *arch.Func) int {
		return cmp.Or(cmp.Compare(b.Complexity.Of(h.variant), a.Complexity.Of(h.variant)),
			cmp.Compare(a.ID, b.ID))
	})
	return out
}

// commitsTo returns the distinct commits that changed any of the files.
func (h *history) commitsTo(files []string) map[string]bool {
	commits := map[string]bool{}
	for _, f := range files {
		for _, c := range h.churn.Commits[f] {
			commits[c] = true
		}
	}
	return commits
}

// authorsOf counts the distinct known authors of the commits.
func (h *history) authorsOf(commits map[string]bool) int {
	authors := map[string]bool{}
	for c := range commits {
		if author := h.churn.Authors[c]; author != "" {
			authors[author] = true
		}
	}
	return len(authors)
}

// coChangeAssumption records the co-change thresholds.
func coChangeAssumption() arch.Assumption {
	return arch.Assumption{
		ID: "co-change",
		Text: fmt.Sprintf("Two subsystems co-change when at least %d commits of the range changed "+
			"both; their score is shared ÷ √(commits of each). A commit changing more than %d "+
			"files is a sweep: it counts toward each subsystem's commits, but toward no pair and "+
			"no sum of coupling. A pair scoring %g or more, each side changed in at least %d "+
			"commits, with no import either way is a hidden-coupling candidate. A subsystem's "+
			"sum of coupling adds n − 1 for each commit that changed it and n − 1 other "+
			"subsystems. A hotspot is commits × summed "+
			"cyclomatic complexity; one above the model's history maxHotspot is a finding. "+
			"The model's history window is the last commits of HEAD's first-parent line, "+
			"merges' other parents included.", minShared, maxCommitFiles, hiddenScore, minCommits),
		Source: "IMPROVEMENTS.md 4.1 (gortex cochange.Mine; Tornhill's hotspots), 11.5 " +
			"(code-maat); docs/adr/0017",
	}
}

// patternsAssumption records the hotspot patterns' thresholds.
func patternsAssumption() arch.Assumption {
	return arch.Assumption{
		ID: "hotspot-patterns",
		Text: fmt.Sprintf("Mo et al.'s file-level patterns, read over packages and their "+
			"in-scope imports: a package with at least %d importers that changed with at least "+
			"%g of them, each in %d commits or more, sweeps left out, is an unstable-interface "+
			"candidate; one with as many importers, at least %d imports, and such a co-change "+
			"with an importer and an import is a crossing candidate.",
			minDependents, unstableShare, minShared, minDependencies),
		Source: "IMPROVEMENTS.md 10.6 (Mo, Cai, Kazman, Xiao, WICSA 2015; TSE 2021)",
	}
}
