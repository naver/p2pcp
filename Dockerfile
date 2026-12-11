# =============================================================================
# Build stage
# =============================================================================
# Pinned to an alpine release because the binary statically links its musl, which NOTICE names by version.
FROM golang:1.27-alpine3.25 AS builder
RUN apk add --no-cache build-base make
WORKDIR /workspace
COPY Makefile VERSION ./
COPY src/ src/
ARG BUILD_VERSION=unknown
RUN make BUILD_VERSION=${BUILD_VERSION} BUILD_TAGS=netgo,osusergo,musl
COPY NOTICE ./
RUN musl=$(apk list -I musl | sed -n 's/^musl-\([^-]*\)-r[0-9]* .*/\1/p') && grep -qx "musl (${musl})" NOTICE || \
    { echo "NOTICE does not list musl (${musl}), the version linked into the binary."; exit 1; }

# =============================================================================
# Binary stage (make image-binary), the binary shipped in the release archives
# =============================================================================
FROM scratch AS binary
COPY --from=builder /workspace/p2pcp /

# =============================================================================
# Runtime stage
# =============================================================================
# Keep this stage last so a plain docker build produces the image.
FROM alpine:3.25@sha256:c0842bd71f735671dfed8716632d34c9774e108e836aaae37b7109f30ad238e1
COPY --from=builder /workspace/p2pcp /usr/bin/
COPY LICENSE NOTICE /usr/share/doc/p2pcp/
EXPOSE 10090
ENTRYPOINT ["p2pcp"]
