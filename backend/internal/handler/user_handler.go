package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/middleware"
	"github.com/qflow/backend/internal/service"
)

// UserHandler handles admin and staff account management endpoints.
type UserHandler struct {
	svc *service.UserService
}

func NewUserHandler(svc *service.UserService) *UserHandler {
	return &UserHandler{svc: svc}
}

type createUserRequest struct {
	BranchID *uuid.UUID  `json:"branch_id"`
	Username string      `json:"username" binding:"required"`
	FullName string      `json:"full_name" binding:"required"`
	Password string      `json:"password" binding:"required"`
	Role     domain.Role `json:"role" binding:"required"`
	IsActive *bool       `json:"is_active"`
}

func (h *UserHandler) List(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	var filterBranchID *uuid.UUID
	if raw := c.Query("branch_id"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			Error(c, domain.ErrValidation("invalid branch_id query parameter", nil))
			return
		}
		filterBranchID = &parsed
	}

	users, err := h.svc.List(c.Request.Context(), actor, filterBranchID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, users)
}

func (h *UserHandler) Create(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	var req createUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, domain.ErrValidation("invalid user payload", map[string]any{"reason": err.Error()}))
		return
	}

	user, err := h.svc.Create(c.Request.Context(), actor, service.CreateUserInput{
		BranchID: req.BranchID,
		Username: req.Username,
		FullName: req.FullName,
		Password: req.Password,
		Role:     req.Role,
		IsActive: req.IsActive,
	})
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusCreated, user)
}
