package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

const infraiBaseURL = "https://api.infrai.cc"

type envelope struct {
	OK       bool            `json:"ok"`
	Data     json.RawMessage `json:"data"`
	Error    json.RawMessage `json:"error"`
	Metadata json.RawMessage `json:"metadata"`
}

type InfraiError struct {
	Status int
	Detail json.RawMessage
}

func (e *InfraiError) Error() string {
	return fmt.Sprintf("infrai request rejected with status %d: %s", e.Status, e.Detail)
}

type SMSClient struct {
	baseURL string
	apiKey  string
	http    *http.Client
	sleep   func(context.Context, time.Duration) error
}

func NewSMSClient(apiKey string) *SMSClient {
	return &SMSClient{
		baseURL: infraiBaseURL,
		apiKey:  apiKey,
		http:    &http.Client{Timeout: 10 * time.Second},
		sleep: func(ctx context.Context, delay time.Duration) error {
			timer := time.NewTimer(delay)
			defer timer.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-timer.C:
				return nil
			}
		},
	}
}

// CreateApprovedAsset is the canonical infrai.sms.template.create / infrai.sms.signature.create boundary.
func (c *SMSClient) CreateApprovedAsset(ctx context.Context, kind, idempotencyKey string, payload json.RawMessage) (json.RawMessage, error) {
	path := "/v1/sms/template/create"
	if kind == "signature" {
		path = "/v1/sms/signature/create"
	}
	for attempt := 0; attempt < 4; attempt++ {
		data, status, retryAfter, err := c.post(ctx, path, idempotencyKey, payload)
		if status != http.StatusTooManyRequests || err == nil {
			return data, err
		}
		delay := time.Duration(1<<attempt) * 100 * time.Millisecond
		if retryAfter > delay {
			delay = retryAfter
		}
		if err := c.sleep(ctx, delay); err != nil {
			return nil, err
		}
	}
	return nil, &InfraiError{Status: http.StatusTooManyRequests, Detail: json.RawMessage(`{"message":"retry budget exhausted"}`)}
}

func (c *SMSClient) post(ctx context.Context, path, idempotencyKey string, payload json.RawMessage) (json.RawMessage, int, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return nil, 0, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", idempotencyKey)

	res, err := c.http.Do(req)
	if err != nil {
		return nil, 0, 0, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, res.StatusCode, 0, err
	}
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, res.StatusCode, 0, fmt.Errorf("decode response envelope: %w", err)
	}
	if !env.OK {
		return nil, res.StatusCode, parseRetryAfter(res.Header.Get("Retry-After")), &InfraiError{Status: res.StatusCode, Detail: env.Error}
	}
	if res.StatusCode >= 500 {
		return nil, res.StatusCode, 0, fmt.Errorf("upstream status %d", res.StatusCode)
	}
	return env.Data, res.StatusCode, 0, nil
}

func parseRetryAfter(value string) time.Duration {
	seconds, err := strconv.Atoi(value)
	if err != nil || seconds < 1 {
		return 0
	}
	return time.Duration(seconds) * time.Second
}
