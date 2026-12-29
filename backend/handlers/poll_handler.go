package handlers

import (
	"context"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"

	"livepoll/backend/middleware"
	"livepoll/backend/services"
)

const (
	defaultPageSize = 12
	maxPageSize     = 50
	maxPage         = 10_000
)

type PollHandler struct{ polls *services.PollService }

func NewPollHandler(polls *services.PollService) *PollHandler { return &PollHandler{polls: polls} }

func (h *PollHandler) Create(c *gin.Context) {
	var in services.PollInput
	if !decode(c, &in) {
		return
	}
	owner, _ := middleware.UserID(c)
	poll, err := h.polls.Create(c.Request.Context(), owner, in)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, poll)
}

func (h *PollHandler) List(c *gin.Context) {
	owner, _ := middleware.UserID(c)
	page := queryInt(c, "page", 1, maxPage)
	pageSize := queryInt(c, "pageSize", defaultPageSize, maxPageSize)
	items, total, err := h.polls.List(c.Request.Context(), owner, page, pageSize)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": pageSize})
}

func (h *PollHandler) Get(c *gin.Context)    { h.respondWith(c, h.polls.GetOwned) }
func (h *PollHandler) Close(c *gin.Context)  { h.respondWith(c, h.polls.Close) }
func (h *PollHandler) Reopen(c *gin.Context) { h.respondWith(c, h.polls.Reopen) }

func (h *PollHandler) Update(c *gin.Context) {
	owner, id, ok := ownerAndPoll(c)
	if !ok {
		return
	}
	var in services.PollInput
	if !decode(c, &in) {
		return
	}
	poll, err := h.polls.Update(c.Request.Context(), id, owner, in)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, poll)
}

func (h *PollHandler) Delete(c *gin.Context) {
	owner, id, ok := ownerAndPoll(c)
	if !ok {
		return
	}
	if err := h.polls.Delete(c.Request.Context(), id, owner); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type ownedPollAction func(ctx context.Context, id, ownerID bson.ObjectID) (*services.PollWithResults, error)

func (h *PollHandler) respondWith(c *gin.Context, action ownedPollAction) {
	owner, id, ok := ownerAndPoll(c)
	if !ok {
		return
	}
	poll, err := action(c.Request.Context(), id, owner)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, poll)
}

func queryInt(c *gin.Context, name string, fallback, max int64) int64 {
	n, err := strconv.ParseInt(c.Query(name), 10, 64)
	if err != nil || n < 1 {
		return fallback
	}
	return min(n, max)
}
