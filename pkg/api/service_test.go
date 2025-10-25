package api

import (
	"context"
	"testing"

	apiv1 "github.com/ilya-yanok/cid/proto"
	"github.com/ilya-yanok/cid/pkg/cache"
	"github.com/ilya-yanok/cid/pkg/queue"
)

func TestExec_CachedResult(t *testing.T) {
	c := cache.NewFakeCache()
	q := queue.NewFakeQueue()
	svc := NewService(c, q, false)

	ctx := context.Background()

	// Pre-populate cache with a result
	cmd := &apiv1.Command{
		Type:    apiv1.CommandType_COMMAND_TYPE_BUILD,
		Targets: []string{"//..."},
	}
	cmdStr, _ := serializeCommand(cmd)
	key := cache.ExecutionKey{
		Project: "test-project",
		Commit:  "abc123",
		Command: cmdStr,
	}
	expectedResult := &apiv1.ExecutionResult{
		ExitCode: 0,
		Stdout:   "Build successful",
		WorkerId: "worker-1",
	}
	if err := c.SetResult(ctx, key, expectedResult); err != nil {
		t.Fatalf("Failed to set cached result: %v", err)
	}

	// Execute request
	req := &apiv1.ExecRequest{
		Project: "test-project",
		Commit:  "abc123",
		Commands: []*apiv1.Command{cmd},
	}

	resp, err := svc.Exec(ctx, req)
	if err != nil {
		t.Fatalf("Exec failed: %v", err)
	}

	if len(resp.Entries) != 1 {
		t.Fatalf("Expected 1 entry, got %d", len(resp.Entries))
	}

	entry := resp.Entries[0]
	if entry.Status != apiv1.ExecutionStatus_EXECUTION_STATUS_SUCCESS {
		t.Errorf("Expected status SUCCESS, got %v", entry.Status)
	}

	cachedResult := entry.GetCachedResult()
	if cachedResult == nil {
		t.Fatal("Expected cached result, got nil")
	}

	if cachedResult.Stdout != expectedResult.Stdout {
		t.Errorf("Expected stdout %q, got %q", expectedResult.Stdout, cachedResult.Stdout)
	}
}

func TestExec_NewExecution(t *testing.T) {
	c := cache.NewFakeCache()
	q := queue.NewFakeQueue()
	svc := NewService(c, q, false)

	ctx := context.Background()

	cmd := &apiv1.Command{
		Type:    apiv1.CommandType_COMMAND_TYPE_TEST,
		Targets: []string{"//pkg/..."},
	}

	req := &apiv1.ExecRequest{
		Project: "test-project",
		Commit:  "def456",
		Commands: []*apiv1.Command{cmd},
	}

	resp, err := svc.Exec(ctx, req)
	if err != nil {
		t.Fatalf("Exec failed: %v", err)
	}

	if len(resp.Entries) != 1 {
		t.Fatalf("Expected 1 entry, got %d", len(resp.Entries))
	}

	entry := resp.Entries[0]
	if entry.Status != apiv1.ExecutionStatus_EXECUTION_STATUS_QUEUED {
		t.Errorf("Expected status QUEUED, got %v", entry.Status)
	}

	execID := entry.GetExecutionId()
	if execID == "" {
		t.Fatal("Expected execution ID, got empty string")
	}

	// Verify work item was queued
	if q.Len("") != 1 {
		t.Errorf("Expected 1 work item in queue, got %d", q.Len(""))
	}

	// Verify execution info was stored
	info, err := c.GetExecutionInfo(ctx, execID)
	if err != nil {
		t.Fatalf("Failed to get execution info: %v", err)
	}

	if info.Status != apiv1.ExecutionStatus_EXECUTION_STATUS_QUEUED {
		t.Errorf("Expected info status QUEUED, got %v", info.Status)
	}
}

func TestExec_ActiveExecution(t *testing.T) {
	c := cache.NewFakeCache()
	q := queue.NewFakeQueue()
	svc := NewService(c, q, false)

	ctx := context.Background()

	cmd := &apiv1.Command{
		Type:    apiv1.CommandType_COMMAND_TYPE_BUILD,
		Targets: []string{"//..."},
	}

	// First request - should create new execution
	req := &apiv1.ExecRequest{
		Project: "test-project",
		Commit:  "abc123",
		Commands: []*apiv1.Command{cmd},
	}

	resp1, err := svc.Exec(ctx, req)
	if err != nil {
		t.Fatalf("First Exec failed: %v", err)
	}

	execID1 := resp1.Entries[0].GetExecutionId()

	// Second request with same parameters - should return same execution ID
	resp2, err := svc.Exec(ctx, req)
	if err != nil {
		t.Fatalf("Second Exec failed: %v", err)
	}

	execID2 := resp2.Entries[0].GetExecutionId()

	if execID1 != execID2 {
		t.Errorf("Expected same execution ID, got %s and %s", execID1, execID2)
	}

	// Should only have one work item queued
	if q.Len("") != 1 {
		t.Errorf("Expected 1 work item in queue, got %d", q.Len(""))
	}
}

func TestCancel(t *testing.T) {
	c := cache.NewFakeCache()
	q := queue.NewFakeQueue()
	svc := NewService(c, q, false)

	ctx := context.Background()

	// Create an active execution
	execID := "test-exec-123"
	info := &cache.ExecutionInfo{
		ExecutionID: execID,
		Status:      apiv1.ExecutionStatus_EXECUTION_STATUS_RUNNING,
	}
	if err := c.SetExecutionInfo(ctx, execID, info); err != nil {
		t.Fatalf("Failed to set execution info: %v", err)
	}

	// Cancel the execution
	req := &apiv1.CancelRequest{
		ExecutionIds: []string{execID},
	}

	resp, err := svc.Cancel(ctx, req)
	if err != nil {
		t.Fatalf("Cancel failed: %v", err)
	}

	if len(resp.Results) != 1 {
		t.Fatalf("Expected 1 result, got %d", len(resp.Results))
	}

	result := resp.Results[0]
	if !result.Success {
		t.Errorf("Expected success, got error: %s", result.Error)
	}

	// Verify status was updated
	updatedInfo, err := c.GetExecutionInfo(ctx, execID)
	if err != nil {
		t.Fatalf("Failed to get updated info: %v", err)
	}

	if updatedInfo.Status != apiv1.ExecutionStatus_EXECUTION_STATUS_CANCELLED {
		t.Errorf("Expected status CANCELLED, got %v", updatedInfo.Status)
	}
}

func TestPoll(t *testing.T) {
	c := cache.NewFakeCache()
	q := queue.NewFakeQueue()
	svc := NewService(c, q, false)

	ctx := context.Background()

	// Create some executions
	execID1 := "test-exec-1"
	info1 := &cache.ExecutionInfo{
		ExecutionID: execID1,
		Status:      apiv1.ExecutionStatus_EXECUTION_STATUS_RUNNING,
	}
	c.SetExecutionInfo(ctx, execID1, info1)

	execID2 := "test-exec-2"
	info2 := &cache.ExecutionInfo{
		ExecutionID: execID2,
		Status:      apiv1.ExecutionStatus_EXECUTION_STATUS_SUCCESS,
	}
	c.SetExecutionInfo(ctx, execID2, info2)

	// Poll for status
	req := &apiv1.PollRequest{
		ExecutionIds: []string{execID1, execID2, "non-existent"},
	}

	resp, err := svc.Poll(ctx, req)
	if err != nil {
		t.Fatalf("Poll failed: %v", err)
	}

	if len(resp.Results) != 3 {
		t.Fatalf("Expected 3 results, got %d", len(resp.Results))
	}

	// Check first result
	if resp.Results[0].Status != apiv1.ExecutionStatus_EXECUTION_STATUS_RUNNING {
		t.Errorf("Expected status RUNNING for exec1, got %v", resp.Results[0].Status)
	}

	// Check second result
	if resp.Results[1].Status != apiv1.ExecutionStatus_EXECUTION_STATUS_SUCCESS {
		t.Errorf("Expected status SUCCESS for exec2, got %v", resp.Results[1].Status)
	}

	// Check non-existent result
	if resp.Results[2].Status != apiv1.ExecutionStatus_EXECUTION_STATUS_UNSPECIFIED {
		t.Errorf("Expected status UNSPECIFIED for non-existent, got %v", resp.Results[2].Status)
	}
}

func TestExec_Validation(t *testing.T) {
	c := cache.NewFakeCache()
	q := queue.NewFakeQueue()
	svc := NewService(c, q, false)

	ctx := context.Background()

	tests := []struct {
		name    string
		req     *apiv1.ExecRequest
		wantErr bool
	}{
		{
			name: "missing project",
			req: &apiv1.ExecRequest{
				Commit: "abc123",
				Commands: []*apiv1.Command{
					{Type: apiv1.CommandType_COMMAND_TYPE_BUILD},
				},
			},
			wantErr: true,
		},
		{
			name: "missing commit",
			req: &apiv1.ExecRequest{
				Project: "test",
				Commands: []*apiv1.Command{
					{Type: apiv1.CommandType_COMMAND_TYPE_BUILD},
				},
			},
			wantErr: true,
		},
		{
			name: "missing commands",
			req: &apiv1.ExecRequest{
				Project:  "test",
				Commit:   "abc123",
				Commands: []*apiv1.Command{},
			},
			wantErr: true,
		},
		{
			name: "valid request",
			req: &apiv1.ExecRequest{
				Project: "test",
				Commit:  "abc123",
				Commands: []*apiv1.Command{
					{Type: apiv1.CommandType_COMMAND_TYPE_BUILD},
				},
			},
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.Exec(ctx, tt.req)
			if (err != nil) != tt.wantErr {
				t.Errorf("Exec() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
