package main

import (
	"context"
	"strings"
	"testing"

	"ogma/internal/adapter/llm"
	"ogma/internal/testkit"
)

// always answers the same thing.
type always string

func (a always) Choose(context.Context, llm.Question) (string, error) { return string(a), nil }

// The cases can be read, their requests exist, and a right answer is told from a wrong one.
func TestMeasure(t *testing.T) {
	l, err := load(testkit.Path("tools/doubt/cases.jsonl"))
	if err != nil || len(l) == 0 {
		t.Fatal(len(l), err)
	}
	n := map[string]int{}
	for i, r := range measure(l, always("taxi")) {
		n[r.what]++
		if r.what == right && l[i].Want[0] != "taxi" || r.what == sent {
			t.Errorf("%s: %q", r.what, l[i].Text)
		}
	}
	if n[right] == 0 || n[wrong] == 0 || n[never] == 0 {
		t.Error(n)
	}
}

// The key for Anthropic goes nowhere else, whatever its name looks like.
func TestKeyElsewhere(t *testing.T) {
	t.Setenv("OGMA_AI_KEY", "sk-test")
	for _, name := range []string{"OGMA_AI_KEY", "ogma_ai_key"} {
		if err := run(testkit.Path("tools/doubt/cases.jsonl"), true, "http://127.0.0.1:1/v1", "x", name); err == nil || !strings.Contains(err.Error(), "only goes to Anthropic") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// An emergency, a refusal or a cancellation is never sent.
func TestNeverSent(t *testing.T) {
	for _, s := range []string{"do not proceed towards the threshold yet", "there is smoke in the cockpit", "scrap that, cancel the threshold thing"} {
		if r, d := hear(example{Text: "Colt 1-1, " + s, Phase: "startup", Svc: "ground", Ground: true}); d != nil || strings.Contains(r.what, "sent") && r.what != never {
			t.Errorf("%q: %s", s, r.what)
		}
	}
}
