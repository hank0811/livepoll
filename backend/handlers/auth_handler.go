package handlers

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"livepoll/backend/middleware"
	"livepoll/backend/models"
	"livepoll/backend/services"
)

type AuthHandler struct{ auth *services.AuthService }

func NewAuthHandler(auth *services.AuthService) *AuthHandler { return &AuthHandler{auth: auth} }

func (h *AuthHandler) Signup(c *gin.Context) {
	var in services.SignupInput
	if !decode(c, &in) {
		return
	}
	session, err := h.auth.Signup(c.Request.Context(), in)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, session)
}

func (h *AuthHandler) Login(c *gin.Context) {
	var in services.LoginInput
	if !decode(c, &in) {
		return
	}
	session, err := h.auth.Login(c.Request.Context(), in)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, session)
}

func (h *AuthHandler) Me(c *gin.Context) {
	id, _ := middleware.UserID(c)
	user, err := h.auth.User(c.Request.Context(), id)
	if errors.Is(err, models.ErrNotFound) {
		// A valid token for an account that no longer exists.
		c.JSON(http.StatusUnauthorized, models.NewErrorResponse("UNAUTHORIZED", "Log in to continue."))
		return
	}
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}
