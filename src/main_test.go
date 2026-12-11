// p2pcp
// Copyright (c) 2023-present NAVER Corp.
// Apache-2.0

package main

import (
	"context"
	"fmt"
	"testing"
	"time"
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

func TestInitConcurrencyLimits(t *testing.T) {
	tests := []struct {
		peer, local int
		wantErr     string
	}{
		{peer: 1024, local: 1024},
		{peer: 1025, local: 1, wantErr: "invalid concurrent download jobs parameter (1025)"},
		{peer: 2, local: 1025, wantErr: "invalid concurrent download jobs parameter (1025)"},
		{peer: 0, local: 1, wantErr: "invalid concurrent download jobs parameter (0)"},
		{peer: 2, local: 0, wantErr: "invalid concurrent download jobs parameter (0)"},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("peer=%d,local=%d", tt.peer, tt.local), func(t *testing.T) {
			clearFlag()
			t.Cleanup(clearFlag)
			*flagSrc = t.TempDir()
			*flagDst = t.TempDir()
			*flagPeerNumConcurrent = tt.peer
			*flagLocalNumConcurrent = tt.local

			var mainCtx MainContext
			err := mainCtx.Init(context.Background())
			t.Cleanup(func() {
				if mainCtx.Command != nil {
					mainCtx.Command.Stop()
				}
				if mainCtx.DownloadCancel != nil {
					mainCtx.DownloadCancel()
				}
			})

			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if gotErr != tt.wantErr {
				t.Fatalf("Init() error = %q, want %q", gotErr, tt.wantErr)
			}
		})
	}
}
