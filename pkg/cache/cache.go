package cache

import (
	"context"
	"time"

	apiv1 "github.com/ilya-yanok/cid/proto"
)

// ExecutionKey uniquely identifies a command execution
type ExecutionKey struct {
	Project string
	Commit  string
	Command string // Serialized representation of the command
}

// ExecutionInfo contains information about an active execution
type ExecutionInfo struct {
	ExecutionID string
	Status      apiv1.ExecutionStatus
	WorkerID    string
	StartTime   time.Time
	// For streaming: connection info to worker
	StreamAddr string
}

// Cache provides storage for execution results and status
type Cache interface {
	// GetResult retrieves a cached result for a completed execution
	GetResult(ctx context.Context, key ExecutionKey) (*apiv1.ExecutionResult, error)

	// SetResult stores a result for a completed execution
	SetResult(ctx context.Context, key ExecutionKey, result *apiv1.ExecutionResult) error

	// GetActiveExecution retrieves the execution ID for an active execution
	GetActiveExecution(ctx context.Context, key ExecutionKey) (string, error)

	// SetActiveExecution stores an execution ID for an active execution
	SetActiveExecution(ctx context.Context, key ExecutionKey, executionID string) error

	// DeleteActiveExecution removes an active execution entry
	DeleteActiveExecution(ctx context.Context, key ExecutionKey) error

	// GetExecutionInfo retrieves information about an execution by ID
	GetExecutionInfo(ctx context.Context, executionID string) (*ExecutionInfo, error)

	// SetExecutionInfo stores or updates execution information
	SetExecutionInfo(ctx context.Context, executionID string, info *ExecutionInfo) error

	// UpdateExecutionStatus updates just the status of an execution
	UpdateExecutionStatus(ctx context.Context, executionID string, status apiv1.ExecutionStatus) error

	// DeleteExecutionInfo removes execution information
	DeleteExecutionInfo(ctx context.Context, executionID string) error
}

// ErrNotFound is returned when a cache entry is not found
type ErrNotFound struct {
	Key string
}

func (e *ErrNotFound) Error() string {
	return "cache entry not found: " + e.Key
}

// IsNotFound checks if an error is a not found error
func IsNotFound(err error) bool {
	_, ok := err.(*ErrNotFound)
	return ok
}
