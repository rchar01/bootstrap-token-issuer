# syntax=docker/dockerfile:1.7

FROM golang:1.25 AS build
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

FROM gcr.io/distroless/static-debian13:nonroot
WORKDIR /
COPY --from=build /out/issuer /issuer
EXPOSE 8080
ENTRYPOINT ["/issuer"]
