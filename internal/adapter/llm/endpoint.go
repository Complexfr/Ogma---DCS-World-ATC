package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"

	"ogma/internal/config"
)

// endpoint is an address that answers in JSON.
type endpoint struct {
	url    string
	header map[string]string
}

// client never follows a redirection: the key would go with it.
var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// Origin checks the address of a service, and gives its start, such as "https://api.example.com". What is
// not encrypted may only go to this PC.
func Origin(address string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", failure("address")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && Here(address)) {
		return "", failure("address")
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

// Here tells whether an address is on this PC.
func Here(address string) bool {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
}

// post sends a question, and reads the answer into to.
func (e endpoint) post(ctx context.Context, body, to any) error {
	if _, err := Origin(e.url); err != nil {
		return err
	}
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, e.url, bytes.NewReader(b))
	if err != nil {
		return failure("address")
	}
	r.Header.Set("Content-Type", "application/json")
	for k, v := range e.header {
		r.Header.Set(k, v)
	}
	w, err := client.Do(r)
	if err != nil {
		return unreached(ctx)
	}
	defer w.Body.Close()
	if w.StatusCode != http.StatusOK {
		return refused(w.StatusCode)
	}
	b, err = io.ReadAll(io.LimitReader(w.Body, int64(config.Aid.ReplyMax)+1))
	if err != nil {
		return unreached(ctx)
	}
	if len(b) > config.Aid.ReplyMax || json.Unmarshal(b, to) != nil {
		return failure("reply")
	}
	return nil
}
