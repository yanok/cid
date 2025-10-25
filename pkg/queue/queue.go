package queue

import (
	"context"

	apiv1 "github.com/ilya-yanok/cid/proto"
)

// WorkItem represents a single command to be executed
type WorkItem struct {
	// Unique execution ID
	ExecutionID string

	// Project configuration
	Project string

	// Git commit to checkout
	Commit string

	// Command to execute
	Command *apiv1.Command
}

// Queue provides message queue functionality for distributing work
type Queue interface {
	// Enqueue adds a work item to the queue for a specific project
	// If project is empty, adds to the default queue
	Enqueue(ctx context.Context, project string, item *WorkItem) error

	// Dequeue retrieves and removes a work item from the queue for a specific project
	// If project is empty, dequeues from the default queue
	// Returns nil if no items are available
	Dequeue(ctx context.Context, project string) (*WorkItem, error)

	// Close closes the queue and releases resources
	Close() error
}
