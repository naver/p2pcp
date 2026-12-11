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

func TestInitRejectsNonPositiveFilesPerChunk(t *testing.T) {
	for _, value := range []int{0, -1} {
		clearFlag()
		t.Cleanup(clearFlag)
		*flagDst = t.TempDir()
		*flagPeerList = "127.0.0.1:1"
		// If the check is missing, Init waits for a peer, so keep that wait short.
		*flagPeerWaitTimeout = 100 * time.Millisecond
		*flagMaxFileCountPerChunk = value

		var mainCtx MainContext
		err := mainCtx.Init(context.Background())
		if mainCtx.DownloadCancel != nil {
			mainCtx.DownloadCancel()
		}

		want := fmt.Sprintf("invalid files per chunk parameter (%d)", value)
		if err == nil || err.Error() != want {
			t.Errorf("Init() with %d: error = %v, want %q", value, err, want)
		}
	}
}
