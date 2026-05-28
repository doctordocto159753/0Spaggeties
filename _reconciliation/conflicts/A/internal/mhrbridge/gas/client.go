package gas

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type BootstrapRequest struct {
	AuthKey    string `json:"auth_key"`
	TargetHost string `json:"target_host"`
	TargetPort int    `json:"target_port"`
	Mode       string `json:"mode"`
}

type BootstrapResponse struct {
	Ticket string `json:"ticket"`
}

type ClientOptions struct {
	Pool           *ScriptPool
	GASHost        string
	RequestTimeout time.Duration
}

type Client struct {
	pool    *ScriptPool
	gasHost string
	http    *http.Client
}

func NewClient(opts ClientOptions) *Client {
	timeout := opts.RequestTimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &Client{
		pool:    opts.Pool,
		gasHost: strings.TrimSpace(opts.GASHost),
		http:    &http.Client{Timeout: timeout},
	}
}

func (c *Client) BootstrapTicket(ctx context.Context, req BootstrapRequest) (string, error) {
	if c.pool == nil {
		return "", ErrPoolUnavailable
	}
	script, err := c.pool.Next()
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(req)
	if err != nil {
		return "", err
	}
	url := buildScriptURL(script.ID, c.gasHost)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(httpReq)
	if err != nil {
		c.pool.ReportFailure(script.ID, 0, err)
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.pool.ReportFailure(script.ID, resp.StatusCode, errors.New("bootstrap failed"))
		return "", fmt.Errorf("bootstrap status %d", resp.StatusCode)
	}
	var out BootstrapResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		c.pool.ReportFailure(script.ID, resp.StatusCode, err)
		return "", err
	}
	if strings.TrimSpace(out.Ticket) == "" {
		c.pool.ReportFailure(script.ID, resp.StatusCode, ErrNoTicket)
		return "", ErrNoTicket
	}
	c.pool.ReportSuccess(script.ID)
	return out.Ticket, nil
}

func buildScriptURL(scriptID, gasHost string) string {
	if strings.HasPrefix(scriptID, "http://") || strings.HasPrefix(scriptID, "https://") {
		return scriptID
	}
	host := strings.TrimSpace(gasHost)
	if host == "" {
		host = "script.google.com"
	}
	return "https://" + host + "/macros/s/" + strings.TrimSpace(scriptID) + "/exec"
}

var ErrPoolUnavailable = errors.New("gas script pool unavailable")
