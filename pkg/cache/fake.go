package cache

import (
	"context"
	"fmt"
	"sync"

	apiv1 "github.com/ilya-yanok/cid/proto"
)

// FakeCache is an in-memory implementation of Cache for testing
type FakeCache struct {
	mu sync.RWMutex

	// results stores completed execution results
	results map[string]*apiv1.ExecutionResult

	// activeExecutions maps execution keys to execution IDs
	activeExecutions map[string]string

	// executionInfo stores information about executions
	executionInfo map[string]*ExecutionInfo
}

// NewFakeCache creates a new in-memory cache
func NewFakeCache() *FakeCache {
	return &FakeCache{
		results:          make(map[string]*apiv1.ExecutionResult),
		activeExecutions: make(map[string]string),
		executionInfo:    make(map[string]*ExecutionInfo),
	}
}

func keyToString(key ExecutionKey) string {
	return fmt.Sprintf("%s:%s:%s", key.Project, key.Commit, key.Command)
}

func (f *FakeCache) GetResult(ctx context.Context, key ExecutionKey) (*apiv1.ExecutionResult, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	keyStr := keyToString(key)
	result, ok := f.results[keyStr]
	if !ok {
		return nil, &ErrNotFound{Key: keyStr}
	}

	// Return a copy to prevent external modification
	return cloneResult(result), nil
}

func (f *FakeCache) SetResult(ctx context.Context, key ExecutionKey, result *apiv1.ExecutionResult) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	keyStr := keyToString(key)
	f.results[keyStr] = cloneResult(result)
	return nil
}

func (f *FakeCache) GetActiveExecution(ctx context.Context, key ExecutionKey) (string, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	keyStr := keyToString(key)
	execID, ok := f.activeExecutions[keyStr]
	if !ok {
		return "", &ErrNotFound{Key: keyStr}
	}

	return execID, nil
}

func (f *FakeCache) SetActiveExecution(ctx context.Context, key ExecutionKey, executionID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	keyStr := keyToString(key)
	f.activeExecutions[keyStr] = executionID
	return nil
}

func (f *FakeCache) DeleteActiveExecution(ctx context.Context, key ExecutionKey) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	keyStr := keyToString(key)
	delete(f.activeExecutions, keyStr)
	return nil
}

func (f *FakeCache) GetExecutionInfo(ctx context.Context, executionID string) (*ExecutionInfo, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()

	info, ok := f.executionInfo[executionID]
	if !ok {
		return nil, &ErrNotFound{Key: executionID}
	}

	// Return a copy
	return cloneExecutionInfo(info), nil
}

func (f *FakeCache) SetExecutionInfo(ctx context.Context, executionID string, info *ExecutionInfo) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.executionInfo[executionID] = cloneExecutionInfo(info)
	return nil
}

func (f *FakeCache) UpdateExecutionStatus(ctx context.Context, executionID string, status apiv1.ExecutionStatus) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	info, ok := f.executionInfo[executionID]
	if !ok {
		return &ErrNotFound{Key: executionID}
	}

	info.Status = status
	return nil
}

func (f *FakeCache) DeleteExecutionInfo(ctx context.Context, executionID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.executionInfo, executionID)
	return nil
}

// Helper functions for cloning

func cloneResult(r *apiv1.ExecutionResult) *apiv1.ExecutionResult {
	if r == nil {
		return nil
	}
	return &apiv1.ExecutionResult{
		ExitCode:   r.ExitCode,
		Stdout:     r.Stdout,
		Stderr:     r.Stderr,
		DurationMs: r.DurationMs,
		WorkerId:   r.WorkerId,
		StartTime:  r.StartTime,
		EndTime:    r.EndTime,
	}
}

func cloneExecutionInfo(info *ExecutionInfo) *ExecutionInfo {
	if info == nil {
		return nil
	}
	return &ExecutionInfo{
		ExecutionID: info.ExecutionID,
		Status:      info.Status,
		WorkerID:    info.WorkerID,
		StartTime:   info.StartTime,
		StreamAddr:  info.StreamAddr,
	}
}
