# CId - CI Daemon

CId is a proxy service for Bazel build/test results designed for CI environments. It provides caching, queueing, and distributed execution of Bazel commands across multiple projects and commits.

## Architecture

CId follows a microservices architecture with the following components:

- **API Service**: Serves external requests via gRPC (and optionally REST)
- **Cache**: Stores execution results and state (Redis or filesystem)
- **Message Queue**: Distributes work to workers (RabbitMQ or filesystem)
- **Source Service**: Manages repository cloning and fetching (to be implemented)
- **Workers**: Execute Bazel commands (to be implemented)

## Current Status

**Implemented:**
- ✅ API Service with gRPC support
- ✅ Core service logic (exec, cancel, poll, wait)
- ✅ Cache interface with in-memory fake implementation
- ✅ Message queue interface with in-memory fake implementation
- ✅ Protocol Buffers definitions
- ✅ Unit tests

**To be implemented:**
- ⏳ REST API support (via gRPC-Gateway)
- ⏳ Redis cache backend
- ⏳ RabbitMQ queue backend
- ⏳ Filesystem cache/queue backends
- ⏳ Source Service
- ⏳ Workers
- ⏳ Kubernetes deployment configs

## Building

```bash
# Install dependencies
go mod tidy

# Generate protobuf code (if proto files change)
protoc --go_out=. --go_opt=paths=source_relative \
  --go-grpc_out=. --go-grpc_opt=paths=source_relative \
  proto/cid.proto

# Run tests
make test
# or
go test -v ./...

# Build binary
make build
# or
go build -o bin/api-service ./cmd/api-service
```

## Running

```bash
# Run with default settings (port 8080)
./bin/api-service

# Run with custom port
./bin/api-service -port 9000

# Enable per-project queues
./bin/api-service -per-project-queues
```

## API

The service exposes a gRPC API defined in `proto/cid.proto`:

### Exec
Execute Bazel commands for a project at a specific commit. Returns cached results if available, or schedules new executions.

### Cancel
Cancel running executions by their execution IDs.

### Poll
Poll for execution status and results.

### Wait (streaming)
Stream execution status updates until completion.

## Testing

You can test the gRPC API using `grpcurl`:

```bash
# Start the server
./bin/api-service

# List available services
grpcurl -plaintext localhost:8080 list

# Execute a build command
grpcurl -plaintext -d '{
  "project": "my-project",
  "commit": "abc123",
  "commands": [{
    "type": "COMMAND_TYPE_BUILD",
    "targets": ["//..."]
  }]
}' localhost:8080 cid.v1.CIdAPI/Exec
```

## Development

The project follows standard Go project layout:

- `cmd/`: Command-line applications
- `pkg/`: Public libraries
- `proto/`: Protocol Buffer definitions
- `internal/`: Private application code (to be added)

### Adding New Backends

To add a new cache or queue backend:

1. Implement the `cache.Cache` or `queue.Queue` interface
2. Add configuration options to the main command
3. Update the service initialization in `cmd/api-service/main.go`

## License

[To be determined]
