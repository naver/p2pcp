// p2pcp
// Copyright (c) 2023-present NAVER Corp.
// Apache-2.0

package main

import (
	"context"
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
