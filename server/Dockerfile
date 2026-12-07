FROM golang:1.26 AS builder
WORKDIR /src
COPY go.mod go.sum ./
COPY vendor ./vendor
COPY . .
RUN CGO_ENABLED=0 go build -mod=vendor -trimpath -o /noti ./cmd/noti && mkdir -p /workdir
FROM scratch
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /noti /noti
COPY --from=builder --chown=65534:65534 /workdir /workdir
WORKDIR /workdir
USER 65534:65534
ENTRYPOINT ["/noti"]
