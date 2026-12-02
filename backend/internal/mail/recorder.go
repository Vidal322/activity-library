package mail

import (
	"context"
	"log/slog"
	"slices"
	"sync"
)

type Recorder struct {
	mu   sync.Mutex
	sent []Message
	log  bool
	Err  error
}

func NewRecorder(log bool) *Recorder {
	return &Recorder{log: log}
}

func (r *Recorder) Send(ctx context.Context, msg Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.Err != nil {
		return r.Err
	}

	r.sent = append(r.sent, msg)

	if r.log {
		slog.InfoContext(ctx, "Mail not sent (log transport)",
			"to", msg.To,
			"subject", msg.Subject,
			"body", msg.Body,
		)
	}

	return nil
}

func (r *Recorder) Sent() []Message {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.sent)
}
