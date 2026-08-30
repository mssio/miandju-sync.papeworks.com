package sheets

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type Client struct {
	webhookURL string
	secret     string
	httpClient *http.Client
}

func NewClient(webhookURL, secret string) *Client {
	return &Client{
		webhookURL: webhookURL,
		secret:     secret,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

type webhookResponse struct {
	OK    bool                `json:"ok"`
	Error string              `json:"error"`
	Rows  []map[string]string `json:"rows"`
}

// AppendRow appends one row to the named sheet tab. sheet must be a key the Apps
// Script SHEETS map defines; the script rejects anything else.
func (c *Client) AppendRow(sheet string, fields map[string]string) error {
	payload := make(map[string]string, len(fields)+2)
	for k, v := range fields {
		payload[k] = v
	}
	// Set these after the field loop so a column key can never shadow them.
	payload["secret"] = c.secret
	payload["sheet"] = sheet

	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, c.webhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("post webhook: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	var data webhookResponse
	if err := json.Unmarshal(respBody, &data); err != nil {
		return fmt.Errorf("parse response: %w", err)
	}
	if !data.OK {
		if data.Error != "" {
			return fmt.Errorf("webhook error: %s", data.Error)
		}
		return fmt.Errorf("webhook returned ok=false")
	}
	return nil
}

// FetchRows returns every data row from the named sheet tab.
func (c *Client) FetchRows(sheet string) ([]map[string]string, error) {
	u, err := url.Parse(c.webhookURL)
	if err != nil {
		return nil, fmt.Errorf("parse webhook url: %w", err)
	}
	q := u.Query()
	q.Set("secret", c.secret)
	q.Set("sheet", sheet)
	u.RawQuery = q.Encode()

	resp, err := c.httpClient.Get(u.String())
	if err != nil {
		return nil, fmt.Errorf("get webhook: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	var data webhookResponse
	if err := json.Unmarshal(respBody, &data); err != nil {
		return nil, fmt.Errorf("parse response: %w", err)
	}
	if !data.OK {
		if data.Error != "" {
			return nil, fmt.Errorf("webhook error: %s", data.Error)
		}
		return nil, fmt.Errorf("webhook returned ok=false")
	}
	return data.Rows, nil
}
