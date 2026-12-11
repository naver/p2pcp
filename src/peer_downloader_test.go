// p2pcp
// Copyright (c) 2023-present NAVER Corp.
// Apache-2.0

package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	p2pcpHttp "github.com/naver/p2pcp/http"
)

func TestPeerDownloader_SendsFilesPerChunk(t *testing.T) {
	original := *flagMaxFileCountPerChunk
	*flagMaxFileCountPerChunk = 9999
	defer func() { *flagMaxFileCountPerChunk = original }()

	var mu sync.Mutex
	received := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		received[r.URL.Path] = r.Header.Get(p2pcpHttp.FilesPerChunkHeader)
		mu.Unlock()
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	downloader := &PeerDownloader{
		Host:       strings.TrimPrefix(server.URL, "http://"),
		HttpClient: p2pcpHttp.NewHttpClient(2),
	}
	downloader.verifyChecksum()
	downloader.RequestDownload(0, false)
	downloader.RequestDownload(1, true)

	mu.Lock()
	defer mu.Unlock()
	for _, path := range []string{"/manifest/checksum", "/chunk/0", "/chunk/1"} {
		if received[path] != "9999" {
			t.Errorf("%s: expected %s 9999, got %q", path, p2pcpHttp.FilesPerChunkHeader, received[path])
		}
	}
}
