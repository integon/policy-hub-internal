# Build stage
FROM golang:1.27.4-alpine3.24 AS builder

WORKDIR /app

# Download dependencies first (better layer caching)
COPY go.mod ./
RUN go mod download

# Copy source code
COPY . .

# Build binary
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o app ./cmd/policy-hub/main.go

# Runtime stage
FROM scratch

COPY --from=builder /app/app /app

COPY ./policies /policies

EXPOSE 8080

USER 10001:10001

ENTRYPOINT ["/app"]
