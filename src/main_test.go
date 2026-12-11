// p2pcp
// Copyright (c) 2023-present NAVER Corp.
// Apache-2.0

package main

import (
	"context"
	"fmt"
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

func TestInitAcceptsWriteBufferSizeLimits(t *testing.T) {
	for _, size := range []int{1, constants.MaxChunkSize} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			clearFlag()
			t.Cleanup(clearFlag)
			*flagSrc = t.TempDir()
			*flagDst = t.TempDir()
			*flagWriteBufferSize = size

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

			if err != nil {
				t.Fatalf("Init() error = %v", err)
			}
		})
	}
}
