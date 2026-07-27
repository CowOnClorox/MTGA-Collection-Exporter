package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

var httpClient = &http.Client{
	Timeout:       30 * time.Second,
	CheckRedirect: safeRedirect,
}

const maxJSONResponseBytes = 64 << 20

func safeRedirect(request *http.Request, previous []*http.Request) error {
	if len(previous) >= 5 {
		return fmt.Errorf("stopped after %d redirects", len(previous))
	}
	if len(previous) > 0 &&
		previous[0].URL.Scheme == "https" &&
		request.URL.Scheme != "https" {
		return fmt.Errorf("refusing redirect from HTTPS to %s", request.URL.Scheme)
	}
	return nil
}

func doJSON(ctx context.Context, method, url string, body any, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, r)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", AppName+"/"+AppVersion+" contact=local-desktop-app")
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxJSONResponseBytes+1))
	if err != nil {
		return err
	}
	if len(b) > maxJSONResponseBytes {
		return fmt.Errorf("response from %s exceeds %d bytes", url, maxJSONResponseBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		const maxErrorBytes = 4096
		if len(b) > maxErrorBytes {
			b = b[:maxErrorBytes]
		}
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(b))
	}
	if out == nil {
		return nil
	}
	if err = json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("invalid JSON from %s: %w", url, err)
	}
	return nil
}
