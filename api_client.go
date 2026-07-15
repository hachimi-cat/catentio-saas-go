package catentio

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// DefaultBaseURL is the production saas-catentio control-plane root.
const DefaultBaseURL = "https://catentio.com"

// ApiClient is the typed HTTP transport — Bearer auth, proactive +
// reactive refresh, envelope unwrap. Mirrors `@forjio/sdk`'s ApiClient
// and the Python SDK's ApiClient class.
type ApiClient struct {
	BaseURL          string
	Session          *Session
	HTTP             *http.Client
	RefreshBufferSec int64
	RetryOn5xx       int
	DefaultHeaders   map[string]string
}

// ApiClientOptions configures NewApiClient.
type ApiClientOptions struct {
	BaseURL          string
	Session          *Session
	HTTP             *http.Client
	RefreshBufferSec int64
	RetryOn5xx       int
	DefaultHeaders   map[string]string
}

// NewApiClient builds an ApiClient with sensible defaults. BaseURL
// falls back to CATENTIO_BASE_URL or DefaultBaseURL.
func NewApiClient(opts ApiClientOptions) *ApiClient {
	base := opts.BaseURL
	if base == "" {
		base = os.Getenv("CATENTIO_BASE_URL")
	}
	if base == "" {
		base = DefaultBaseURL
	}
	httpc := opts.HTTP
	if httpc == nil {
		httpc = http.DefaultClient
	}
	buf := opts.RefreshBufferSec
	if buf <= 0 {
		buf = 300
	}
	retry := opts.RetryOn5xx
	if retry < 0 {
		retry = 0
	}
	if opts.RetryOn5xx == 0 {
		retry = 1
	}
	hdrs := map[string]string{}
	for k, v := range opts.DefaultHeaders {
		hdrs[k] = v
	}
	return &ApiClient{
		BaseURL:          strings.TrimRight(base, "/"),
		Session:          opts.Session,
		HTTP:             httpc,
		RefreshBufferSec: buf,
		RetryOn5xx:       retry,
		DefaultHeaders:   hdrs,
	}
}

// RequestOptions tunes a single request. Pointer-receiver so callers
// can pass nil for "no overrides".
type RequestOptions struct {
	Query     map[string]any
	Headers   map[string]string
	AuthToken string // per-call Bearer override; bypasses Session.
	Body      any    // marshalled as JSON if non-nil. Ignored for GET/DELETE.
}

// Get issues a GET request.
func (a *ApiClient) Get(ctx context.Context, path string, opts *RequestOptions) (json.RawMessage, error) {
	return a.do(ctx, http.MethodGet, path, opts)
}

// Post issues a POST request.
func (a *ApiClient) Post(ctx context.Context, path string, opts *RequestOptions) (json.RawMessage, error) {
	return a.do(ctx, http.MethodPost, path, opts)
}

// Patch issues a PATCH request.
func (a *ApiClient) Patch(ctx context.Context, path string, opts *RequestOptions) (json.RawMessage, error) {
	return a.do(ctx, http.MethodPatch, path, opts)
}

// Put issues a PUT request.
func (a *ApiClient) Put(ctx context.Context, path string, opts *RequestOptions) (json.RawMessage, error) {
	return a.do(ctx, http.MethodPut, path, opts)
}

// Delete issues a DELETE request.
func (a *ApiClient) Delete(ctx context.Context, path string, opts *RequestOptions) (json.RawMessage, error) {
	return a.do(ctx, http.MethodDelete, path, opts)
}

func (a *ApiClient) do(ctx context.Context, method, path string, opts *RequestOptions) (json.RawMessage, error) {
	if opts == nil {
		opts = &RequestOptions{}
	}
	// Proactive refresh.
	if a.Session != nil && opts.AuthToken == "" && a.Session.WillExpireSoon(a.RefreshBufferSec) {
		_ = a.Session.Refresh() // best-effort; failure surfaces on the request itself
	}
	res, err := a.send(ctx, method, path, opts)
	if err != nil {
		return nil, err
	}
	// Reactive single 401 retry.
	if res.StatusCode == http.StatusUnauthorized && a.Session != nil && opts.AuthToken == "" {
		_ = res.Body.Close()
		if refreshErr := a.Session.Refresh(); refreshErr == nil {
			res, err = a.send(ctx, method, path, opts)
			if err != nil {
				return nil, err
			}
		}
	}
	// 5xx retry loop.
	retriesLeft := a.RetryOn5xx
	for res.StatusCode >= 500 && retriesLeft > 0 {
		_ = res.Body.Close()
		retriesLeft--
		res, err = a.send(ctx, method, path, opts)
		if err != nil {
			return nil, err
		}
	}
	defer res.Body.Close()
	return a.unwrap(res)
}

func (a *ApiClient) send(ctx context.Context, method, path string, opts *RequestOptions) (*http.Response, error) {
	rawURL, err := a.buildURL(path, opts.Query)
	if err != nil {
		return nil, err
	}
	var body io.Reader
	if opts.Body != nil && method != http.MethodGet && method != http.MethodDelete {
		buf, err := json.Marshal(opts.Body)
		if err != nil {
			return nil, &NetworkError{Message: "marshal body: " + err.Error()}
		}
		body = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, &NetworkError{Message: err.Error()}
	}
	for k, v := range a.DefaultHeaders {
		req.Header.Set(k, v)
	}
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "application/json")
	}
	for k, v := range opts.Headers {
		req.Header.Set(k, v)
	}
	token := opts.AuthToken
	if token == "" && a.Session != nil {
		if d := a.Session.Data(); d != nil {
			token = d.AccessToken
		}
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := a.HTTP.Do(req)
	if err != nil {
		return nil, &NetworkError{Message: err.Error()}
	}
	return res, nil
}

func (a *ApiClient) buildURL(path string, query map[string]any) (string, error) {
	// Absolute URL passes through unchanged.
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return appendQuery(path, query)
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return appendQuery(a.BaseURL+path, query)
}

func appendQuery(rawURL string, query map[string]any) (string, error) {
	if len(query) == 0 {
		return rawURL, nil
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", &NetworkError{Message: "parse url: " + err.Error()}
	}
	q := u.Query()
	for k, v := range query {
		if v == nil {
			continue
		}
		q.Set(k, fmt.Sprintf("%v", v))
	}
	u.RawQuery = q.Encode()
	return u.String(), nil
}

type envelope struct {
	Data  json.RawMessage `json:"data"`
	Error *envelopeError  `json:"error"`
	Meta  json.RawMessage `json:"meta"`
}

type envelopeError struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

type envelopeMeta struct {
	RequestID string `json:"requestId"`
}

func (a *ApiClient) unwrap(res *http.Response) (json.RawMessage, error) {
	raw, readErr := io.ReadAll(res.Body)
	if readErr != nil {
		return nil, &NetworkError{Message: "read body: " + readErr.Error()}
	}
	if len(raw) == 0 {
		if res.StatusCode >= 400 {
			return nil, newErr("HTTP_ERROR", res.Status, res.StatusCode)
		}
		return nil, nil
	}
	// Try envelope first.
	var env envelope
	if err := json.Unmarshal(raw, &env); err == nil && envelopeShape(raw) {
		var meta envelopeMeta
		if len(env.Meta) > 0 {
			_ = json.Unmarshal(env.Meta, &meta)
		}
		if env.Error != nil {
			return nil, &Error{
				Code:      env.Error.Code,
				Message:   env.Error.Message,
				Status:    res.StatusCode,
				RequestID: meta.RequestID,
				Details:   env.Error.Details,
			}
		}
		if res.StatusCode >= 400 {
			return nil, newErr("HTTP_ERROR", res.Status, res.StatusCode)
		}
		return env.Data, nil
	}
	// Non-enveloped payload.
	if res.StatusCode >= 400 {
		// Try to extract an error.code/message from a bare error body.
		var bare struct {
			Error *envelopeError `json:"error"`
		}
		if err := json.Unmarshal(raw, &bare); err == nil && bare.Error != nil {
			return nil, &Error{
				Code:    bare.Error.Code,
				Message: bare.Error.Message,
				Status:  res.StatusCode,
				Details: bare.Error.Details,
			}
		}
		return nil, newErr("HTTP_ERROR", strings.TrimSpace(string(raw)), res.StatusCode)
	}
	return json.RawMessage(raw), nil
}

// envelopeShape returns true when raw bytes look like a Forjio API
// envelope (`{data, error, meta}`). Quick structural check that avoids
// false positives on payloads that happen to contain a `data` key.
func envelopeShape(raw []byte) bool {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return false
	}
	_, dOK := probe["data"]
	_, eOK := probe["error"]
	_, mOK := probe["meta"]
	return dOK && eOK && mOK
}
