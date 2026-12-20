package evolve

import (
	"clicoder/internal/model"
	"context"
	"fmt"
)

// minShare is the least a probe may get: the API minimum for a task budget, and less
// than a short turn needs.
const minShare = 20000

// Stream refuses once the share is spent; a request in flight may overshoot it once.
func (c *capProvider) Stream(ctx context.Context, req model.Request, onText func(string)) (model.Response, error) {
	c.mu.Lock()
	left := c.left
	c.mu.Unlock()
	if left <= 0 {
		return model.Response{}, fmt.Errorf("%w: this probe's share is spent", ErrBudget)
	}
	resp, err := c.inner.Stream(ctx, req, onText)
	c.mu.Lock()
	c.left -= Weighted(resp.Usage)
	c.mu.Unlock()
	return resp, err
}

// Stream sends req and keeps it with the response for the run's log.
func (r *recorder) Stream(ctx context.Context, req model.Request, onText func(string)) (model.Response, error) {
	resp, err := r.inner.Stream(ctx, req, onText)
	r.req, r.resp = req, resp
	return resp, err
}
