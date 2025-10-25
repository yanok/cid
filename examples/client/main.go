package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	apiv1 "github.com/ilya-yanok/cid/proto"
)

func main() {
	// Connect to the API service
	conn, err := grpc.NewClient("localhost:8080",
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}
	defer conn.Close()

	client := apiv1.NewCIdAPIClient(conn)
	ctx := context.Background()

	// Example 1: Execute a build command
	fmt.Println("=== Example 1: Execute build ===")
	execReq := &apiv1.ExecRequest{
		Project: "example-project",
		Commit:  "abc123def456",
		Commands: []*apiv1.Command{
			{
				Type:    apiv1.CommandType_COMMAND_TYPE_BUILD,
				Targets: []string{"//..."},
				Options: []string{"--verbose_failures"},
			},
		},
	}

	execResp, err := client.Exec(ctx, execReq)
	if err != nil {
		log.Fatalf("Exec failed: %v", err)
	}

	for _, entry := range execResp.Entries {
		if cachedResult := entry.GetCachedResult(); cachedResult != nil {
			fmt.Printf("Command %d: Cached result (exit code: %d)\n",
				entry.CommandIndex, cachedResult.ExitCode)
		} else if execID := entry.GetExecutionId(); execID != "" {
			fmt.Printf("Command %d: Scheduled with ID %s (status: %s)\n",
				entry.CommandIndex, execID, entry.Status)

			// Example 2: Poll for results
			fmt.Println("\n=== Example 2: Poll for results ===")
			pollResults(ctx, client, execID)

			// Example 3: Wait for completion (streaming)
			fmt.Println("\n=== Example 3: Wait for completion ===")
			waitForCompletion(ctx, client, execID)
		}
	}

	// Example 4: Execute the same command again (should be cached)
	fmt.Println("\n=== Example 4: Execute again (should be cached) ===")
	execResp2, err := client.Exec(ctx, execReq)
	if err != nil {
		log.Fatalf("Second exec failed: %v", err)
	}

	for _, entry := range execResp2.Entries {
		if entry.GetCachedResult() != nil {
			fmt.Println("Got cached result as expected!")
		} else {
			fmt.Printf("Got execution ID: %s\n", entry.GetExecutionId())
		}
	}
}

func pollResults(ctx context.Context, client apiv1.CIdAPIClient, execID string) {
	pollReq := &apiv1.PollRequest{
		ExecutionIds: []string{execID},
	}

	for i := 0; i < 3; i++ {
		pollResp, err := client.Poll(ctx, pollReq)
		if err != nil {
			log.Printf("Poll failed: %v", err)
			return
		}

		for _, result := range pollResp.Results {
			fmt.Printf("Execution %s status: %s\n", result.ExecutionId, result.Status)
			if result.Result != nil {
				fmt.Printf("  Exit code: %d\n", result.Result.ExitCode)
				return
			}
		}

		time.Sleep(1 * time.Second)
	}
}

func waitForCompletion(ctx context.Context, client apiv1.CIdAPIClient, execID string) {
	waitReq := &apiv1.WaitRequest{
		ExecutionId: execID,
	}

	stream, err := client.Wait(ctx, waitReq)
	if err != nil {
		log.Printf("Wait failed: %v", err)
		return
	}

	for {
		resp, err := stream.Recv()
		if err != nil {
			// Stream ended
			break
		}

		fmt.Printf("Status update: %s\n", resp.Status)
		if resp.Stdout != "" {
			fmt.Printf("Stdout: %s\n", resp.Stdout)
		}
		if resp.Stderr != "" {
			fmt.Printf("Stderr: %s\n", resp.Stderr)
		}
		if resp.Result != nil {
			fmt.Printf("Final result: exit code %d\n", resp.Result.ExitCode)
			break
		}
	}
}
