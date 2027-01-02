package llm

import (
	"context"
	"errors"
	"net/http"
)

// Failure is why there is no answer, in one word that can be logged: it holds nothing of the message, of
// the key or of the address.
type Failure struct {
	Why  string // "key", "model", "quota", "address", "refused", "reply", "late" or "network"
	Code int    // HTTP status, 0 if the service did not answer
}

func (f *Failure) Error() string { return "language model: " + f.Why }

func failure(why string) error { return &Failure{Why: why} }

// WhyOf gives the reason of an error of this package.
func WhyOf(err error) string {
	var f *Failure
	if errors.As(err, &f) {
		return f.Why
	}
	return "network"
}

// unreached tells why no reply came.
func unreached(ctx context.Context) error {
	if ctx.Err() != nil {
		return failure("late")
	}
	return failure("network")
}

// refused tells why a reply is an error.
func refused(code int) error {
	f := &Failure{Why: "refused", Code: code}
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden:
		f.Why = "key"
	case http.StatusNotFound:
		f.Why = "model"
	case http.StatusPaymentRequired, http.StatusTooManyRequests:
		f.Why = "quota"
	}
	return f
}
