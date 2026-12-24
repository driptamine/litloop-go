package users

import (
	"context"
	. "litloop/backend/internal/httpapi"

	"google.golang.org/api/idtoken"
	"google.golang.org/api/option"
)

type Handler struct {
	*Server
	googleTokenValidator *idtoken.Validator
}

func New(server *Server) *Handler {
	validator, err := idtoken.NewValidator(context.Background(), option.WithHTTPClient(server.Client))
	Check(err)
	return &Handler{Server: server, googleTokenValidator: validator}
}
