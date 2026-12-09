FROM golang:1.26 AS builder
WORKDIR /app

COPY main.go .

RUN go mod init app && \
    go mod tidy && \
    CGO_ENABLED=0 GOOS=linux go build -o server main.go

FROM scratch

WORKDIR /app
COPY --from=builder /app/server .

CMD ["./server"]