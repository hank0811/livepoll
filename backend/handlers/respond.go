// Package handlers translates between HTTP and the services. Handlers parse
// input, call one service method and write the response.
package handlers

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"

	"livepoll/backend/middleware"
	"livepoll/backend/models"
)

// statusClientClosedRequest is nginx's convention. HTTP defines no code for it.
const statusClientClosedRequest = 499

type apiError struct {
	status        int
	code, message string
}

var knownErrors = map[error]apiError{
	models.ErrNotFound:           {http.StatusNotFound, "NOT_FOUND", "We couldn't find that."},
	models.ErrEmailTaken:         {http.StatusConflict, "EMAIL_TAKEN", "An account with this email already exists."},
	models.ErrInvalidCredentials: {http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email or password is incorrect."},
	models.ErrPollClosed:         {http.StatusConflict, "POLL_CLOSED", "This poll is closed and no longer accepts votes."},
	models.ErrAlreadyVoted:       {http.StatusConflict, "ALREADY_VOTED", "You have already voted in this poll."},
	models.ErrOptionsLocked:      {http.StatusConflict, "OPTIONS_LOCKED", "Options and voting rules can't change once voting has started."},
	models.ErrLoginRequired:      {http.StatusUnauthorized, "LOGIN_REQUIRED", "Log in to vote in this poll."},
	models.ErrVoterRequired:      {http.StatusBadRequest, "VOTER_REQUIRED", "Your voting session is missing. Reload the page and try again."},
}

// respondError maps a service error to a response. Unknown errors are logged
// in full, but the client only sees a generic message.
func respondError(c *gin.Context, err error) {
	if c.Request.Context().Err() != nil {
		// The browser went away and nobody reads this response. Logging it as
		// a server error would bury the real ones.
		c.AbortWithStatus(statusClientClosedRequest)
		return
	}
	var invalid *models.ValidationError
	if errors.As(err, &invalid) {
		c.JSON(http.StatusUnprocessableEntity, models.ErrorResponse{Error: models.ErrorBody{
			Code: "VALIDATION_FAILED", Message: "Check the highlighted fields.", Fields: invalid.Fields,
		}})
		return
	}
	for known, response := range knownErrors {
		if errors.Is(err, known) {
			c.JSON(response.status, models.NewErrorResponse(response.code, response.message))
			return
		}
	}
	_ = c.Error(err)
	c.JSON(http.StatusInternalServerError, models.NewErrorResponse("INTERNAL", "Something went wrong. Try again."))
}

// decode reads exactly one JSON object with only known fields. It writes the
// error response itself and reports whether the handler should go on.
func decode(c *gin.Context, target any) bool {
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(target)
	if err == nil {
		if _, extra := decoder.Token(); extra == io.EOF {
			return true
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		c.JSON(http.StatusRequestEntityTooLarge, models.NewErrorResponse("BODY_TOO_LARGE", "The request is too large."))
		return false
	}
	c.JSON(http.StatusBadRequest, models.NewErrorResponse("INVALID_JSON", "The request body is not valid."))
	return false
}

// ownerAndPoll reads the signed-in user and the :id parameter. A malformed ID
// cannot match any poll, so it gets the same answer as an unknown one.
func ownerAndPoll(c *gin.Context) (owner, poll bson.ObjectID, ok bool) {
	owner, _ = middleware.UserID(c)
	poll, err := bson.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		respondError(c, models.ErrNotFound)
		return owner, poll, false
	}
	return owner, poll, true
}
