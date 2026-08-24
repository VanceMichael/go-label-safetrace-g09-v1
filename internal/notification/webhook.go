package notification

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Sender interface {
	Send(context.Context, Message) error
}
type Message struct {
	ID       string `json:"id"`
	TargetID string `json:"target_id"`
	Channel  string `json:"channel"`
}
type WebhookSender struct {
	URL    string
	Client *http.Client
}

func NewWebhookSender(url string) *WebhookSender {
	return &WebhookSender{URL: url, Client: &http.Client{Timeout: 10 * time.Second}}
}
func (s *WebhookSender) Send(ctx context.Context, message Message) error {
	if s.URL == "" {
		return nil
	}
	body, err := json.Marshal(message)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.Client.Do(req)
	if err != nil {
		return fmt.Errorf("send webhook: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		limited, readErr := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if readErr != nil {
			return fmt.Errorf("webhook status %d and body read: %w", resp.StatusCode, readErr)
		}
		return fmt.Errorf("webhook status %d: %s", resp.StatusCode, string(limited))
	}
	_, err = io.Copy(io.Discard, resp.Body)
	return err
}
