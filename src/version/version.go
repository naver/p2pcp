// p2pcp
// Copyright (c) 2023-present NAVER Corp.
// Apache-2.0

package version

import "fmt"

// Variables are set during build. See Makefile for details.
var MajorVersion string
var MinorVersion string
var PatchVersion string
var BuildVersion string

func GetVersion() string {
	return fmt.Sprintf("p2pcp-%s.%s.%s+%s", MajorVersion, MinorVersion, PatchVersion, BuildVersion)
}

func UserAgent() string {
	// Builds without -ldflags leave the version empty; a product without a version is still valid.
	if MajorVersion == "" || MinorVersion == "" || PatchVersion == "" {
		return "p2pcp (https://github.com/naver/p2pcp)"
	}
	return fmt.Sprintf("p2pcp/%s.%s.%s (https://github.com/naver/p2pcp)", MajorVersion, MinorVersion, PatchVersion)
}
