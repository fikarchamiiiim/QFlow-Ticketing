package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/middleware"
	"github.com/qflow/backend/internal/service"
)

const refreshCookieName = "qflow_refresh_token"

// AuthHandler handles login, refresh, logout, and current user profile endpoints.
type AuthHandler struct {
	auth         *service.AuthService
	refreshMaxS  int
	cookieSecure bool
}

func NewAuthHandler(auth *service.AuthService, refreshMaxSeconds int, cookieSecure bool) *AuthHandler {
	return &AuthHandler{
		auth:         auth,
		refreshMaxS:  refreshMaxSeconds,
		cookieSecure: cookieSecure,
	}
}

type loginRequest struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, domain.ErrValidation("invalid login request payload", map[string]any{"reason": err.Error()}))
		return
	}

	tokens, err := h.auth.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		Error(c, err)
		return
	}

	h.setRefreshCookie(c, tokens.RefreshToken, h.refreshMaxS)
	Success(c, http.StatusOK, gin.H{
		"access_token": tokens.AccessToken,
		"token_type":   "Bearer",
		"expires_in":   tokens.ExpiresIn,
		"user":         tokens.User,
	})
}

func (h *AuthHandler) Refresh(c *gin.Context) {
	rawRefresh, err := c.Cookie(refreshCookieName)
	if err != nil || rawRefresh == "" {
		Error(c, domain.ErrUnauthorized("missing refresh cookie"))
		return
	}

	tokens, err := h.auth.Refresh(c.Request.Context(), rawRefresh)
	if err != nil {
		h.setRefreshCookie(c, "", -1)
		Error(c, err)
		return
	}

	h.setRefreshCookie(c, tokens.RefreshToken, h.refreshMaxS)
	Success(c, http.StatusOK, gin.H{
		"access_token": tokens.AccessToken,
		"token_type":   "Bearer",
		"expires_in":   tokens.ExpiresIn,
		"user":         tokens.User,
	})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	rawRefresh, _ := c.Cookie(refreshCookieName)
	_ = h.auth.Logout(c.Request.Context(), rawRefresh)
	h.setRefreshCookie(c, "", -1)
	Success(c, http.StatusOK, gin.H{"logged_out": true})
}

func (h *AuthHandler) Me(c *gin.Context) {
	actor, ok := middleware.ActorFromContext(c)
	if !ok || actor.UserID == nil {
		Error(c, domain.ErrUnauthorized("authentication required"))
		return
	}

	user, err := h.auth.Me(c.Request.Context(), *actor.UserID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, user)
}

func (h *AuthHandler) setRefreshCookie(c *gin.Context, value string, maxAge int) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(refreshCookieName, value, maxAge, "/api/v1/auth", "", h.cookieSecure, true)
}
