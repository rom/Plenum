# syntax=docker/dockerfile:1
# Load generator image (only cmd/plenum-loadtest):
#   docker build -f deploy/kubernetes/loadtest/Dockerfile -t <registry>/plenum-loadtest .
ARG GO_VERSION=1.26

FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/plenum-loadtest ./cmd/plenum-loadtest
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o /out/plenum-loadtest ./cmd/plenum-loadtest

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/plenum-loadtest /usr/local/bin/plenum-loadtest
USER 65532:65532
ENTRYPOINT ["/usr/local/bin/plenum-loadtest"]
