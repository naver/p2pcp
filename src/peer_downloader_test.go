// p2pcp
// Copyright (c) 2023-present NAVER Corp.
// Apache-2.0

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	p2pcpHttp "github.com/naver/p2pcp/http"
)

func TestPeerDownloader_RequestDownload_ClosesResponseWithInvalidDigest(t *testing.T) {
	closed := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write([]byte("chunk"))
		w.(http.Flusher).Flush()
		// Keep the response open so the context ends only when the client closes the connection.
		<-r.Context().Done()
		close(closed)
	}))
	defer server.Close()

	downloader := &PeerDownloader{
		Host:       strings.TrimPrefix(server.URL, "http://"),
		HttpClient: p2pcpHttp.NewHttpClient(1),
	}

	_, reader, err := downloader.RequestDownload(0, true)
	if reader != nil {
		defer reader.Close()
		t.Error("Expected no reader with the error")
	}
	if err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("Expected a digest error, got %v", err)
	}

	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Error("Expected the response to be closed")
	}
}
