package queue

import (
	"context"
	"sync"
)

// FakeQueue is an in-memory implementation of Queue for testing
type FakeQueue struct {
	mu sync.Mutex

	// queues stores separate queues per project
	// empty string key is the default queue
	queues map[string][]*WorkItem
}

// NewFakeQueue creates a new in-memory queue
func NewFakeQueue() *FakeQueue {
	return &FakeQueue{
		queues: make(map[string][]*WorkItem),
	}
}

func (f *FakeQueue) Enqueue(ctx context.Context, project string, item *WorkItem) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	// Clone the item to prevent external modification
	cloned := &WorkItem{
		ExecutionID: item.ExecutionID,
		Project:     item.Project,
		Commit:      item.Commit,
		Command:     item.Command,
	}

	f.queues[project] = append(f.queues[project], cloned)
	return nil
}

func (f *FakeQueue) Dequeue(ctx context.Context, project string) (*WorkItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	queue, ok := f.queues[project]
	if !ok || len(queue) == 0 {
		return nil, nil
	}

	// Remove and return the first item (FIFO)
	item := queue[0]
	f.queues[project] = queue[1:]

	// Clone the item to prevent external modification
	return &WorkItem{
		ExecutionID: item.ExecutionID,
		Project:     item.Project,
		Commit:      item.Commit,
		Command:     item.Command,
	}, nil
}

func (f *FakeQueue) Close() error {
	// No resources to release for in-memory queue
	return nil
}

// Len returns the number of items in the queue for a project (for testing)
func (f *FakeQueue) Len(project string) int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.queues[project])
}
