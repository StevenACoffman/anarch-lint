package judging

import (
	"cmp"
	"slices"
	"strconv"
)

// MaxRounds is how many times a reply the parser rejects is asked again;
// one rejected in the last round abstains (mmi-plan.md §9.3 J). Two rounds
// give a judge that misread the format a second chance and a third without
// letting a judge that cannot keep to it hold a slot open.
const MaxRounds = 2

// Retry returns the run's manifest with an item added for every reply the
// parser rejects that no item yet asks again, short of MaxRounds: the same
// question under a new key, its prompt showing the defects. An item without
// a reply is not retried; it is still to be answered.
func Retry(m *Manifest, replies map[string]string) Manifest {
	out := *m
	out.Items = slices.Clone(m.Items)
	retried := map[string]bool{}
	for i := range m.Items {
		retried[m.Items[i].Retries] = true
	}
	for i := range m.Items {
		it := &m.Items[i]
		raw, answered := replies[it.Key]
		if !answered || retried[it.Key] || it.Round >= MaxRounds {
			continue
		}
		if _, defects := Parse(raw, it); len(defects) > 0 {
			again := *it
			again.Round, again.Defects, again.Retries = it.Round+1, defects, it.Key
			again.Key = shortHash(it.Key, "retry", strconv.Itoa(again.Round))
			out.Items = append(out.Items, again)
		}
	}
	slices.SortFunc(out.Items, func(a, b Item) int { return cmp.Compare(a.Key, b.Key) })
	return out
}

// superseded returns the keys of the items a retry with a reply stands in
// for: their own replies no longer count.
func superseded(m *Manifest, replies map[string]string) map[string]bool {
	out := map[string]bool{}
	for i := range m.Items {
		if it := &m.Items[i]; it.Retries != "" {
			if _, answered := replies[it.Key]; answered {
				out[it.Retries] = true
			}
		}
	}
	return out
}
