package api

import (
	"context"
	"fmt"
	"time"

	apiv1 "github.com/ilya-yanok/cid/proto"
)

// GRPCServer implements the gRPC API
type GRPCServer struct {
	apiv1.UnimplementedCIdAPIServer
	service *Service
}

// NewGRPCServer creates a new gRPC server
func NewGRPCServer(service *Service) *GRPCServer {
	return &GRPCServer{
		service: service,
	}
}

// Exec implements the Exec RPC
func (g *GRPCServer) Exec(ctx context.Context, req *apiv1.ExecRequest) (*apiv1.ExecResponse, error) {
	return g.service.Exec(ctx, req)
}

// Cancel implements the Cancel RPC
func (g *GRPCServer) Cancel(ctx context.Context, req *apiv1.CancelRequest) (*apiv1.CancelResponse, error) {
	return g.service.Cancel(ctx, req)
}

// Poll implements the Poll RPC
func (g *GRPCServer) Poll(ctx context.Context, req *apiv1.PollRequest) (*apiv1.PollResponse, error) {
	return g.service.Poll(ctx, req)
}

// Wait implements the Wait streaming RPC
func (g *GRPCServer) Wait(req *apiv1.WaitRequest, stream apiv1.CIdAPI_WaitServer) error {
	ctx := stream.Context()
	execID := req.ExecutionId

	if execID == "" {
		return fmt.Errorf("execution_id is required")
	}

	// Poll for status updates
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	var lastStatus apiv1.ExecutionStatus

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			info, err := g.service.cache.GetExecutionInfo(ctx, execID)
			if err != nil {
				// Send error status
				if err := stream.Send(&apiv1.WaitResponse{
					Status: apiv1.ExecutionStatus_EXECUTION_STATUS_UNSPECIFIED,
				}); err != nil {
					return err
				}
				return fmt.Errorf("execution not found: %s", execID)
			}

			// Send update if status changed
			if info.Status != lastStatus {
				resp := &apiv1.WaitResponse{
					Status: info.Status,
				}

				// If execution is finished, include the result
				if info.Status == apiv1.ExecutionStatus_EXECUTION_STATUS_SUCCESS ||
					info.Status == apiv1.ExecutionStatus_EXECUTION_STATUS_FAILURE {
					// TODO: Get actual result from cache
					// For now, we'll send a placeholder
					resp.Result = &apiv1.ExecutionResult{
						ExitCode:  0,
						WorkerId:  info.WorkerID,
						StartTime: info.StartTime.Unix(),
						EndTime:   time.Now().Unix(),
					}
				}

				if err := stream.Send(resp); err != nil {
					return err
				}

				lastStatus = info.Status

				// If finished, we're done
				if info.Status == apiv1.ExecutionStatus_EXECUTION_STATUS_SUCCESS ||
					info.Status == apiv1.ExecutionStatus_EXECUTION_STATUS_FAILURE ||
					info.Status == apiv1.ExecutionStatus_EXECUTION_STATUS_CANCELLED {
					return nil
				}
			}
		}
	}
}
