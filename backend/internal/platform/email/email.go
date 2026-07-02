// Package email sends transactional emails. A Sender abstracts the transport so
// the notification service works offline: with SMTP configured it delivers over
// the network, otherwise a log-only sender records the message (local dev/tests).
package email

import (
	"context"
	"fmt"
	"log/slog"
	"net/smtp"
	"strings"
)

// Message is a single outbound email. Body is plain UTF-8 text.
type Message struct {
	To      string
	Subject string
	Body    string
}

// Sender delivers an email message. Implementations must be safe for concurrent
// use.
type Sender interface {
	Send(ctx context.Context, msg Message) error
	Name() string
}

// LogSender records emails to the logger instead of delivering them. Used when
// no SMTP host is configured (local dev / tests).
type LogSender struct {
	log *slog.Logger
}

// NewLogSender returns a Sender that only logs.
func NewLogSender(log *slog.Logger) *LogSender { return &LogSender{log: log} }

func (LogSender) Name() string { return "log" }

func (s *LogSender) Send(_ context.Context, msg Message) error {
	s.log.Info("email (log-only)",
		slog.String("to", msg.To),
		slog.String("subject", msg.Subject),
	)
	return nil
}

// SMTPSender delivers email over SMTP with PLAIN auth (STARTTLS negotiated by
// smtp.SendMail when the server offers it). Suitable for standard providers.
type SMTPSender struct {
	host string // host without port
	addr string // host:port
	from string
	auth smtp.Auth
}

// NewSMTPSender builds an SMTP-backed sender. When username is empty, no auth is
// used (e.g. a local relay).
func NewSMTPSender(host string, port int, username, password, from string) *SMTPSender {
	var auth smtp.Auth
	if username != "" {
		auth = smtp.PlainAuth("", username, password, host)
	}
	return &SMTPSender{
		host: host,
		addr: fmt.Sprintf("%s:%d", host, port),
		from: from,
		auth: auth,
	}
}

func (SMTPSender) Name() string { return "smtp" }

func (s *SMTPSender) Send(_ context.Context, msg Message) error {
	payload := buildMIME(s.from, msg)
	if err := smtp.SendMail(s.addr, s.auth, senderAddress(s.from), []string{msg.To}, payload); err != nil {
		return fmt.Errorf("email: smtp send: %w", err)
	}
	return nil
}

// buildMIME assembles a minimal RFC 5322 UTF-8 text message.
func buildMIME(from string, msg Message) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "From: %s\r\n", from)
	fmt.Fprintf(&b, "To: %s\r\n", msg.To)
	fmt.Fprintf(&b, "Subject: %s\r\n", msg.Subject)
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=\"UTF-8\"\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n")
	b.WriteString("\r\n")
	b.WriteString(msg.Body)
	return []byte(b.String())
}

// senderAddress extracts the bare address from a "Name <addr>" From header, as
// required by the SMTP envelope MAIL FROM.
func senderAddress(from string) string {
	if i := strings.LastIndex(from, "<"); i >= 0 {
		if j := strings.Index(from[i:], ">"); j >= 0 {
			return from[i+1 : i+j]
		}
	}
	return from
}
