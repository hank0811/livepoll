package handlers

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	gws "github.com/gorilla/websocket"

	"livepoll/backend/services"
	"livepoll/backend/websocket"
)

// LiveHandler turns a request into a WebSocket that streams poll events.
type LiveHandler struct {
	polls    *services.PollService
	hub      *websocket.Hub
	upgrader *gws.Upgrader
}

func NewLiveHandler(polls *services.PollService, hub *websocket.Hub, allowedOrigins []string) *LiveHandler {
	return &LiveHandler{polls: polls, hub: hub, upgrader: websocket.Upgrader(allowedOrigins)}
}

func (h *LiveHandler) Watch(c *gin.Context) {
	// Look the poll up first, so an unknown link gets a normal 404.
	poll, err := h.polls.FindBySlug(c.Request.Context(), c.Param("slug"))
	if err != nil {
		respondError(c, err)
		return
	}
	conn, err := h.upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		slog.Info("websocket upgrade refused", "error", err) // Upgrade has already replied.
		return
	}
	h.hub.Serve(conn, poll.ID.Hex(), c.Query("observer") == "1")
}
