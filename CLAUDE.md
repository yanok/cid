# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

CId (CI daemon) is a proxy service for Bazel build/test results designed for CI environments. It provides caching, queueing, and distributed execution of Bazel commands across multiple projects and commits.

**Implementation Language**: Go

**Target Deployment**: Kubernetes cluster with Helm charts

## Architecture

CId follows a microservices architecture with the following components:

### API Service
- Serves external requests via both gRPC and REST APIs
- Checks cache before scheduling new work
- Handles `exec`, `cancel`, `poll`, and `wait` (streaming gRPC only) operations
- Two separate services may be needed: one for gRPC, one for REST

### Cache
- Stores results for completed (project, commit, command) triples
- Tracks active executions mapping to execution IDs
- Maintains execution state and worker information for active jobs
- **Supported backends**: Redis or shared filesystem

### Message Queue
- Queues work requests from API Service to Workers
- Can be configured per-project or shared across all projects
- **Supported backends**: RabbitMQ or shared filesystem (atomic file operations)

### Source Service
- Manages cloning and fetching of project repositories
- Provides `fetch` API to ensure specific commits are available locally
- Supports multi-replica deployment with gossip protocol for coordination
- Workers clone from Source Service's local repositories

### Workers
- Pull commands from message queue
- Request Source Service to fetch specific (project, commit) pairs
- Clone/checkout repositories locally
- Execute Bazel commands and update cache with results
- May run `bb-clientd` proxy for dedicated project workers with Remote Execution configured

## API Contracts

### Project Configuration
Each project defines:
- Project name
- Source of truth repository (git, pluggable design)
- (Optional) Remote execution API configuration for Bazel

### exec Request
- Project name
- Commit ID to checkout
- List of commands, each containing:
  - Command type: `build` or `test`
  - Additional Bazel options (optional)
  - Target list

### exec Response
Returns list of:
- Cached results (if (project, commit, command) was previously executed)
- Execution IDs for newly scheduled or currently running executions

### cancel Request
- List of execution IDs to cancel

### poll Request
- List of execution IDs
- Returns (execution_id, results) pairs for finished executions

### wait Request (gRPC streaming only)
- Single execution ID
- Streams results as they become available

## Key Design Principles

1. **Caching First**: Always check cache before scheduling new work
2. **Pluggable Backends**: Support both production (Redis/RabbitMQ) and simple (filesystem) backends
3. **Distributed Source Management**: Source Service replicas coordinate via gossip protocol
4. **Per-Project Isolation**: Support dedicated queues and workers per project
5. **Remote Execution Integration**: Workers can run `bb-clientd` for projects requiring Remote Execution API

## Development Setup

**Note**: This project is currently in the specification phase. No code has been implemented yet. Refer to `spec/requirements.md` and `spec/design.md` for detailed specifications.

When implementing:
- Follow standard Go project layout (`cmd/`, `pkg/`, `internal/`)
- Design for Kubernetes deployment from the start
- Implement pluggable backends for Cache and Message Queue
- Support both gRPC and REST API surfaces
- Start with implementing some fakes and tests first
