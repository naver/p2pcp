#!/usr/bin/env sh
# NOTICE generator. Unions dependencies across every target architecture we ship
# so no attribution is missed. go-licenses analyzes a single GOARCH per run, so we
# run it per arch and merge the results by module.
set -eu

# Architectures the image is published for. Keep in sync with the release pipeline platforms.
ARCHES="${ARCHES:-amd64 arm64}"
GO_LICENSES_VERSION="${GO_LICENSES_VERSION:-v1.6.0}"
GO="${GO:-go}"
# The musl the Dockerfile builder links statically. The image build fails if it differs.
MUSL_VERSION=1.2.6

cd "$(dirname "$0")/../src"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# Build go-licenses for the host architecture.
GOBIN="$TMP" "$GO" install "github.com/google/go-licenses@${GO_LICENSES_VERSION}"

# Collect dependencies per arch as CSV (Name,URL,License).
: > "$TMP/rows"
for arch in $ARCHES; do
	GOOS=linux GOARCH="$arch" CGO_ENABLED=1 "$TMP/go-licenses" csv ./... \
		--ignore github.com/naver/p2pcp >> "$TMP/rows" 2>/dev/null
done
sort -u "$TMP/rows" > "$TMP/union"

cat <<'EOF'
p2pcp
Copyright 2019-2026 NAVER Corp.

This product includes software developed at
NAVER Corp. (https://www.navercorp.com/).


-------------------------------------------------------------------------------
The following components are included in the p2pcp binary:
-------------------------------------------------------------------------------
EOF

awk -F',' '{ printf "\n%s\nLicensed under the %s License\n%s\n", $1, $3, $2 }' "$TMP/union"

cat <<'EOF'

facebook/zstd (statically linked via gozstd v1.23.2)
Dual-licensed under BSD-3-Clause OR GPLv2 (BSD-3-Clause selected)
https://github.com/facebook/zstd

EOF

cat <<EOF
musl (${MUSL_VERSION})
Licensed under the MIT License
https://git.musl-libc.org/cgit/musl/tree/COPYRIGHT?h=v${MUSL_VERSION}
EOF

cat <<'EOF'


-------------------------------------------------------------------------------
The following components are included in the container image
(ghcr.io/naver/p2pcp) in addition to the components listed above.
They are not part of the binary distribution.
-------------------------------------------------------------------------------

EOF

# Base image attribution, supplied by the open source review team. Replace this
# block verbatim when the base image changes; do not hand-edit individual entries.
cat <<'EOF'
Base Image

Image: alpine:3.25
Digest: sha256:c0842bd71f735671dfed8716632d34c9774e108e836aaae37b7109f30ad238e1
Download source: docker.io/library/alpine

The following components are included in this base image:

alpine-baselayout (3.8.0-r0)
Licensed under the GPL-2.0-only License
https://gitlab.alpinelinux.org/alpine/aports/-/tree/5b1304f9d08f9bd7f8780f7d0cf47f99518b6a65/main/alpine-baselayout

alpine-baselayout-data (3.8.0-r0)
Licensed under the GPL-2.0-only License
https://gitlab.alpinelinux.org/alpine/aports/-/tree/5b1304f9d08f9bd7f8780f7d0cf47f99518b6a65/main/alpine-baselayout

alpine-keys (2.6-r0)
Licensed under the MIT License
https://gitlab.alpinelinux.org/alpine/aports/-/tree/3.25-stable/main/alpine-keys

alpine-release (3.25.0-r0)
Licensed under the MIT License
https://gitlab.alpinelinux.org/alpine/aports/-/tree/9ab452d70bdd82da9bb573e02c95d5ef0ba45892/main/alpine-base

apk-tools (3.0.11-r0)
Licensed under the GPL-2.0-only License
https://gitlab.alpinelinux.org/alpine/apk-tools/-/tags/v3.0.11

libapk (3.0.11-r0)
Licensed under the GPL-2.0-only License
https://gitlab.alpinelinux.org/alpine/apk-tools/-/tags/v3.0.11

busybox (1.38.0-r9)
Licensed under the GPL-2.0-only License
https://gitlab.alpinelinux.org/alpine/aports/-/tree/670c4c332e98ff2e88db95867c088c82161d1cf5/main/busybox

busybox-binsh (1.38.0-r9)
Licensed under the GPL-2.0-only License
https://gitlab.alpinelinux.org/alpine/aports/-/tree/670c4c332e98ff2e88db95867c088c82161d1cf5/main/busybox

ssl_client (1.38.0-r9)
Licensed under the GPL-2.0-only License
https://gitlab.alpinelinux.org/alpine/aports/-/tree/670c4c332e98ff2e88db95867c088c82161d1cf5/main/busybox

ca-certificates-bundle (20261020-r0)
Licensed under MPL-2.0 AND MIT
https://gitlab.alpinelinux.org/alpine/aports/-/tree/1c5642bff0a86736a8ae3a78f13977867add64ff/main/ca-certificates

libcrypto3 (3.5.10-r0)
Licensed under the Apache-2.0 License
https://gitlab.alpinelinux.org/alpine/aports/-/tree/50ad5d792191f346db948d0ca6614c561e3d3b4b/main/openssl

libssl3 (3.5.10-r0)
Licensed under the Apache-2.0 License
https://gitlab.alpinelinux.org/alpine/aports/-/tree/50ad5d792191f346db948d0ca6614c561e3d3b4b/main/openssl

musl (1.2.6-r7)
Licensed under the MIT License
https://gitlab.alpinelinux.org/alpine/aports/-/tree/68e3a21a1aa6cc7d2b493f6dcf2e3489d85bccac/main/musl

musl-utils (1.2.6-r7)
Licensed under MIT AND BSD-2-Clause AND GPL-2.0-or-later
https://gitlab.alpinelinux.org/alpine/aports/-/tree/68e3a21a1aa6cc7d2b493f6dcf2e3489d85bccac/main/musl

scanelf (1.3.11-r0)
Licensed under the GPL-2.0-only License
https://gitlab.alpinelinux.org/alpine/aports/-/tree/b52be3442ea62ff9338745ccac4792fd4c57ab46/main/pax-utils

zlib (1.4-r0)
Licensed under the Zlib License
https://gitlab.alpinelinux.org/alpine/aports/-/tree/b2950bb0ed4be3c96c018350a4d1848316bf211c/main/zlib
EOF
