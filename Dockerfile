# syntax=docker/dockerfile:1
# --- Web UI ---
FROM node:22-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npx vite build --outDir /out/dist --emptyOutDir

# --- Server ---
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /out/dist ./internal/webui/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -buildvcs=false \
      -ldflags "-s -w -X github.com/rom/plenum/internal/version.Version=${VERSION}" \
      -o /out/plenum ./cmd/plenum

# --- Runtime: distroless, non-root, no shell ---
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/plenum /usr/local/bin/plenum
COPY config/plenum.docker.yaml /etc/plenum/plenum.yaml
USER 65532:65532
EXPOSE 8080
VOLUME ["/var/lib/plenum"]
HEALTHCHECK NONE
ENTRYPOINT ["/usr/local/bin/plenum"]
CMD ["serve", "-config", "/etc/plenum/plenum.yaml"]
