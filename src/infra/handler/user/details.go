package user_handler

import (
	"context"

	"github.com/DemonHunter29/CheckUser/src/data/dao"
	user_use_case "github.com/DemonHunter29/CheckUser/src/domain/usecase/user"
	"github.com/DemonHunter29/CheckUser/src/infra/handler"
)

type detailUserHandler struct {
	detailUserUseCase *user_use_case.DetailUserUseCase
}

func NewDetailUserHandler(detailUserUseCase *user_use_case.DetailUserUseCase) handler.Handler {
	return &detailUserHandler{detailUserUseCase}
}

func (h *detailUserHandler) Handle(ctx context.Context, request *handler.HttpRequest) (*handler.HttpResponse, error) {
	username := request.Query("username")
	if resolved, ok := dao.ResolveUUID(username); ok {
		username = resolved
	}
	data, err := h.detailUserUseCase.Execute(ctx, username)
	if err != nil {
		return nil, err
	}
	return &handler.HttpResponse{Status: 200, Body: data}, nil
}
