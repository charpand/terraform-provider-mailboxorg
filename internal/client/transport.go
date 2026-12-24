package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"
)

const (
	sessionHeader = "HPLS-AUTH"
	// The API ignores an API key when a session header is sent as well.
	apiKeyHeader = "X-Api-Key"
)

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
	ID      string `json:"id"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data"`
}

type rpcResponse struct {
	Result json.RawMessage `json:"result"`
	Error  *rpcError       `json:"error"`
}

var requestID atomic.Uint64

// roundTrip performs one JSON-RPC call and reports it to the observer.
func (c *Client) roundTrip(ctx context.Context, method string, params any, session string, mutating bool, attempt int) (json.RawMessage, error) {
	start, status := time.Now(), 0
	raw, err := c.exchange(ctx, method, params, session, mutating, &status)
	if c.observe != nil {
		request := Request{Method: method, Attempt: attempt, Status: status, Duration: time.Since(start)}
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			request.Code = apiErr.Code
		}
		c.observe(ctx, request)
	}
	return raw, err
}

// exchange sends the request and reads the answer. A nil params is sent as "" as in the
// documented examples for methods without parameters. mutating decides how a
// failure after the request was sent is classified: unless the API answered with
// an error object, the outcome of a mutation is unknown.
func (c *Client) exchange(ctx context.Context, method string, params any, session string, mutating bool, status *int) (json.RawMessage, error) {
	if params == nil {
		params = ""
	}
	body, err := json.Marshal(rpcRequest{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
		ID:      strconv.FormatUint(requestID.Add(1), 10),
	})
	if err != nil {
		return nil, fmt.Errorf("mailbox.org %s: encode request: %w", method, err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("mailbox.org %s: build request: %w", method, err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	switch {
	case c.apiKey != "":
		req.Header.Set(apiKeyHeader, c.apiKey)
	case session != "":
		req.Header.Set(sessionHeader, session)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil && !mutating {
			return nil, ctxErr
		}
		return nil, &retryableError{error: transportErr(method, err, mutating)}
	}
	defer func() { _ = resp.Body.Close() }()
	*status = resp.StatusCode

	// unusable reports a request that was sent but got no usable answer.
	unusable := func(err error) error {
		if mutating {
			return ambiguousErr(method, err)
		}
		return fmt.Errorf("mailbox.org %s: %w", method, err)
	}

	// temporary marks an error as worth retrying, for the statuses that say so.
	temporary := func(err error) error {
		if !retryableStatus(resp.StatusCode) {
			return err
		}
		return &retryableError{error: err, after: parseRetryAfter(resp.Header.Get("Retry-After"), time.Now())}
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, &retryableError{error: transportErr(method, err, mutating)}
	}

	var out rpcResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		if resp.StatusCode != http.StatusOK {
			return nil, temporary(unusable(fmt.Errorf("http status %d: %w", resp.StatusCode, ErrTransport)))
		}
		return nil, unusable(fmt.Errorf("invalid response: %w: %v", ErrDecode, err))
	}
	if out.Error != nil {
		apiErr := &APIError{Method: method, Code: out.Error.Code, Message: out.Error.Message, Data: out.Error.Data}
		if errors.Is(apiErr, ErrTemporary) {
			return nil, &retryableError{error: apiErr}
		}
		return nil, temporary(apiErr)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, temporary(unusable(fmt.Errorf("http status %d: %w", resp.StatusCode, ErrTransport)))
	}
	if out.Result == nil {
		return nil, unusable(fmt.Errorf("response has neither result nor error: %w", ErrDecode))
	}
	return out.Result, nil
}

func transportErr(method string, err error, mutating bool) error {
	if mutating {
		return ambiguousErr(method, fmt.Errorf("%w: %w", ErrTransport, err))
	}
	return fmt.Errorf("mailbox.org %s: %w: %w", method, ErrTransport, err)
}

func ambiguousErr(method string, err error) error {
	return fmt.Errorf("mailbox.org %s: %w: %w", method, ErrAmbiguous, err)
}
