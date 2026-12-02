package mail

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Vidal322/activity-library/internal/config"
)

func TestRecorderRecordsMessages(t *testing.T) {
	r := NewRecorder(false)
	msg := Message{To: "a@example.com", Subject: "hi", Body: "body"}

	if err := r.Send(context.Background(), msg); err != nil {
		t.Fatalf("Send() returned an unexpected error: %v", err)
	}

	sent := r.Sent()
	if len(sent) != 1 || sent[0] != msg {
		t.Errorf("Sent() = %+v, want exactly [%+v]", sent, msg)
	}
}

func TestRecorderFailsWithoutRecording(t *testing.T) {
	want := errors.New("smtp down")
	r := NewRecorder(false)
	r.Err = want

	if err := r.Send(context.Background(), Message{To: "a@example.com"}); !errors.Is(err, want) {
		t.Errorf("Send() error = %v, want %v", err, want)
	}
	if sent := r.Sent(); len(sent) != 0 {
		t.Errorf("Sent() = %+v, want nothing recorded for a failed send", sent)
	}
}

func TestInvitationMessage(t *testing.T) {
	link := "https://library.example.com/invite?token=abc123"
	expires := time.Date(2026, time.December, 9, 14, 30, 0, 0, time.UTC)

	msg, err := InvitationMessage("new@example.com", link, expires)
	if err != nil {
		t.Fatalf("InvitationMessage() returned an unexpected error: %v", err)
	}

	if msg.To != "new@example.com" {
		t.Errorf("To = %q, want new@example.com", msg.To)
	}
	if msg.Subject == "" {
		t.Error("Subject is empty")
	}
	for _, want := range []string{link, "9 December 2026 at 14:30 UTC"} {
		if !strings.Contains(msg.Body, want) {
			t.Errorf("Body does not contain %q:\n%s", want, msg.Body)
		}
	}
}

func TestNewPicksTransport(t *testing.T) {
	m, err := New(config.MailConfig{Transport: config.MailTransportLog})
	if err != nil {
		t.Fatalf("New(log) returned an unexpected error: %v", err)
	}
	if _, ok := m.(*Recorder); !ok {
		t.Errorf("New(log) = %T, want *Recorder", m)
	}

	m, err = New(config.MailConfig{
		Transport: config.MailTransportSMTP,
		Host:      "smtp.example.com",
		Port:      587,
		Username:  "sender@example.com",
		Password:  "secret",
		From:      "sender@example.com",
		Timeout:   time.Second,
	})
	if err != nil {
		t.Fatalf("New(smtp) returned an unexpected error: %v", err)
	}
	if _, ok := m.(*SMTP); !ok {
		t.Errorf("New(smtp) = %T, want *SMTP", m)
	}

	if _, err := New(config.MailConfig{Transport: "carrier-pigeon"}); err == nil {
		t.Error("New() accepted an unknown transport, want an error")
	}
}
