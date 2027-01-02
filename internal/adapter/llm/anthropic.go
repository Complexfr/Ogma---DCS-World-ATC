package llm

import "context"

// AnthropicURL is where the models of Anthropic answer.
const AnthropicURL = "https://api.anthropic.com"

// AnthropicModel is the model used if the player has not chosen another one.
const AnthropicModel = "claude-sonnet-5-6"

const (
	anthropicVersion = "2026-10-21"
	anthropicTokens  = 2048 // the model thinks before its short answer
)

// Anthropic is a model of Anthropic, asked through its Messages API.
type Anthropic struct {
	URL   string // empty: AnthropicURL
	Model string // empty: AnthropicModel
	Key   string
}

// Choose gives the request of the list that the message makes, empty if none fits.
func (a *Anthropic) Choose(ctx context.Context, q Question) (string, error) {
	to, model := a.URL, a.Model
	if to == "" {
		to = AnthropicURL
	}
	if model == "" {
		model = AnthropicModel
	}
	var r struct {
		Stop    string `json:"stop_reason"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	err := endpoint{to + "/v1/messages", map[string]string{"x-api-key": a.Key, "anthropic-version": anthropicVersion}}.post(ctx, map[string]any{
		"model":         model,
		"max_tokens":    anthropicTokens,
		"system":        system,
		"messages":      []map[string]string{{"role": "user", "content": q.user()}},
		"output_config": map[string]any{"effort": "low", "format": map[string]any{"type": "json_schema", "schema": q.schema()}},
	}, &r)
	if err != nil {
		return "", err
	}
	if r.Stop != "end_turn" { // refused, cut short or outside the schema: what it holds is not an answer
		return "", failure("reply")
	}
	for i := len(r.Content) - 1; i >= 0; i-- {
		if c := r.Content[i]; c.Type == "text" {
			return q.pick(c.Text)
		}
	}
	return "", failure("reply")
}
