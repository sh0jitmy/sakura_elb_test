# syntax=docker/dockerfile:1
FROM golang:alpine AS builder

WORKDIR /app

RUN apk add --no-cache git ca-certificates

ENV GOTOOLCHAIN=auto

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-w -s" -o /app/bin/sakura-elb-test ./cmd/sakura-elb-test

# Runtime container
FROM alpine:latest

RUN apk add --no-cache ca-certificates tzdata

WORKDIR /app

COPY --from=builder /app/bin/sakura-elb-test /usr/local/bin/sakura-elb-test

ENTRYPOINT ["/usr/local/bin/sakura-elb-test"]
CMD ["--help"]
