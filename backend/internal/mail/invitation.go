package mail

import (
	"bytes"
	"fmt"
	"text/template"
	"time"
)

const invitationSubject = "You have been invited to the Activity Library"

var invitationTemplate = template.Must(template.New("invitation").Parse(`Hello,

You have been invited to join the Activity Library.

Accept the invitation and create your account here:

{{.AcceptURL}}

This link expires on {{.ExpiresAt.UTC.Format "2 January 2006 at 15:04 MST"}}.

If you were not expecting this invitation, you can ignore this email.
`))

func InvitationMessage(to, acceptURL string, expiresAt time.Time) (Message, error) {
	var body bytes.Buffer
	err := invitationTemplate.Execute(&body, struct {
		AcceptURL string
		ExpiresAt time.Time
	}{acceptURL, expiresAt})
	if err != nil {
		return Message{}, fmt.Errorf("render invitation email: %w", err)
	}

	return Message{
		To:      to,
		Subject: invitationSubject,
		Body:    body.String(),
	}, nil
}
