# syntax=docker/dockerfile:1.7

FROM golang:1.26.5-trixie@sha256:4ee9ffa999b4583ce281939cdff828763083610292f252279a0cee77473bd9a7 AS source-build
WORKDIR /src
ENV CGO_ENABLED=0
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
	go mod download
COPY . .
ARG VERSION=dev
ARG GIT_COMMIT=unknown
ARG BUILD_DATE=unknown
RUN --mount=type=cache,target=/go/pkg/mod \
	--mount=type=cache,target=/root/.cache/go-build \
	go build \
	  -trimpath \
	  -ldflags="-s -w \
	    -X codeberg.org/rch/bootstrap-token-issuer/internal/version.Version=${VERSION} \
	    -X codeberg.org/rch/bootstrap-token-issuer/internal/version.GitCommit=${GIT_COMMIT} \
	    -X codeberg.org/rch/bootstrap-token-issuer/internal/version.BuildDate=${BUILD_DATE}" \
	  -o /out/issuer ./cmd/issuer

FROM gcr.io/distroless/static-debian13:nonroot@sha256:23795be0fe67b7d47d1ee62b19c7db750152db627d5bbfa31307e892a7575bec AS runtime-base
WORKDIR /
EXPOSE 8080
ENTRYPOINT ["/issuer"]

FROM runtime-base AS goreleaser-runtime
COPY issuer /issuer

FROM runtime-base AS source-runtime
COPY --from=source-build /out/issuer /issuer
