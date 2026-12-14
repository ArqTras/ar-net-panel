# syntax=docker/dockerfile:1
# Ar-Net Control Panel — obraz serwera (multi-stage: Go build -> distroless/static, nonroot).
#
# BUILD_MODE=source       (domyślnie) kompilacja ze źródeł src/ (vendored, bez pobierania modułów)
# BUILD_MODE=prebuilt     użycie zweryfikowanej (sha256) binarki bin/arnet-server z paczki ZIP
# BUILD_TAG=production    (domyślnie) production build - blocks demo data
# BUILD_TAG=development   development build - allows demo data
ARG BUILD_MODE=source
ARG BUILD_TAG=production
ARG GO_IMAGE=golang:1.26-alpine
ARG RUNTIME_IMAGE=gcr.io/distroless/static-debian12:nonroot

FROM ${GO_IMAGE} AS build-source
WORKDIR /src
COPY src/server/ ./
ARG VERSION=dev
ARG BUILD_TAG=production
ENV CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOFLAGS=-mod=vendor GOTOOLCHAIN=local
# Pass BUILD_TAG as build tag to conditionally compile demo data logic
# Use build cache mount for faster rebuilds
RUN --mount=type=cache,target=/root/.cache/go-build \
    --mount=type=cache,target=/go/pkg/mod \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION} -X main.commit=docker-source" -tags "${BUILD_TAG}" -o /out/arnet-server ./cmd/arnet-server \
 && /out/arnet-server version

# Install UPX for binary compression
FROM ${GO_IMAGE} AS upx-builder
RUN apk add --no-cache upx

FROM scratch AS build-prebuilt
COPY bin/arnet-server /out/arnet-server

FROM build-${BUILD_MODE} AS artifact

# Compress binary with UPX if available (only for source builds)
FROM upx-builder AS compressor
COPY --from=artifact /out/arnet-server /arnet-server
RUN upx --best --lzma /arnet-server || true

FROM ${RUNTIME_IMAGE}
LABEL org.opencontainers.image.title="arnet-server" \
      org.opencontainers.image.vendor="Ar-Net" \
      org.opencontainers.image.description="Ar-Net Control Panel backend (F2: agent API + mTLS)"
COPY --from=compressor /arnet-server /arnet-server
USER 65532:65532
EXPOSE 8080 8081
HEALTHCHECK --interval=30s --timeout=5s --start-period=60s --retries=3 CMD ["/arnet-server", "healthcheck"]
ENTRYPOINT ["/arnet-server"]
CMD ["serve"]