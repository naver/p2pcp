// p2pcp
// Copyright (c) 2023-present NAVER Corp.
// Apache-2.0

package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/naver/p2pcp/constants"
)

func TestInitRequiresDstWithoutSrc(t *testing.T) {
	clearFlag()
	t.Cleanup(clearFlag)
	*flagPeerList = "127.0.0.1:1"
	// If the -dst check is missing, Init waits for a peer, so keep that wait short.
	*flagPeerWaitTimeout = 100 * time.Millisecond

	var mainCtx MainContext
	err := mainCtx.Init(context.Background())
	t.Cleanup(func() {
		if mainCtx.DownloadCancel != nil {
			mainCtx.DownloadCancel()
		}
	})

	const want = "-dst is required unless -src is set"
	if err == nil || err.Error() != want {
		t.Fatalf("Init() error = %v, want %q", err, want)
	}
}

func TestInitRejectsInvalidWriteBufferSize(t *testing.T) {
	for _, size := range []int{0, -1, constants.MaxChunkSize + 1} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			clearFlag()
			t.Cleanup(clearFlag)
			*flagDst = t.TempDir()
			*flagWriteBufferSize = size
			*flagPeerList = "127.0.0.1:1"
			// If the check is missing, Init waits for a peer, so keep that wait short.
			*flagPeerWaitTimeout = 100 * time.Millisecond

			var mainCtx MainContext
			err := mainCtx.Init(context.Background())
			t.Cleanup(func() {
				if mainCtx.DownloadCancel != nil {
					mainCtx.DownloadCancel()
				}
			})

			want := fmt.Sprintf("invalid write buffer size parameter (%d)", size)
			if err == nil || err.Error() != want {
				t.Fatalf("Init() error = %v, want %q", err, want)
			}
		})
	}
}

func TestWaitHostURL(t *testing.T) {
	tests := []struct {
		name    string
		host    string
		want    string
		wantErr bool
	}{
		{name: "host port", host: "127.0.0.1:10090", want: "http://127.0.0.1:10090/completed"},
		{name: "bracketed ipv6", host: "[ff01::2]:10090", want: "http://[ff01::2]:10090/completed"},
		{name: "unbracketed ipv6", host: "ff01::2:10090", wantErr: true},
		{name: "non-numeric port", host: "host:abc", wantErr: true},
		{name: "no host", host: "/x", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := waitHostURL(tt.host)
			if tt.wantErr {
				if err == nil || !strings.HasPrefix(err.Error(), "invalid -wait-host: ") {
					t.Fatalf("waitHostURL(%q) = %q, %v, want an invalid -wait-host error", tt.host, got, err)
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("waitHostURL(%q) = %q, %v, want %q", tt.host, got, err, tt.want)
			}
		})
	}
}
