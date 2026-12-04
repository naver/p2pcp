// p2pcp
// Copyright (c) 2023-present NAVER Corp.
// Apache-2.0

package main

import (
	"context"
	"testing"
)

func TestInitRequiresDstWithoutSrc(t *testing.T) {
	clearFlag()
	t.Cleanup(clearFlag)
	*flagPeerList = "127.0.0.1:1"

	var mainCtx MainContext
	err := mainCtx.Init(context.Background())
	if mainCtx.DownloadCancel != nil {
		mainCtx.DownloadCancel()
	}

	const want = "-dst is required unless -src is set"
	if err == nil || err.Error() != want {
		t.Fatalf("Init() error = %v, want %q", err, want)
	}
}
