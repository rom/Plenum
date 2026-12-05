# syntax=docker/dockerfile:1
# Build: docker build -f deploy/docker/Dockerfile -t plenum .
ARG GO_VERSION=1.26
ARG NODE_VERSION=22

FROM node:${NODE_VERSION}-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN if [ -f package-lock.json ]; then npm ci --no-audit --no-fund; else npm install --no-audit --no-fund; fi
COPY web/ ./
# The picture library is shared with the server (internal/art).
COPY internal/art/ ../internal/art/
RUN npm run build

FROM golang:${GO_VERSION}-alpine AS build
ARG VERSION=dev
# Source commit and its time (SOURCE_DATE_EPOCH), shown by "plenum version".
# .git is not in the build context, so they are passed in (Makefile, CI).
ARG COMMIT=
ARG SOURCE_DATE_EPOCH=
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false \
      -ldflags "-s -w -buildid= -X main.version=${VERSION} -X github.com/rom/plenum/internal/buildinfo.Commit=${COMMIT} -X github.com/rom/plenum/internal/buildinfo.Date=${SOURCE_DATE_EPOCH}" \
      -o /out/plenum ./cmd/plenum \
 && mkdir -p /out/data

# Distroless static: CA certificates and tzdata, no shell, nonroot (65532).
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/plenum /usr/local/bin/plenum
COPY --from=build --chown=65532:65532 /out/data /var/lib/plenum
ENV PLENUM_CONFIG=/etc/plenum/plenum.yaml
WORKDIR /var/lib/plenum
USER 65532:65532
EXPOSE 8080
VOLUME ["/var/lib/plenum"]
HEALTHCHECK --interval=15s --timeout=4s --start-period=10s --retries=3 \
  CMD ["/usr/local/bin/plenum", "healthcheck", "-url", "http://127.0.0.1:8080/healthz"]
ENTRYPOINT ["/usr/local/bin/plenum"]
CMD ["serve"]
