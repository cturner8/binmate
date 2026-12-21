package testutil

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"sync"
	"testing"
)

// HTTPResponse describes a queued response returned by RecordingTransport.
type HTTPResponse struct {
	StatusCode int
	Header     http.Header
	Body       []byte
	Err        error
}

// RecordedRequest is a snapshot of a request received by RecordingTransport.
type RecordedRequest struct {
	Method string
	URL    string
	Header http.Header
	Body   []byte
}

// RecordingTransport records requests and returns deterministic responses in order.
type RecordingTransport struct {
	mu        sync.Mutex
	responses []HTTPResponse
	requests  []RecordedRequest
}

// NewRecordingTransport creates a transport with the supplied queued responses.
func NewRecordingTransport(responses ...HTTPResponse) *RecordingTransport {
	return &RecordingTransport{
		responses: append([]HTTPResponse(nil), responses...),
	}
}

// RoundTrip implements http.RoundTripper.
func (t *RecordingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	recorded, err := snapshotRequest(request)
	if err != nil {
		return nil, fmt.Errorf("record request: %w", err)
	}

	t.mu.Lock()
	t.requests = append(t.requests, recorded)
	if len(t.responses) == 0 {
		t.mu.Unlock()
		return nil, fmt.Errorf("unexpected HTTP request %s %s", request.Method, request.URL)
	}
	queued := t.responses[0]
	t.responses = t.responses[1:]
	t.mu.Unlock()

	if queued.Err != nil {
		return nil, queued.Err
	}

	statusCode := queued.StatusCode
	if statusCode == 0 {
		statusCode = http.StatusOK
	}
	header := queued.Header.Clone()
	if header == nil {
		header = make(http.Header)
	}

	return &http.Response{
		StatusCode:    statusCode,
		Status:        fmt.Sprintf("%d %s", statusCode, http.StatusText(statusCode)),
		Header:        header,
		Body:          io.NopCloser(bytes.NewReader(queued.Body)),
		ContentLength: int64(len(queued.Body)),
		Request:       request,
	}, nil
}

// Requests returns copies of all recorded requests.
func (t *RecordingTransport) Requests() []RecordedRequest {
	t.mu.Lock()
	defer t.mu.Unlock()

	requests := make([]RecordedRequest, len(t.requests))
	for i, request := range t.requests {
		requests[i] = RecordedRequest{
			Method: request.Method,
			URL:    request.URL,
			Header: request.Header.Clone(),
			Body:   append([]byte(nil), request.Body...),
		}
	}
	return requests
}

// RemainingResponses returns the number of unused queued responses.
func (t *RecordingTransport) RemainingResponses() int {
	t.mu.Lock()
	defer t.mu.Unlock()

	return len(t.responses)
}

// UseDefaultTransport replaces http.DefaultTransport for the lifetime of the test.
func UseDefaultTransport(t testing.TB, transport http.RoundTripper) {
	t.Helper()

	previous := http.DefaultTransport
	http.DefaultTransport = transport
	t.Cleanup(func() {
		http.DefaultTransport = previous
	})
}

func snapshotRequest(request *http.Request) (RecordedRequest, error) {
	recorded := RecordedRequest{
		Method: request.Method,
		URL:    request.URL.String(),
		Header: request.Header.Clone(),
	}
	if request.Body == nil {
		return recorded, nil
	}

	body, err := io.ReadAll(request.Body)
	if err != nil {
		_ = request.Body.Close()
		return RecordedRequest{}, err
	}
	if err := request.Body.Close(); err != nil {
		return RecordedRequest{}, err
	}
	recorded.Body = append([]byte(nil), body...)
	return recorded, nil
}
