# Build the manager binary
FROM golang:1.22-alpine AS builder

WORKDIR /workspace

# Copy the go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy the source code
COPY . .

# Build the manager binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -a -o manager main.go

# Use distroless as minimal base image
FROM gcr.io/distroless/static:nonroot

# Set the controller binary as the entrypoint
WORKDIR /
COPY --from=builder /workspace/manager .

USER nonroot:nonroot

ENTRYPOINT ["/manager"]
