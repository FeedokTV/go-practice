FROM golang:1.26 AS builder

WORKDIR /app

COPY app/cmd/main.go .

RUN go mod init app && \
    go mod tidy && \
    CGO_ENABLED=0 GOOS=linux go build -o service main.go

FROM scratch

WORKDIR /app
COPY --from=builder /app/service .

CMD ["./service"]