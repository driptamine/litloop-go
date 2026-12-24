package chats

import (
	. "litloop/backend/internal/httpapi"
)

type Handler struct {
	*Server
	callPush *callPush
}

func New(server *Server) *Handler {
	return &Handler{Server: server, callPush: newCallPush(server.Config.CallPushProject)}
}
