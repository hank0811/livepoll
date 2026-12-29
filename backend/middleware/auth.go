// Package middleware holds the steps that run before request handlers.
package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"

	"livepoll/backend/models"
)

const userIDKey = "userID"

type TokenVerifier interface {
	Verify(raw string) (bson.ObjectID, error)
}

// RequireAuth rejects requests without a valid login token.
func RequireAuth(tokens TokenVerifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !identify(c, tokens) {
			c.AbortWithStatusJSON(http.StatusUnauthorized,
				models.NewErrorResponse("UNAUTHORIZED", "Log in to continue."))
			return
		}
		c.Next()
	}
}

// OptionalAuth notes who is signed in but lets everyone through.
func OptionalAuth(tokens TokenVerifier) gin.HandlerFunc {
	return func(c *gin.Context) {
		identify(c, tokens)
		c.Next()
	}
}

func identify(c *gin.Context, tokens TokenVerifier) bool {
	scheme, raw, found := strings.Cut(c.GetHeader("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return false
	}
	id, err := tokens.Verify(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	c.Set(userIDKey, id)
	return true
}

// UserID returns the signed-in user, if there is one.
func UserID(c *gin.Context) (bson.ObjectID, bool) {
	value, ok := c.Get(userIDKey)
	if !ok {
		return bson.NilObjectID, false
	}
	id, ok := value.(bson.ObjectID)
	return id, ok
}
