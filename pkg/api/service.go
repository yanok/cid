package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	apiv1 "github.com/ilya-yanok/cid/proto"
	"github.com/ilya-yanok/cid/pkg/cache"
	"github.com/ilya-yanok/cid/pkg/queue"
)

// Service implements the core API service logic
type Service struct {
	cache cache.Cache
	queue queue.Queue

	// perProjectQueues indicates whether to use per-project queues
	perProjectQueues bool
}

// NewService creates a new API service
func NewService(c cache.Cache, q queue.Queue, perProjectQueues bool) *Service {
	return &Service{
		cache:            c,
		queue:            q,
		perProjectQueues: perProjectQueues,
	}
}

// Exec handles execution requests
func (s *Service) Exec(ctx context.Context, req *apiv1.ExecRequest) (*apiv1.ExecResponse, error) {
	if req.Project == "" {
		return nil, fmt.Errorf("project name is required")
	}
	if req.Commit == "" {
		return nil, fmt.Errorf("commit is required")
	}
	if len(req.Commands) == 0 {
		return nil, fmt.Errorf("at least one command is required")
	}

	resp := &apiv1.ExecResponse{
		Entries: make([]*apiv1.ExecResponseEntry, len(req.Commands)),
	}

	for i, cmd := range req.Commands {
		entry, err := s.handleCommand(ctx, req.Project, req.Commit, i, cmd)
		if err != nil {
			return nil, fmt.Errorf("failed to handle command %d: %w", i, err)
		}
		resp.Entries[i] = entry
	}

	return resp, nil
}

func (s *Service) handleCommand(ctx context.Context, project, commit string, index int, cmd *apiv1.Command) (*apiv1.ExecResponseEntry, error) {
	// Create cache key
	cmdStr, err := serializeCommand(cmd)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize command: %w", err)
	}

	key := cache.ExecutionKey{
		Project: project,
		Commit:  commit,
		Command: cmdStr,
	}

	// Check if result is cached
	result, err := s.cache.GetResult(ctx, key)
	if err == nil {
		// Found cached result
		return &apiv1.ExecResponseEntry{
			CommandIndex: int32(index),
			Result: &apiv1.ExecResponseEntry_CachedResult{
				CachedResult: result,
			},
			Status: apiv1.ExecutionStatus_EXECUTION_STATUS_SUCCESS,
		}, nil
	}

	if !cache.IsNotFound(err) {
		return nil, fmt.Errorf("failed to check cache: %w", err)
	}

	// Check if there's already an active execution
	execID, err := s.cache.GetActiveExecution(ctx, key)
	if err == nil {
		// Found active execution
		info, err := s.cache.GetExecutionInfo(ctx, execID)
		if err != nil {
			return nil, fmt.Errorf("failed to get execution info: %w", err)
		}

		return &apiv1.ExecResponseEntry{
			CommandIndex: int32(index),
			Result: &apiv1.ExecResponseEntry_ExecutionId{
				ExecutionId: execID,
			},
			Status: info.Status,
		}, nil
	}

	if !cache.IsNotFound(err) {
		return nil, fmt.Errorf("failed to check active execution: %w", err)
	}

	// Schedule new execution
	execID = generateExecutionID()

	// Store execution info
	info := &cache.ExecutionInfo{
		ExecutionID: execID,
		Status:      apiv1.ExecutionStatus_EXECUTION_STATUS_QUEUED,
		StartTime:   time.Now(),
	}
	if err := s.cache.SetExecutionInfo(ctx, execID, info); err != nil {
		return nil, fmt.Errorf("failed to store execution info: %w", err)
	}

	// Mark as active execution
	if err := s.cache.SetActiveExecution(ctx, key, execID); err != nil {
		return nil, fmt.Errorf("failed to mark active execution: %w", err)
	}

	// Enqueue work item
	workItem := &queue.WorkItem{
		ExecutionID: execID,
		Project:     project,
		Commit:      commit,
		Command:     cmd,
	}

	queueName := ""
	if s.perProjectQueues {
		queueName = project
	}

	if err := s.queue.Enqueue(ctx, queueName, workItem); err != nil {
		return nil, fmt.Errorf("failed to enqueue work: %w", err)
	}

	return &apiv1.ExecResponseEntry{
		CommandIndex: int32(index),
		Result: &apiv1.ExecResponseEntry_ExecutionId{
			ExecutionId: execID,
		},
		Status: apiv1.ExecutionStatus_EXECUTION_STATUS_QUEUED,
	}, nil
}

// Cancel handles cancellation requests
func (s *Service) Cancel(ctx context.Context, req *apiv1.CancelRequest) (*apiv1.CancelResponse, error) {
	resp := &apiv1.CancelResponse{
		Results: make([]*apiv1.CancelResult, len(req.ExecutionIds)),
	}

	for i, execID := range req.ExecutionIds {
		result := s.cancelExecution(ctx, execID)
		resp.Results[i] = result
	}

	return resp, nil
}

func (s *Service) cancelExecution(ctx context.Context, execID string) *apiv1.CancelResult {
	info, err := s.cache.GetExecutionInfo(ctx, execID)
	if err != nil {
		if cache.IsNotFound(err) {
			return &apiv1.CancelResult{
				ExecutionId: execID,
				Success:     false,
				Error:       "execution not found",
			}
		}
		return &apiv1.CancelResult{
			ExecutionId: execID,
			Success:     false,
			Error:       fmt.Sprintf("failed to get execution info: %v", err),
		}
	}

	// Check if execution is already finished
	if info.Status == apiv1.ExecutionStatus_EXECUTION_STATUS_SUCCESS ||
		info.Status == apiv1.ExecutionStatus_EXECUTION_STATUS_FAILURE ||
		info.Status == apiv1.ExecutionStatus_EXECUTION_STATUS_CANCELLED {
		return &apiv1.CancelResult{
			ExecutionId: execID,
			Success:     false,
			Error:       "execution already finished",
		}
	}

	// Update status to cancelled
	if err := s.cache.UpdateExecutionStatus(ctx, execID, apiv1.ExecutionStatus_EXECUTION_STATUS_CANCELLED); err != nil {
		return &apiv1.CancelResult{
			ExecutionId: execID,
			Success:     false,
			Error:       fmt.Sprintf("failed to update status: %v", err),
		}
	}

	// TODO: Send cancellation signal to worker if execution is running
	// For now, we just mark it as cancelled in the cache

	return &apiv1.CancelResult{
		ExecutionId: execID,
		Success:     true,
	}
}

// Poll handles polling requests
func (s *Service) Poll(ctx context.Context, req *apiv1.PollRequest) (*apiv1.PollResponse, error) {
	resp := &apiv1.PollResponse{
		Results: make([]*apiv1.PollResult, len(req.ExecutionIds)),
	}

	for i, execID := range req.ExecutionIds {
		result := s.pollExecution(ctx, execID)
		resp.Results[i] = result
	}

	return resp, nil
}

func (s *Service) pollExecution(ctx context.Context, execID string) *apiv1.PollResult {
	info, err := s.cache.GetExecutionInfo(ctx, execID)
	if err != nil {
		// Return unknown status if not found
		return &apiv1.PollResult{
			ExecutionId: execID,
			Status:      apiv1.ExecutionStatus_EXECUTION_STATUS_UNSPECIFIED,
		}
	}

	result := &apiv1.PollResult{
		ExecutionId: execID,
		Status:      info.Status,
	}

	// If execution is finished, try to get the result
	if info.Status == apiv1.ExecutionStatus_EXECUTION_STATUS_SUCCESS ||
		info.Status == apiv1.ExecutionStatus_EXECUTION_STATUS_FAILURE {
		// We need to reconstruct the cache key to get the result
		// For now, we'll store the result directly with the execution ID
		// This is a simplification - in production, we might need a different approach
	}

	return result
}

// Helper functions

func serializeCommand(cmd *apiv1.Command) (string, error) {
	data, err := json.Marshal(cmd)
	if err != nil {
		return "", err
	}

	// Use hash for consistent key generation
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

func generateExecutionID() string {
	return uuid.New().String()
}
