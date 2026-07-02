// Package push delivers push notifications to registered device tokens. A Sender
// abstracts the transport: with an FCM server key configured it posts to
// Firebase Cloud Messaging, otherwise a log-only sender records the message
// (local dev / tests, and while no client registers tokens in Faz 1).
package push

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

// Message is a push notification addressed to one or more device tokens.
type Message struct {
	Tokens []string
	Title  string
	Body   string
	Data   map[string]string
}

// Sender delivers a push message. Implementations must be safe for concurrent
// use and must tolerate an empty token list (no-op).
type Sender interface {
	Send(ctx context.Context, msg Message) error
	Name() string
}

// LogSender records push messages to the logger instead of delivering them.
type LogSender struct {
	log *slog.Logger
}

// NewLogSender returns a Sender that only logs.
func NewLogSender(log *slog.Logger) *LogSender { return &LogSender{log: log} }

func (LogSender) Name() string { return "log" }

func (s *LogSender) Send(_ context.Context, msg Message) error {
	s.log.Info("push (log-only)",
		slog.Int("devices", len(msg.Tokens)),
		slog.String("title", msg.Title),
	)
	return nil
}

// FCMSender posts to the Firebase Cloud Messaging legacy HTTP API using a server
// key. One request per token keeps error handling simple for Faz 1 volumes.
type FCMSender struct {
	serverKey string
	endpoint  string
	http      *http.Client
}

// NewFCMSender builds an FCM-backed sender.
func NewFCMSender(serverKey string) *FCMSender {
	return &FCMSender{
		serverKey: serverKey,
		endpoint:  "https://fcm.googleapis.com/fcm/send",
		http:      &http.Client{Timeout: 15 * time.Second},
	}
}

func (FCMSender) Name() string { return "fcm" }

// fcmPayload is the legacy FCM send body for a single target token.
type fcmPayload struct {
	To           string            `json:"to"`
	Notification fcmNotification   `json:"notification"`
	Data         map[string]string `json:"data,omitempty"`
}

type fcmNotification struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

func (s *FCMSender) Send(ctx context.Context, msg Message) error {
	for _, token := range msg.Tokens {
		if err := s.sendOne(ctx, token, msg); err != nil {
			return err
		}
	}
	return nil
}

func (s *FCMSender) sendOne(ctx context.Context, token string, msg Message) error {
	body, err := json.Marshal(fcmPayload{
		To:           token,
		Notification: fcmNotification{Title: msg.Title, Body: msg.Body},
		Data:         msg.Data,
	})
	if err != nil {
		return fmt.Errorf("push: marshal: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("push: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "key="+s.serverKey)

	resp, err := s.http.Do(req)
	if err != nil {
		return fmt.Errorf("push: request: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("push: unexpected status %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}
