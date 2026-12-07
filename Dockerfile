# Build stage
FROM golang:1.26-alpine AS builder

WORKDIR /app

# Copy go mod files to leverage layer caching
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy the rest of the source code
COPY . .

# Build a static binary
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /app/kubeprobes ./cmd/kubeprobes

# Final stage: distroless static carries CA certificates and a nonroot user
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /app/kubeprobes /usr/local/bin/kubeprobes

USER nonroot:nonroot

ENTRYPOINT ["kubeprobes"]

# The binary has no server to check, so a trivial exec is enough
HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 CMD ["kubeprobes", "version"]

CMD ["--help"]
