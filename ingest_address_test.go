package pinqloq

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	testSecretKey       = "made-up-secret-key"
	testCloudAddress    = "https://pinqloq-external-api.pinqponq.io"
	testBulkRoute       = "/api/client-logs/bulk"
	testShutdownTimeout = 10 * time.Second
)

type receivedRequest struct {
	path      string
	secretKey string
}

// newClientURL returns the address that a client built with New sends its logs to. It queues no log,
// so the client sends nothing.
func newClientURL(t *testing.T, opts Options) string {
	t.Helper()

	client, err := New(opts)
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	shutdownClient(t, client)

	apiClient, ok := client.dispatcher.apiClient.(*ingestAPIClient)
	if !ok {
		t.Fatalf("expected *ingestAPIClient, got %T", client.dispatcher.apiClient)
	}
	return apiClient.url
}

func shutdownClient(t *testing.T, client *Client) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), testShutdownTimeout)
	defer cancel()
	if err := client.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}
}

func TestNewWithoutIngestAddressUsesTheCloud(t *testing.T) {
	url := newClientURL(t, Options{SecretKey: testSecretKey})

	if url != testCloudAddress+testBulkRoute {
		t.Fatalf("expected the cloud address, got %q", url)
	}
}

func TestNewUsesTheIngestAddress(t *testing.T) {
	tests := []struct {
		ingestAddress string
		bulkPath      string
		expectedURL   string
	}{
		{"https://logs.example.com", "", "https://logs.example.com/api/client-logs/bulk"},
		{"https://logs.example.com/", "", "https://logs.example.com/api/client-logs/bulk"},
		{"HTTPS://logs.example.com", "", "https://logs.example.com/api/client-logs/bulk"},
		{"https://logs.example.com:8443", "", "https://logs.example.com:8443/api/client-logs/bulk"},
		{"https://logs.example.com:65535", "", "https://logs.example.com:65535/api/client-logs/bulk"},
		{"https://10.0.0.5", "", "https://10.0.0.5/api/client-logs/bulk"},
		{"http://10.0.0.5:5010", "", "http://10.0.0.5:5010/api/client-logs/bulk"},
		{"http://log-server:5010", "", "http://log-server:5010/api/client-logs/bulk"},
		{"http://localhost:5010", "", "http://localhost:5010/api/client-logs/bulk"},
		{"http://[::1]:5010", "", "http://[::1]:5010/api/client-logs/bulk"},
		{testCloudAddress, "", testCloudAddress + testBulkRoute},
		{"https://logs.example.com", "/custom/bulk", "https://logs.example.com/custom/bulk"},
	}

	for _, test := range tests {
		t.Run(test.ingestAddress+test.bulkPath, func(t *testing.T) {
			url := newClientURL(t, Options{
				SecretKey:     testSecretKey,
				IngestAddress: &test.ingestAddress,
				BulkPath:      test.bulkPath,
			})

			if url != test.expectedURL {
				t.Fatalf("expected %q, got %q", test.expectedURL, url)
			}
		})
	}
}

func TestNewReturnsAnErrorForAnInvalidIngestAddress(t *testing.T) {
	ingestAddresses := []string{
		"",
		"   ",
		"logs.example.com",
		"10.0.0.5:5010",
		"localhost:5010",
		"/api",
		"//logs.example.com",
		"https://",
		"https://:8443",
		"https:logs.example.com",
		"https://logs.example.com:65536",
		"https://logs.example.com:port",
		"ftp://10.0.0.5",
		"wss://logs.example.com",
		"https://logs.example.com/ingest",
		"http://10.0.0.5:5010/ingest",
		"https://logs.example.com?source=app",
		"https://logs.example.com#logs",
		"https://user:password@logs.example.com",
		"http://pinqloq-external-api.pinqponq.io",
		"http://PINQLOQ-EXTERNAL-API.pinqponq.io",
		"HTTP://pinqloq-external-api.pinqponq.io",
		"http://pinqloq-external-api.pinqponq.io:8080",
	}

	for _, ingestAddress := range ingestAddresses {
		t.Run(ingestAddress, func(t *testing.T) {
			client, err := New(Options{SecretKey: testSecretKey, IngestAddress: &ingestAddress})

			if client != nil {
				shutdownClient(t, client)
				t.Fatal("expected no client")
			}
			if !errors.Is(err, errInvalidIngestAddress) {
				t.Fatalf("expected errInvalidIngestAddress, got %v", err)
			}
		})
	}
}

func TestNewKeepsTheCauseOfAParseErrorWithoutThePassword(t *testing.T) {
	ingestAddress := "https://user:made-up-password@logs example.com"

	_, err := New(Options{SecretKey: testSecretKey, IngestAddress: &ingestAddress})

	if err == nil || !strings.Contains(err.Error(), "invalid character") {
		t.Fatalf("expected the cause of the parse error, got %v", err)
	}
	if strings.Contains(err.Error(), "made-up-password") {
		t.Fatal("expected the error not to contain the password")
	}
}

func TestLogsAndTheSecretKeyGoToTheIngestAddress(t *testing.T) {
	received := make(chan receivedRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- receivedRequest{path: r.URL.Path, secretKey: r.Header.Get("X-Secret-Key")}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client, err := New(Options{SecretKey: testSecretKey, IngestAddress: &server.URL, BatchSize: 1})
	if err != nil {
		t.Fatalf("New failed: %v", err)
	}
	if _, err := client.Enqueue(LogEntry{Event: "test.event"}, nil, nil); err != nil {
		t.Fatalf("Enqueue failed: %v", err)
	}
	shutdownClient(t, client)

	select {
	case request := <-received:
		if request.path != testBulkRoute || request.secretKey != testSecretKey {
			t.Fatalf("unexpected request: %+v", request)
		}
	default:
		t.Fatal("expected the server to receive the log")
	}
}
