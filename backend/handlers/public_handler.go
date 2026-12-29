package handlers

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"livepoll/backend/middleware"
	"livepoll/backend/services"
)

const voterTokenHeader = "X-Voter-Token"

// PublicHandler serves participants, who do not need an account.
type PublicHandler struct {
	votes  *services.VoteService
	voters *services.VoterService
}

func NewPublicHandler(votes *services.VoteService, voters *services.VoterService) *PublicHandler {
	return &PublicHandler{votes: votes, voters: voters}
}

// IssueVoter gives a browser the signed identity it votes with.
func (h *PublicHandler) IssueVoter(c *gin.Context) {
	c.JSON(http.StatusCreated, gin.H{"voterToken": h.voters.Issue()})
}

func (h *PublicHandler) Get(c *gin.Context) {
	ballot, err := h.votes.Ballot(c.Request.Context(), c.Param("slug"), voterFrom(c))
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, ballot)
}

func (h *PublicHandler) Vote(c *gin.Context) {
	var in services.VoteInput
	if !decode(c, &in) {
		return
	}
	ballot, err := h.votes.Cast(c.Request.Context(), c.Param("slug"), voterFrom(c), in)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, ballot)
}

func voterFrom(c *gin.Context) services.Voter {
	voter := services.Voter{Token: c.GetHeader(voterTokenHeader)}
	if id, ok := middleware.UserID(c); ok {
		voter.UserID = &id
	}
	return voter
}
