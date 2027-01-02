package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ogma/internal/config"
)

func asked() Question {
	return Question{Text: "could we proceed towards the threshold", Phase: "start", Station: "ground", Ground: true,
		Choices: []Choice{{ID: "startup", Means: "start-up"}, {ID: "taxi", Means: "taxi", Examples: []string{"can i start moving"}}}}
}

// seen is what a service received.
type seen struct {
	path string
	head http.Header
	body map[string]any
}

func serve(t *testing.T, h func(w http.ResponseWriter, n int)) (string, *[]seen) {
	l := &[]seen{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		x := seen{path: r.URL.Path, head: r.Header}
		if b, _ := io.ReadAll(r.Body); json.Unmarshal(b, &x.body) != nil {
			t.Errorf("not JSON: %s", b)
		}
		*l = append(*l, x)
		h(w, len(*l))
	}))
	t.Cleanup(s.Close)
	return s.URL, l
}

func message(stop, text string) string {
	b, _ := json.Marshal(map[string]any{"stop_reason": stop, "content": []map[string]string{{"type": "thinking"}, {"type": "text", "text": text}}})
	return string(b)
}

func completion(text string) string {
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"finish_reason": "stop", "message": map[string]string{"role": "assistant", "content": text}}}})
	return string(b)
}

func TestAnthropic(t *testing.T) {
	for _, c := range []struct {
		name, reply, want, why string
		code                   int
	}{
		{name: "a request", reply: message("end_turn", `{"choice":"taxi"}`), want: "taxi"},
		{name: "none", reply: message("end_turn", `{"choice":"NONE"}`)},
		{name: "outside the list", reply: message("end_turn", `{"choice":"mayday"}`), why: "reply"},
		{name: "refused", reply: message("refusal", `{"choice":"taxi"}`), why: "reply"},
		{name: "cut short", reply: message("max_tokens", `{"choice":"taxi"}`), why: "reply"},
		{name: "outside the schema", reply: message("schema_enforcement_failed", ""), why: "reply"},
		{name: "empty", reply: `{"stop_reason":"end_turn","content":[]}`, why: "reply"},
		{name: "a page", reply: "<html>", why: "reply"},
		{name: "wrong key", reply: "{}", code: 401, why: "key"},
		{name: "no credit", reply: "{}", code: 429, why: "quota"},
		{name: "unknown model", reply: "{}", code: 404, why: "model"},
		{name: "failure", reply: "{}", code: 529, why: "refused"},
	} {
		url, l := serve(t, func(w http.ResponseWriter, _ int) {
			if c.code != 0 {
				w.WriteHeader(c.code)
			}
			fmt.Fprint(w, c.reply)
		})
		in, err := (&Anthropic{URL: url, Key: "secret"}).Choose(t.Context(), asked())
		if in != c.want || (err == nil) != (c.why == "") || err != nil && (WhyOf(err) != c.why || strings.Contains(err.Error(), "secret")) {
			t.Errorf("%s: %q, %v", c.name, in, err)
		}
		x := (*l)[0]
		if x.path != "/v1/messages" || x.head.Get("x-api-key") != "secret" || x.head.Get("anthropic-version") == "" || x.body["model"] != AnthropicModel || x.body["thinking"] != nil {
			t.Errorf("%s: sent %+v", c.name, x)
		}
	}
}

// What is sent: the message, the situation, the list. The schema only accepts the list.
func TestQuestionSent(t *testing.T) {
	url, l := serve(t, func(w http.ResponseWriter, _ int) { fmt.Fprint(w, message("end_turn", `{"choice":"taxi"}`)) })
	if _, err := (&Anthropic{URL: url, Model: "other"}).Choose(t.Context(), asked()); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal((*l)[0].body)
	for _, x := range []string{`"enum":["NONE","startup","taxi"]`, `proceed towards the threshold`, `on the ground`, `can i start moving`, `"model":"other"`, `"effort":"low"`} {
		if !strings.Contains(string(b), x) {
			t.Errorf("%s is missing from %s", x, b)
		}
	}
}

// A service that refuses the schema is asked again without it, and never with it afterwards.
func TestCompatible(t *testing.T) {
	url, l := serve(t, func(w http.ResponseWriter, n int) {
		if n == 1 {
			w.WriteHeader(400)
			return
		}
		fmt.Fprint(w, completion("```json\n{\"choice\": \"taxi\"}\n```"))
	})
	c := &Compatible{URL: url + "/v1/", Model: "local"}
	for range 2 {
		if in, err := c.Choose(t.Context(), asked()); in != "taxi" || err != nil {
			t.Errorf("%q, %v", in, err)
		}
	}
	if len(*l) != 3 {
		t.Fatalf("%d calls, want 3", len(*l))
	}
	for i, x := range *l {
		if x.path != "/v1/chat/completions" || x.head.Get("Authorization") != "" || (x.body["response_format"] != nil) != (i == 0) {
			t.Errorf("call %d: %+v", i, x)
		}
	}
}

// Nothing more leaves once the player has turned the help off, even if the service has just refused the schema.
func TestCompatibleStopped(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	url, l := serve(t, func(w http.ResponseWriter, _ int) { w.WriteHeader(400); stop() })
	if in, err := (&Compatible{URL: url, Model: "x"}).Choose(ctx, asked()); in != "" || err == nil {
		t.Errorf("%q, %v", in, err)
	}
	if len(*l) != 1 {
		t.Errorf("%d calls", len(*l))
	}
}

func TestCompatibleFailures(t *testing.T) {
	for name, c := range map[string]struct {
		reply, why string
		code       int
	}{
		"key":       {reply: "{}", code: 403, why: "key"},
		"always":    {reply: "{}", code: 400, why: "refused"},
		"nothing":   {reply: `{"choices":[]}`, why: "reply"},
		"cut short": {reply: `{"choices":[{"finish_reason":"length","message":{"content":"{\"choice\":\"taxi\"}"}}]}`, why: "reply"},
		"words":     {reply: completion("taxi"), why: "reply"},
	} {
		url, l := serve(t, func(w http.ResponseWriter, _ int) {
			if c.code != 0 {
				w.WriteHeader(c.code)
			}
			fmt.Fprint(w, c.reply)
		})
		in, err := (&Compatible{URL: url, Model: "x", Key: "secret"}).Choose(t.Context(), asked())
		if in != "" || err == nil || WhyOf(err) != c.why {
			t.Errorf("%s: %q, %v", name, in, err)
		}
		if (*l)[0].head.Get("Authorization") != "Bearer secret" {
			t.Errorf("%s: the key is not sent", name)
		}
	}
	if _, err := (&Compatible{URL: "http://127.0.0.1:1"}).Choose(t.Context(), asked()); WhyOf(err) != "model" {
		t.Errorf("without a model: %v", err)
	}
}

// The key never follows a redirection, and never leaves this PC without encryption.
func TestWhereItGoes(t *testing.T) {
	other, l := serve(t, func(w http.ResponseWriter, _ int) { fmt.Fprint(w, message("end_turn", `{"choice":"taxi"}`)) })
	url, _ := serve(t, func(w http.ResponseWriter, _ int) { w.Header().Set("Location", other); w.WriteHeader(307) })
	if in, err := (&Anthropic{URL: url, Key: "secret"}).Choose(t.Context(), asked()); in != "" || err == nil || len(*l) != 0 {
		t.Errorf("redirection followed: %q, %v", in, err)
	}
	for address, want := range map[string]string{
		"https://API.example.com/v1":  "https://api.example.com",
		"http://127.0.0.1:11434/v1":   "http://127.0.0.1:11434",
		"http://localhost:1234":       "http://localhost:1234",
		"http://[::1]:8080/v1":        "http://[::1]:8080",
		"http://api.example.com/v1":   "",
		"http://127.0.0.1.evil.test":  "",
		"http://localhost@evil.test/": "",
		"https://a:b@example.com":     "",
		"ftp://127.0.0.1":             "",
		"file:///c:/x":                "",
		"example.com":                 "",
		"":                            "",
	} {
		if got, err := Origin(address); got != want || (err == nil) != (want != "") {
			t.Errorf("%q: %q, %v", address, got, err)
		}
	}
}

func TestTooLateTooLong(t *testing.T) {
	wait := make(chan struct{})
	url, _ := serve(t, func(http.ResponseWriter, int) { <-wait })
	ctx, stop := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer stop()
	_, err := (&Anthropic{URL: url}).Choose(ctx, asked())
	close(wait)
	if WhyOf(err) != "late" {
		t.Errorf("too late: %v", err)
	}
	url, _ = serve(t, func(w http.ResponseWriter, _ int) { fmt.Fprint(w, strings.Repeat(" ", config.Aid.ReplyMax+10), "{}") })
	if _, err := (&Anthropic{URL: url}).Choose(t.Context(), asked()); WhyOf(err) != "reply" {
		t.Errorf("too long: %v", err)
	}
	if _, err := (&Anthropic{URL: "http://127.0.0.1:1"}).Choose(t.Context(), asked()); WhyOf(err) != "network" {
		t.Errorf("nobody there: %v", err)
	}
}

// Whatever the model writes, the answer is a request of the list, or nothing.
func FuzzPick(f *testing.F) {
	for _, s := range []string{`{"choice":"taxi"}`, `{"choice":"NONE"}`, `{"choice":"mayday"}`, "}{", "```{\"choice\":\"startup\"}```", `{"choice":1}`, ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		q := asked()
		if in, _ := q.pick(s); in != "" && in != "taxi" && in != "startup" {
			t.Errorf("%q gives %q", s, in)
		}
	})
}
