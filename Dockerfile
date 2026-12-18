FROM golang:1.27-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /msc4604-bot .

FROM alpine:3.23
RUN apk add --no-cache ca-certificates tzdata \
	&& adduser -D -H -u 1337 bot \
	&& mkdir -p /data \
	&& chown bot:bot /data
COPY --from=builder /msc4604-bot /usr/local/bin/msc4604-bot
USER bot
WORKDIR /data
VOLUME /data
ENTRYPOINT ["/usr/local/bin/msc4604-bot"]
CMD ["-config", "/config/config.yaml"]
