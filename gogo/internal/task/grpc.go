package task

import (
	"context"

	"google.golang.org/protobuf/types/known/timestamppb"
	pb "studyflow/gen/studyflowpb"
	"studyflow/internal/shared"
)

type RPCServer struct {
	pb.UnimplementedTaskServiceServer
	service *Service
}

func NewRPCServer(service *Service) *RPCServer {
	return &RPCServer{service: service}
}

func (s *RPCServer) GetTask(ctx context.Context, request *pb.TaskRequest) (*pb.TaskReply, error) {
	if request.TaskId <= 0 {
		return nil, shared.GRPCError(shared.ErrInvalid)
	}
	task, err := s.service.store.Get(ctx, request.TaskId)
	if err != nil {
		return nil, shared.GRPCError(err)
	}
	return &pb.TaskReply{
		Id: task.ID, Title: task.Title, Status: task.Status,
		Deadline: timestamppb.New(task.Deadline), Version: task.Version,
	}, nil
}
