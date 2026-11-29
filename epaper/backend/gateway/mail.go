package gateway

import (
	"errors"
	"net/smtp"
)

// Mailer sends email through an SMTP server (SMTP_HOST, SMTP_PORT,
// SMTP_USER, SMTP_PASS, SMTP_FROM).
type Mailer struct{ Host, Port, User, Pass, From string }

// ErrNoMail: no SMTP server is set up.
var ErrNoMail = errors.New("no SMTP server is set up (SMTP_HOST, SMTP_FROM)")

// Send sends a plain-text email.
func (m Mailer) Send(to, subject, body string) error {
	if m.Host == "" || m.From == "" {
		return ErrNoMail
	}
	port := m.Port
	if port == "" {
		port = "587"
	}
	var auth smtp.Auth
	if m.User != "" {
		auth = smtp.PlainAuth("", m.User, m.Pass, m.Host)
	}
	msg := "From: The Daily Star ePaper <" + m.From + ">\r\nTo: " + to + "\r\nSubject: " + subject +
		"\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + body + "\r\n"
	return smtp.SendMail(m.Host+":"+port, auth, m.From, []string{to}, []byte(msg))
}
