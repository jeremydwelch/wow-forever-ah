# One image with every Go binary; compose picks one per service with
# `command:` (PLAN.md, Architecture).
FROM golang:1.26.12-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...
# Writable data dirs, owned by nonroot so named volumes mounted there are too.
RUN mkdir -p /data/payloads

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /usr/local/bin/
COPY --from=build --chown=nonroot:nonroot /data /data
USER nonroot:nonroot
