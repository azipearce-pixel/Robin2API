# Build Robin2API as a static Go binary.
FROM golang:1.25-alpine AS builder
WORKDIR /src

COPY go.mod ./
COPY . .

ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" \
    -o /out/robin2api ./cmd/robin2api

# Minimal runtime image. Add the application user to Render Secret Files group 1000,
# then drop privileges before starting Robin2API.
FROM alpine:3.22
RUN apk add --no-cache ca-certificates su-exec \
    && addgroup -S robin \
    && adduser -S -D -H -G robin robin \
    && addgroup -S -g 1000 rendersecrets \
    && adduser robin rendersecrets \
    && mkdir -p /var/data

COPY --from=builder /out/robin2api /usr/local/bin/robin2api
COPY docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod 0755 /usr/local/bin/robin2api /usr/local/bin/docker-entrypoint.sh

ENV ROBIN_HOST=0.0.0.0 \
    ROBIN_DATA_DIR=/var/data

EXPOSE 10000
ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
