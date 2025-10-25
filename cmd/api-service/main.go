package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	apiv1 "github.com/ilya-yanok/cid/proto"
	"github.com/ilya-yanok/cid/pkg/api"
	"github.com/ilya-yanok/cid/pkg/cache"
	"github.com/ilya-yanok/cid/pkg/queue"
)

var (
	port             = flag.Int("port", 8080, "gRPC server port")
	perProjectQueues = flag.Bool("per-project-queues", false, "Use separate queues per project")
)

func main() {
	flag.Parse()

	if err := run(); err != nil {
		log.Fatalf("Failed to run server: %v", err)
	}
}

func run() error {
	// Initialize cache and queue
	// Using fake implementations for now
	c := cache.NewFakeCache()
	q := queue.NewFakeQueue()

	// Create service
	svc := api.NewService(c, q, *perProjectQueues)

	// Create gRPC server
	grpcServer := api.NewGRPCServer(svc)

	// Setup gRPC listener
	lis, err := net.Listen("tcp", fmt.Sprintf(":%d", *port))
	if err != nil {
		return fmt.Errorf("failed to listen: %w", err)
	}

	// Create gRPC server with options
	s := grpc.NewServer()
	apiv1.RegisterCIdAPIServer(s, grpcServer)

	// Register reflection service for debugging
	reflection.Register(s)

	// Setup graceful shutdown
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigChan
		log.Println("Shutting down gracefully...")
		s.GracefulStop()
		q.Close()
	}()

	log.Printf("CId API Service listening on port %d", *port)
	if err := s.Serve(lis); err != nil {
		return fmt.Errorf("failed to serve: %w", err)
	}

	return nil
}
