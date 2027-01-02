package llm

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
)

// Compatible is a service that speaks the Chat Completions format: many online ones, and the programs that
// run a model on this PC.
type Compatible struct {
	URL   string // up to /v1, such as http://127.0.0.1:11434/v1
	Model string
	Key   string // empty if the service does not ask for one

	plain atomic.Bool // it refuses the schema: the instructions are enough, and the answer is checked
}

// Choose gives the request of the list that the message makes, empty if none fits.
func (c *Compatible) Choose(ctx context.Context, q Question) (string, error) {
	if c.Model == "" {
		return "", failure("model")
	}
	if !c.plain.Load() {
		in, err := c.ask(ctx, &q, true)
		var f *Failure
		if ctx.Err() != nil || !errors.As(err, &f) || f.Code != http.StatusBadRequest && f.Code != http.StatusUnprocessableEntity && f.Code != http.StatusNotImplemented {
			return in, err
		}
	}
	in, err := c.ask(ctx, &q, false)
	if err == nil {
		c.plain.Store(true)
	}
	return in, err
}

func (c *Compatible) ask(ctx context.Context, q *Question, schema bool) (string, error) {
	body := map[string]any{
		"model":    c.Model,
		"messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": q.user()}},
	}
	if schema {
		body["response_format"] = map[string]any{"type": "json_schema", "json_schema": map[string]any{"name": "reply", "strict": true, "schema": q.schema()}}
	}
	to := endpoint{url: strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(c.URL), "/"), "/chat/completions") + "/chat/completions"}
	if c.Key != "" {
		to.header = map[string]string{"Authorization": "Bearer " + c.Key}
	}
	var r struct {
		Choices []struct {
			Finish  string `json:"finish_reason"`
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := to.post(ctx, body, &r); err != nil {
		return "", err
	}
	if len(r.Choices) == 0 || r.Choices[0].Finish != "" && r.Choices[0].Finish != "stop" {
		return "", failure("reply")
	}
	return q.pick(r.Choices[0].Message.Content)
}
