package judging_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/StevenACoffman/anarch-lint/internal/arch"
	"github.com/StevenACoffman/anarch-lint/internal/judging"
)

// A rejected reply is asked again, under a new key, with the parser's
// defects in the prompt; a retry that is answered well stands in for it.
// After the last round a rejected reply abstains.
func TestRetry(t *testing.T) {
	t.Parallel()
	m := judging.Emit(&judging.EmitInput{
		Slots: []arch.JudgementSlot{slot("x")}, Configs: configs(),
		Budget: judging.DefaultBudget(),
	})
	replies := map[string]string{}
	var first judging.Item
	for _, it := range m.Items {
		replies[it.Key] = reply("confirmed", "the two layouts must agree, reply "+it.Key)
		if it.Config == "a" && it.Sample == 0 {
			first = it
			replies[it.Key] = "no fenced block"
		}
	}
	retried := judging.Retry(&m, replies)
	equals(t, len(m.Items)+1, len(retried.Items))
	again := lastRetry(t, &retried)
	equals(t, first.Key, again.Retries)
	equals(t, 1, again.Round)
	equals(t, first.Criterion, again.Criterion)
	equals(t, []string{"want exactly one fenced block, found 0"}, again.Defects)
	if !strings.Contains(judging.Render(&again), "want exactly one fenced block, found 0") {
		t.Errorf("the prompt does not show the defects:\n%s", judging.Render(&again))
	}
	equals(t, len(retried.Items), len(judging.Retry(&retried, replies).Items)) // unanswered yet

	t.Run("answered well", func(t *testing.T) {
		t.Parallel()
		answered := maps.Clone(replies)
		answered[again.Key] = reply("confirmed", "the layouts agree on retry")
		r := judging.Admit(&judging.AdmitInput{Manifest: retried, Replies: answered})
		equals(t, map[string]int{"confirmed": 4}, r.Tallies[0].Counts)
		equals(t, 0, len(r.Rejected))
	})
	t.Run("rejected to the last round", func(t *testing.T) {
		t.Parallel()
		answered := maps.Clone(replies)
		last := retried
		for range 5 {
			answered[lastRetry(t, &last).Key] = "still no fenced block"
			next := judging.Retry(&last, answered)
			if len(next.Items) == len(last.Items) {
				break
			}
			last = next
		}
		equals(t, judging.MaxRounds, lastRetry(t, &last).Round)
		r := judging.Admit(&judging.AdmitInput{Manifest: last, Replies: answered})
		equals(t, map[string]int{"confirmed": 3, arch.AnswerInsufficient: 1}, r.Tallies[0].Counts)
		equals(t, judging.TallySplit, r.Tallies[0].Outcome)
		equals(t, 1, len(r.Rejected)) // only the last round's
	})
}

// lastRetry returns the retry of the highest round.
func lastRetry(t *testing.T, m *judging.Manifest) judging.Item {
	t.Helper()
	var out judging.Item
	for i := range m.Items {
		if m.Items[i].Round > out.Round {
			out = m.Items[i]
		}
	}
	if out.Round == 0 {
		t.Fatal("the manifest has no retry")
	}
	return out
}
