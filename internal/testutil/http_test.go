package testutil

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestRecordingTransportReturnsQueuedResponses(t *testing.T) {
	transport := NewRecordingTransport(
		HTTPResponse{
			StatusCode: http.StatusCreated,
			Header:     http.Header{"X-Test": []string{"value"}},
			Body:       []byte("response"),
		},
		HTTPResponse{Err: errors.New("transport failure")},
	)
	client := &http.Client{Transport: transport}

	request, err := http.NewRequest(
		http.MethodPost,
		"https://example.test/resource",
		strings.NewReader("request"),
	)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	request.Header.Set("X-Request", "recorded")

	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("perform request: %v", err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatalf("read response: %v", err)
	}

	if response.StatusCode != http.StatusCreated {
		t.Errorf("status = %d, want %d", response.StatusCode, http.StatusCreated)
	}
	if response.Header.Get("X-Test") != "value" {
		t.Errorf("response header = %q, want %q", response.Header.Get("X-Test"), "value")
	}
	if string(body) != "response" {
		t.Errorf("body = %q, want %q", body, "response")
	}

	requests := transport.Requests()
	if len(requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(requests))
	}
	if requests[0].Method != http.MethodPost {
		t.Errorf("method = %q, want %q", requests[0].Method, http.MethodPost)
	}
	if requests[0].URL != "https://example.test/resource" {
		t.Errorf("URL = %q, want %q", requests[0].URL, "https://example.test/resource")
	}
	if requests[0].Header.Get("X-Request") != "recorded" {
		t.Errorf("request header = %q, want %q", requests[0].Header.Get("X-Request"), "recorded")
	}
	if string(requests[0].Body) != "request" {
		t.Errorf("request body = %q, want %q", requests[0].Body, "request")
	}

	_, err = client.Get("https://example.test/failure")
	if err == nil {
		t.Fatal("second request should return the queued error")
	}
	if transport.RemainingResponses() != 0 {
		t.Errorf("remaining responses = %d, want 0", transport.RemainingResponses())
	}
}

func TestRecordingTransportRejectsUnexpectedRequest(t *testing.T) {
	client := &http.Client{Transport: NewRecordingTransport()}

	_, err := client.Get("https://example.test/unexpected")
	if err == nil {
		t.Fatal("unexpected request should fail")
	}
}

func TestUseDefaultTransport(t *testing.T) {
	original := http.DefaultTransport
	transport := NewRecordingTransport()

	t.Run("replaces transport", func(t *testing.T) {
		UseDefaultTransport(t, transport)
		if http.DefaultTransport != transport {
			t.Fatal("UseDefaultTransport did not replace http.DefaultTransport")
		}
	})

	if http.DefaultTransport != original {
		t.Fatal("UseDefaultTransport did not restore http.DefaultTransport")
	}
}
