package online

type Counter struct {
	n  int64
	Fn func(int64) `json:"-"`
}

func (c *Counter) Write(b []byte) (int, error) { c.n += int64(len(b)); c.Fn(c.n); return len(b), nil }
