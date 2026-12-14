package dependency

import (
	"context"

	pb "studyflow/gen/studyflowpb"
	"studyflow/internal/shared"
)

type RPCServer struct {
	pb.UnimplementedDependencyServiceServer
	service *Service
}

func NewRPCServer(service *Service) *RPCServer {
	return &RPCServer{service: service}
}

func (s *RPCServer) AddDependency(ctx context.Context, request *pb.DependencyRequest) (*pb.DependencyReply, error) {
	if err := s.service.Add(ctx, request.TaskId, request.DependsOnId); err != nil {
		return nil, shared.GRPCError(err)
	}
	return &pb.DependencyReply{TaskId: request.TaskId, DependsOnId: request.DependsOnId}, nil
}

func (s *RPCServer) ListDependencies(ctx context.Context, request *pb.TaskRequest) (*pb.DependenciesReply, error) {
	ids, err := s.service.List(ctx, request.TaskId)
	if err != nil {
		return nil, shared.GRPCError(err)
	}
	reply := &pb.DependenciesReply{}
	for _, id := range ids {
		reply.Dependencies = append(reply.Dependencies, &pb.DependencyReply{TaskId: request.TaskId, DependsOnId: id})
	}
	return reply, nil
}

func (s *RPCServer) CanStart(ctx context.Context, request *pb.TaskRequest) (*pb.CanStartReply, error) {
	allowed, err := s.service.CanStart(ctx, request.TaskId)
	if err != nil {
		return nil, shared.GRPCError(err)
	}
	return &pb.CanStartReply{Allowed: allowed}, nil
}
