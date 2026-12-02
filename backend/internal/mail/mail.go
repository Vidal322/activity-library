package mail

import (
	"context"
	"fmt"

	"github.com/Vidal322/activity-library/internal/config"
)

type Message struct {
	To      string
	Subject string
	Body    string
}

type Mailer interface {
	Send(ctx context.Context, msg Message) error
}

func New(cfg config.MailConfig) (Mailer, error) {
	switch cfg.Transport {
	case config.MailTransportLog:
		return NewRecorder(true), nil

	case config.MailTransportSMTP:
		return NewSMTP(cfg)

	default:
		return nil, fmt.Errorf("unknown mail transport %q", cfg.Transport)
	}
}
