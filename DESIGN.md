# CId Detailed Design Document

## Table of Contents
1. [System Overview](#system-overview)
2. [Architecture Diagrams](#architecture-diagrams)
3. [Component Design](#component-design)
4. [Data Flow](#data-flow)
5. [API Specifications](#api-specifications)
6. [Storage Schemas](#storage-schemas)
7. [Deployment Architecture](#deployment-architecture)

## System Overview

CId (CI daemon) is a distributed proxy service for Bazel build/test results designed for CI environments. It provides intelligent caching, work queuing, and distributed execution of Bazel commands across multiple projects and commits.

### Key Features
- **Dual API Surface**: Both gRPC and REST endpoints
- **Smart Caching**: Automatic deduplication of (project, commit, command) executions
- **Distributed Execution**: Multiple workers processing jobs in parallel
- **Source Management**: Coordinated repository cloning and fetching
- **Pluggable Backends**: Support for production (Redis/RabbitMQ) and filesystem-based backends
- **Per-Project Isolation**: Dedicated queues and workers per project

## Architecture Diagrams

### High-Level System Architecture

```
┌─────────────────────────────────────────────────────────────────────┐
│                         Client Applications                          │
│                    (CI pipelines, developers)                        │
└──────────────┬──────────────────────────────────┬───────────────────┘
               │                                   │
               │ gRPC                              │ REST/HTTP
               │                                   │
       ┌───────▼─────────┐                ┌───────▼─────────┐
       │   gRPC API      │                │    REST API     │
       │    Service      │                │    Service      │
       └───────┬─────────┘                └───────┬─────────┘
               │                                   │
               └───────────────┬───────────────────┘
                               │
                    ┌──────────▼──────────┐
                    │   Cache Layer       │
                    │   (Redis/Files)     │
                    └──────────┬──────────┘
                               │
               ┌───────────────┼───────────────┐
               │               │               │
        ┌──────▼──────┐ ┌─────▼─────┐  ┌─────▼──────┐
        │   Message   │ │  Source   │  │  Workers   │
        │    Queue    │ │  Service  │  │   Pool     │
        │ (RabbitMQ/  │ │ (Gossip)  │  │            │
        │   Files)    │ └─────┬─────┘  └─────┬──────┘
        └──────┬──────┘       │              │
               │              │              │
               └──────────────┼──────────────┘
                              │
                    ┌─────────▼──────────┐
                    │  Source Repos      │
                    │  (Git clones)      │
                    └────────────────────┘
```

### Component Interaction Flow

```
┌──────────┐
│  Client  │
└────┬─────┘
     │
     │ 1. exec(project, commit, commands)
     │
     ▼
┌─────────────────┐
│   API Service   │
└────┬────────────┘
     │
     │ 2. Check cache
     │
     ▼
┌─────────────────┐
│     Cache       │───────────┐
└────┬────────────┘           │ Cache hit: return results
     │                        │
     │ Cache miss             │
     │                        │
     ▼                        │
┌─────────────────┐           │
│  Message Queue  │           │
└────┬────────────┘           │
     │                        │
     │ 3. Enqueue work        │
     │                        │
     ▼                        │
┌─────────────────┐           │
│     Worker      │           │
└────┬────────────┘           │
     │                        │
     │ 4. Dequeue work        │
     │                        │
     ▼                        │
┌─────────────────┐           │
│ Source Service  │           │
└────┬────────────┘           │
     │                        │
     │ 5. fetch(project,      │
     │    commit)             │
     │                        │
     ▼                        │
┌─────────────────┐           │
│  Git Repos      │           │
└────┬────────────┘           │
     │                        │
     │ 6. Clone/checkout      │
     │                        │
     ▼                        │
┌─────────────────┐           │
│  Run Bazel      │           │
│   Command       │           │
└────┬────────────┘           │
     │                        │
     │ 7. Update cache        │
     │                        │
     ▼                        │
┌─────────────────┐           │
│     Cache       │◄──────────┘
│  (with results) │
└─────────────────┘
```

### Data Flow for Different Operations

#### exec Operation
```
┌────────┐    exec request    ┌─────────┐
│ Client │───────────────────>│   API   │
└────────┘                     └────┬────┘
                                    │
                              Check cache
                                    │
                     ┌──────────────┴──────────────┐
                     │                             │
              Cache Hit                       Cache Miss
                     │                             │
              ┌──────▼──────┐            ┌─────────▼────────┐
              │   Return    │            │  Create exec_id  │
              │   cached    │            │  Enqueue work    │
              │   results   │            │  Update cache    │
              └─────────────┘            └─────────┬────────┘
                                                   │
                                         ┌─────────▼────────┐
                                         │  Return exec_id  │
                                         └──────────────────┘
```

#### poll Operation
```
┌────────┐   poll([exec_ids])  ┌─────────┐
│ Client │────────────────────>│   API   │
└────────┘                      └────┬────┘
                                     │
                              Lookup exec_ids
                                     │
                                ┌────▼────┐
                                │  Cache  │
                                └────┬────┘
                                     │
                       ┌─────────────┴─────────────┐
                       │                           │
                  Finished                    Not Finished
                       │                           │
               ┌───────▼────────┐          ┌──────▼──────┐
               │ Return results │          │Return empty │
               └────────────────┘          └─────────────┘
```

#### wait Operation (gRPC Streaming)
```
┌────────┐   wait(exec_id)    ┌─────────┐
│ Client │───────────────────>│   API   │
└───┬────┘                     └────┬────┘
    │                               │
    │                         Lookup exec_id
    │                               │
    │                          ┌────▼────┐
    │                          │  Cache  │
    │                          └────┬────┘
    │                               │
    │                    Get worker connection
    │                               │
    │                          ┌────▼────┐
    │<─────stream results──────│ Worker  │
    │                          └─────────┘
    │
    │ (continues until complete)
```

#### cancel Operation
```
┌────────┐  cancel([exec_ids]) ┌─────────┐
│ Client │────────────────────>│   API   │
└────────┘                      └────┬────┘
                                     │
                              Lookup exec_ids
                                     │
                                ┌────▼────┐
                                │  Cache  │
                                └────┬────┘
                                     │
                          Get active workers
                                     │
                           ┌─────────▼─────────┐
                           │  Send cancel to   │
                           │  each worker via  │
                           │  worker-specific  │
                           │    channel        │
                           └───────────────────┘
```

## Component Design

### 1. API Service

#### Responsibilities
- Serve external gRPC and REST API requests
- Validate incoming requests
- Check cache for existing results
- Enqueue new work to message queue
- Coordinate cancellations
- Stream results for wait operations

#### Internal Structure
```
┌────────────────────────────────────────┐
│           API Service                  │
├────────────────────────────────────────┤
│  ┌──────────────────────────────────┐  │
│  │     Request Handlers             │  │
│  │  - execHandler                   │  │
│  │  - cancelHandler                 │  │
│  │  - pollHandler                   │  │
│  │  - waitHandler (gRPC only)       │  │
│  └──────────┬───────────────────────┘  │
│             │                           │
│  ┌──────────▼───────────────────────┐  │
│  │     Cache Client                 │  │
│  │  - Get/Set results               │  │
│  │  - Get/Set execution state       │  │
│  │  - Get/Set active mappings       │  │
│  └──────────┬───────────────────────┘  │
│             │                           │
│  ┌──────────▼───────────────────────┐  │
│  │     Queue Client                 │  │
│  │  - Enqueue work                  │  │
│  └──────────────────────────────────┘  │
│                                         │
│  ┌──────────────────────────────────┐  │
│  │     Config Manager               │  │
│  │  - Project configs               │  │
│  │  - Queue mappings                │  │
│  └──────────────────────────────────┘  │
└────────────────────────────────────────┘
```

#### Key Algorithms

**exec Handler Logic**:
```
for each command in request.commands:
    cache_key = (project, commit, command)

    // Check if already finished
    result = cache.GetResult(cache_key)
    if result != nil:
        response.add(CachedResult{command, result})
        continue

    // Check if already running
    exec_id = cache.GetActiveExecution(cache_key)
    if exec_id != nil:
        response.add(RunningExecution{command, exec_id})
        continue

    // Schedule new execution
    exec_id = generateExecutionID()
    cache.SetActiveExecution(cache_key, exec_id)
    cache.SetExecutionState(exec_id, PENDING)

    work_item = WorkItem{
        execution_id: exec_id,
        project: project,
        commit: commit,
        command: command
    }
    queue.Enqueue(project, work_item)

    response.add(RunningExecution{command, exec_id})

return response
```

### 2. Cache

#### Data Model

**Results Cache**:
```
Key: hash(project, commit, command)
Value: {
    exit_code: int
    stdout: string
    stderr: string
    duration_ms: int64
    timestamp: timestamp
    worker_id: string
}
TTL: configurable (default: 30 days)
```

**Active Executions Mapping**:
```
Key: hash(project, commit, command)
Value: execution_id (string)
TTL: 24 hours
```

**Execution State**:
```
Key: execution_id
Value: {
    state: enum(PENDING, RUNNING, FINISHED, CANCELLED, FAILED)
    project: string
    commit: string
    command: Command
    worker_id: string (if RUNNING)
    worker_address: string (if RUNNING, for streaming)
    enqueued_at: timestamp
    started_at: timestamp (if RUNNING)
    finished_at: timestamp (if FINISHED/CANCELLED/FAILED)
    result: Result (if FINISHED/FAILED)
}
TTL: 7 days
```

#### Backend Implementations

**Redis Backend**:
- Use Redis hashes for structured data
- Use Redis TTL for automatic cleanup
- Use Redis pub/sub for real-time updates (wait operation)
- Connection pooling for performance

**Filesystem Backend**:
- Directory structure: `cache/results/`, `cache/active/`, `cache/executions/`
- JSON files for each entry
- Atomic file operations using temp files + rename
- Background cleanup process for expired entries
- File locking for concurrent access

### 3. Message Queue

#### Queue Structure

**Work Item Format**:
```json
{
  "execution_id": "exec_abc123",
  "project": "my-project",
  "commit": "a1b2c3d4e5f6",
  "command": {
    "type": "build|test",
    "options": ["--config=ci", "--verbose_failures"],
    "targets": ["//pkg/...", "//cmd/..."]
  },
  "enqueued_at": "2025-10-25T10:30:00Z"
}
```

#### Backend Implementations

**RabbitMQ Backend**:
- One exchange per project (or single shared exchange)
- Durable queues for reliability
- Message persistence enabled
- Fair dispatch (prefetch_count=1)
- Dead letter queue for failed messages
- Message TTL for cleanup

**Filesystem Backend**:
```
queues/
├── project1/
│   ├── inbox/              # New messages from API
│   │   ├── msg_001.json
│   │   └── msg_002.json
│   ├── processing/         # Messages being processed
│   │   └── worker1/
│   │       └── msg_001.json
│   └── failed/             # Failed messages
│       └── msg_003.json
└── project2/
    └── ...
```

**Filesystem Queue Algorithm**:
```
// Enqueue (API Service)
1. Write message to temp file
2. Atomic rename to inbox/msg_<timestamp>_<uuid>.json

// Dequeue (Worker)
1. List files in inbox/
2. Sort by timestamp (FIFO)
3. For oldest file:
   a. Try atomic rename to processing/<worker_id>/
   b. If success: process message
   c. If fail: file taken by another worker, try next
4. If inbox empty: sleep and retry

// Complete (Worker)
1. Delete file from processing/<worker_id>/

// Fail (Worker)
1. Atomic rename to failed/
```

### 4. Source Service

#### Responsibilities
- Manage git repository clones for all projects
- Fetch specific commits on demand
- Coordinate fetches across multiple replicas using gossip
- Provide local git URLs for workers to clone from

#### Internal Structure
```
┌────────────────────────────────────────┐
│        Source Service                  │
├────────────────────────────────────────┤
│  ┌──────────────────────────────────┐  │
│  │     Fetch API Handler            │  │
│  │  - fetch(project, commit)        │  │
│  └──────────┬───────────────────────┘  │
│             │                           │
│  ┌──────────▼───────────────────────┐  │
│  │     Repository Manager           │  │
│  │  - Clone/fetch operations        │  │
│  │  - Commit verification           │  │
│  │  - Git credential management     │  │
│  └──────────┬───────────────────────┘  │
│             │                           │
│  ┌──────────▼───────────────────────┐  │
│  │     Gossip Protocol              │  │
│  │  - Peer discovery                │  │
│  │  - Fetch notification            │  │
│  │  - State synchronization         │  │
│  └──────────────────────────────────┘  │
│                                         │
│  ┌──────────────────────────────────┐  │
│  │     Local Repositories           │  │
│  │  /repos/project1/.git            │  │
│  │  /repos/project2/.git            │  │
│  └──────────────────────────────────┘  │
└────────────────────────────────────────┘
```

#### Fetch Algorithm
```
func Fetch(project, commit):
    repo = getOrCreateRepo(project)

    // Check if commit already exists locally
    if repo.hasCommit(commit):
        return success

    // Check with peers via gossip
    peers = gossip.getPeersWithCommit(project, commit)
    if len(peers) > 0:
        // Fetch from peer (faster)
        peer = selectClosestPeer(peers)
        repo.fetchFromPeer(peer, commit)
        gossip.notifyFetchComplete(project, commit)
        return success

    // Fetch from source of truth
    repo.fetchFromOrigin(commit)
    gossip.notifyFetchComplete(project, commit)
    return success
```

#### Gossip Protocol

**State Shared**:
- Available commits per project
- Peer health status
- Fetch operations in progress

**Message Types**:
- `COMMIT_AVAILABLE`: Notify peers of newly fetched commit
- `PEER_HEALTH`: Periodic health check
- `FETCH_IN_PROGRESS`: Coordinate to avoid duplicate fetches

**Protocol**:
- UDP-based for efficiency
- Periodic full state exchange (every 30s)
- Event-driven updates for new fetches
- Configurable peer list or automatic discovery

### 5. Workers

#### Responsibilities
- Pull work items from message queue
- Request Source Service to fetch required commits
- Clone/checkout repositories locally
- Execute Bazel commands
- Stream output (for wait operations)
- Update cache with results
- Handle cancellations

#### Internal Structure
```
┌────────────────────────────────────────┐
│            Worker                      │
├────────────────────────────────────────┤
│  ┌──────────────────────────────────┐  │
│  │     Work Loop                    │  │
│  │  - Dequeue from queue            │  │
│  │  - Process work item             │  │
│  └──────────┬───────────────────────┘  │
│             │                           │
│  ┌──────────▼───────────────────────┐  │
│  │     Source Client                │  │
│  │  - Call Source.fetch()           │  │
│  └──────────┬───────────────────────┘  │
│             │                           │
│  ┌──────────▼───────────────────────┐  │
│  │     Repository Manager           │  │
│  │  - Clone from Source Service     │  │
│  │  - Checkout specific commit      │  │
│  └──────────┬───────────────────────┘  │
│             │                           │
│  ┌──────────▼───────────────────────┐  │
│  │     Bazel Executor               │  │
│  │  - Run bazel build/test          │  │
│  │  - Capture output                │  │
│  │  - Handle cancellation           │  │
│  └──────────┬───────────────────────┘  │
│             │                           │
│  ┌──────────▼───────────────────────┐  │
│  │     Cache Client                 │  │
│  │  - Update execution state        │  │
│  │  - Store results                 │  │
│  └──────────────────────────────────┘  │
│                                         │
│  ┌──────────────────────────────────┐  │
│  │     bb-clientd (optional)        │  │
│  │  - Remote execution proxy        │  │
│  └──────────────────────────────────┘  │
└────────────────────────────────────────┘
```

#### Work Processing Algorithm
```
func ProcessWork():
    while true:
        work_item = queue.Dequeue()
        if work_item == nil:
            sleep(1s)
            continue

        exec_id = work_item.execution_id

        // Update state to RUNNING
        cache.SetExecutionState(exec_id, RUNNING, worker_id, worker_address)

        // Fetch source
        err = sourceService.Fetch(work_item.project, work_item.commit)
        if err != nil:
            cache.SetExecutionFailed(exec_id, err)
            continue

        // Clone/checkout
        workspace = prepareWorkspace(work_item.project, work_item.commit)

        // Run bazel
        bazel_cmd = buildBazelCommand(work_item.command)
        result = runBazelWithTimeout(bazel_cmd, workspace)

        // Store result
        cache.SetResult(work_item.project, work_item.commit,
                       work_item.command, result)
        cache.SetExecutionState(exec_id, FINISHED)
        cache.RemoveActiveExecution(work_item.project, work_item.commit,
                                   work_item.command)
```

#### Cancellation Handling
```
func HandleCancellation(exec_id):
    // Worker subscribes to cancellation events for its executions
    cancel_channel = cache.SubscribeToCancellations(exec_id)

    go func():
        <-cancel_channel
        killBazelProcess()
        cache.SetExecutionState(exec_id, CANCELLED)
        cache.RemoveActiveExecution(...)
```

#### bb-clientd Integration

For projects with Remote Execution configured:
- Worker runs dedicated `bb-clientd` process
- Configure Bazel to use local `bb-clientd` as RE endpoint
- `bb-clientd` proxies to actual RE backend
- Provides additional caching and optimization

## API Specifications

### gRPC API

**Service Definition** (proto):
```protobuf
service CId {
  rpc Exec(ExecRequest) returns (ExecResponse);
  rpc Cancel(CancelRequest) returns (CancelResponse);
  rpc Poll(PollRequest) returns (PollResponse);
  rpc Wait(WaitRequest) returns (stream WaitResponse);
}

message Command {
  enum Type {
    BUILD = 0;
    TEST = 1;
  }
  Type type = 1;
  repeated string options = 2;
  repeated string targets = 3;
}

message ExecRequest {
  string project = 1;
  string commit = 2;
  repeated Command commands = 3;
}

message Result {
  int32 exit_code = 1;
  string stdout = 2;
  string stderr = 3;
  int64 duration_ms = 4;
}

message ExecResponse {
  message CommandResult {
    oneof result {
      Result cached = 1;
      string execution_id = 2;
    }
  }
  repeated CommandResult results = 1;
}

message CancelRequest {
  repeated string execution_ids = 1;
}

message CancelResponse {
  repeated string cancelled_ids = 1;
}

message PollRequest {
  repeated string execution_ids = 1;
}

message PollResponse {
  message ExecutionResult {
    string execution_id = 1;
    Result result = 2;
  }
  repeated ExecutionResult results = 1;
}

message WaitRequest {
  string execution_id = 1;
}

message WaitResponse {
  oneof update {
    string status_update = 1;  // e.g., "Building target //pkg:foo"
    Result final_result = 2;
  }
}
```

### REST API

**Endpoints**:

```
POST /api/v1/exec
Request:
{
  "project": "my-project",
  "commit": "a1b2c3d4",
  "commands": [
    {
      "type": "build",
      "options": ["--config=ci"],
      "targets": ["//..."]
    }
  ]
}

Response:
{
  "results": [
    {
      "cached": {
        "exit_code": 0,
        "stdout": "...",
        "stderr": "...",
        "duration_ms": 12345
      }
    },
    {
      "execution_id": "exec_abc123"
    }
  ]
}
```

```
POST /api/v1/cancel
Request:
{
  "execution_ids": ["exec_abc123", "exec_xyz789"]
}

Response:
{
  "cancelled_ids": ["exec_abc123"]
}
```

```
POST /api/v1/poll
Request:
{
  "execution_ids": ["exec_abc123"]
}

Response:
{
  "results": [
    {
      "execution_id": "exec_abc123",
      "result": {
        "exit_code": 0,
        "stdout": "...",
        "stderr": "...",
        "duration_ms": 45678
      }
    }
  ]
}
```

Note: `wait` operation is gRPC-only due to streaming requirements.

## Configuration

### Project Configuration

```yaml
projects:
  - name: my-project
    source:
      type: git
      url: https://github.com/org/my-project.git
      credentials:
        type: ssh-key
        key_file: /secrets/git-ssh-key

    queue: my-project-queue  # or "shared" for shared queue

    remote_execution:  # optional
      address: grpcs://remote-execution.example.com:443
      instance_name: my-instance
      credentials:
        type: service-account
        file: /secrets/re-service-account.json

  - name: another-project
    source:
      type: git
      url: https://github.com/org/another-project.git
    queue: shared
```

### Service Configuration

```yaml
cache:
  backend: redis  # or "filesystem"
  redis:
    address: redis:6379
    password: secret
    db: 0
  filesystem:
    path: /data/cache

queue:
  backend: rabbitmq  # or "filesystem"
  rabbitmq:
    url: amqp://guest:guest@rabbitmq:5672/
  filesystem:
    path: /data/queues

source_service:
  repos_path: /data/repos
  gossip:
    enabled: true
    peers:
      - source-service-0:7946
      - source-service-1:7946
    port: 7946

workers:
  workspace_path: /data/workspaces
  concurrent_executions: 5
  bazel_timeout: 3600s  # 1 hour
```

## Deployment Architecture

### Kubernetes Resources

#### Deployment Overview
```
┌─────────────────────────────────────────────────────────────┐
│                    Kubernetes Cluster                        │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  ┌────────────────┐         ┌─────────────────┐            │
│  │  gRPC API      │         │   REST API      │            │
│  │  Deployment    │         │   Deployment    │            │
│  │  (3 replicas)  │         │   (3 replicas)  │            │
│  └───────┬────────┘         └────────┬────────┘            │
│          │                           │                      │
│          └───────────┬───────────────┘                      │
│                      │                                      │
│              ┌───────▼────────┐                             │
│              │   LoadBalancer │                             │
│              │    Service     │                             │
│              └────────────────┘                             │
│                                                              │
│  ┌──────────────────────────────────────────────────────┐  │
│  │              Cache (Redis)                           │  │
│  │              StatefulSet (1 master + 2 replicas)     │  │
│  └──────────────────────────────────────────────────────┘  │
│                                                              │
│  ┌──────────────────────────────────────────────────────┐  │
│  │              Message Queue (RabbitMQ)                │  │
│  │              StatefulSet (1 replica)                 │  │
│  └──────────────────────────────────────────────────────┘  │
│                                                              │
│  ┌──────────────────────────────────────────────────────┐  │
│  │              Source Service                          │  │
│  │              StatefulSet (3 replicas with gossip)    │  │
│  │              + PersistentVolume for repos            │  │
│  └──────────────────────────────────────────────────────┘  │
│                                                              │
│  ┌──────────────────────────────────────────────────────┐  │
│  │              Workers                                 │  │
│  │              Deployment (5-20 replicas)              │  │
│  │              + PersistentVolumes for workspaces      │  │
│  └──────────────────────────────────────────────────────┘  │
│                                                              │
└─────────────────────────────────────────────────────────────┘
```

#### Key Kubernetes Resources

**gRPC API Service**:
```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: cid-grpc-api
spec:
  replicas: 3
  selector:
    matchLabels:
      app: cid-grpc-api
  template:
    metadata:
      labels:
        app: cid-grpc-api
    spec:
      containers:
      - name: api
        image: cid-grpc-api:latest
        ports:
        - containerPort: 9090
          name: grpc
        env:
        - name: CACHE_BACKEND
          value: redis
        - name: REDIS_ADDRESS
          value: redis:6379
        volumeMounts:
        - name: config
          mountPath: /config
      volumes:
      - name: config
        configMap:
          name: cid-config
```

**Source Service StatefulSet**:
```yaml
apiVersion: apps/v1
kind: StatefulSet
metadata:
  name: cid-source-service
spec:
  serviceName: cid-source-service
  replicas: 3
  selector:
    matchLabels:
      app: cid-source-service
  template:
    metadata:
      labels:
        app: cid-source-service
    spec:
      containers:
      - name: source-service
        image: cid-source-service:latest
        ports:
        - containerPort: 8080
          name: api
        - containerPort: 7946
          name: gossip
        volumeMounts:
        - name: repos
          mountPath: /data/repos
        - name: config
          mountPath: /config
  volumeClaimTemplates:
  - metadata:
      name: repos
    spec:
      accessModes: [ "ReadWriteOnce" ]
      resources:
        requests:
          storage: 100Gi
```

**Worker Deployment**:
```yaml
apiVersion: apps/v1
kind: Deployment
metadata:
  name: cid-worker
spec:
  replicas: 10
  selector:
    matchLabels:
      app: cid-worker
  template:
    metadata:
      labels:
        app: cid-worker
    spec:
      containers:
      - name: worker
        image: cid-worker:latest
        resources:
          requests:
            cpu: 4
            memory: 8Gi
          limits:
            cpu: 8
            memory: 16Gi
        volumeMounts:
        - name: workspace
          mountPath: /data/workspaces
        - name: config
          mountPath: /config
      volumes:
      - name: workspace
        emptyDir:
          sizeLimit: 50Gi
      - name: config
        configMap:
          name: cid-config
```

### Scaling Considerations

**Horizontal Scaling**:
- API Services: Scale based on request rate
- Workers: Scale based on queue depth and average execution time
- Source Service: Typically 2-3 replicas for redundancy

**Vertical Scaling**:
- Workers need more CPU/memory for large builds
- Cache (Redis) needs more memory for more projects/commits

**Storage Requirements**:
- Source Service: ~10-50GB per project (depends on repo size and history)
- Workers: ~10-20GB per worker for temporary workspaces
- Cache: ~1-10GB (depends on result retention policy)

## Performance Considerations

### Caching Strategy
- Cache key includes complete command (type + options + targets)
- TTL-based expiration (default: 30 days for results)
- Automatic cleanup of active execution mappings
- Consider implementing cache warming for common commits

### Optimization Opportunities
1. **Parallel Execution**: Workers can process multiple commands concurrently
2. **Source Service Locality**: Workers prefer fetching from closest Source Service replica
3. **Incremental Builds**: Workers maintain local repositories and use git fetch vs fresh clone
4. **bb-clientd**: Additional caching layer for Remote Execution
5. **Queue Prioritization**: Implement priority queues for urgent builds

### Monitoring Metrics
- Queue depth per project
- Average execution time per command type
- Cache hit rate
- Worker utilization
- Source Service fetch latency
- API request latency

## Security Considerations

### Authentication & Authorization
- API endpoints should require authentication (JWT tokens, API keys)
- Project-level permissions for exec/cancel operations
- Secure credential storage for git and Remote Execution access

### Network Security
- TLS for all external APIs
- mTLS for internal service communication
- Network policies to isolate components

### Secrets Management
- Use Kubernetes Secrets or external secret managers (Vault, etc.)
- Git credentials for Source Service
- Remote Execution credentials for Workers
- Never log or expose credentials

### Resource Limits
- CPU/memory limits on Workers to prevent resource exhaustion
- Rate limiting on API endpoints
- Maximum execution time per command
- Maximum queue depth per project

## Future Enhancements

1. **Multi-tenancy**: Support multiple isolated environments
2. **Build Analytics**: Track trends, identify slow targets
3. **Smart Retry**: Automatic retry with backoff for transient failures
4. **Partial Results**: Stream incremental test results as they complete
5. **Cache Sharing**: Share cache across related commits (same tree state)
6. **UI Dashboard**: Web interface for monitoring and management
7. **Webhooks**: Notify external systems of build completion
8. **Multi-cloud**: Support for different cloud providers and on-prem

## Testing Strategy

### Unit Tests
- Test each component in isolation with mocked dependencies
- Test cache backends (Redis and filesystem)
- Test queue backends (RabbitMQ and filesystem)
- Test gossip protocol message handling

### Integration Tests
- Test API -> Cache -> Queue flow
- Test Worker -> Source Service -> Cache flow
- Test complete exec lifecycle
- Test cancellation propagation

### End-to-End Tests
- Deploy full stack in test environment
- Execute real Bazel commands
- Verify caching behavior
- Test scaling scenarios
- Test failure recovery

### Load Tests
- Simulate high request rates to API
- Stress test worker pool with many concurrent executions
- Verify queue handles backlog gracefully
- Test cache performance under load

## Conclusion

CId provides a robust, scalable architecture for caching and distributing Bazel build/test executions in CI environments. The microservices design with pluggable backends allows for flexible deployment options, from simple filesystem-based setups for development to production-grade deployments with Redis and RabbitMQ on Kubernetes.

Key architectural strengths:
- **Separation of concerns**: Each service has a clear, focused responsibility
- **Scalability**: All components can scale independently
- **Reliability**: Caching and queuing provide resilience to failures
- **Flexibility**: Pluggable backends and per-project configuration
- **Performance**: Smart caching and distributed execution minimize redundant work
