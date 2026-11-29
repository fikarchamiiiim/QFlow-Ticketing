package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/middleware"
	"github.com/qflow/backend/internal/service"
)

// BranchHandler handles branch master data endpoints.
type BranchHandler struct {
	svc *service.BranchService
}

func NewBranchHandler(svc *service.BranchService) *BranchHandler {
	return &BranchHandler{svc: svc}
}

type createBranchRequest struct {
	Code                  string `json:"code" binding:"required"`
	Name                  string `json:"name" binding:"required"`
	Address               string `json:"address"`
	Timezone              string `json:"timezone"`
	MaxRecall             *int   `json:"max_recall"`
	RecallCooldownSeconds *int   `json:"recall_cooldown_seconds"`
	RequeueGraceMinutes   *int   `json:"requeue_grace_minutes"`
	IsActive              *bool  `json:"is_active"`
}

type updateBranchRequest struct {
	Code                  *string `json:"code"`
	Name                  *string `json:"name"`
	Address               *string `json:"address"`
	Timezone              *string `json:"timezone"`
	MaxRecall             *int    `json:"max_recall"`
	RecallCooldownSeconds *int    `json:"recall_cooldown_seconds"`
	RequeueGraceMinutes   *int    `json:"requeue_grace_minutes"`
	IsActive              *bool   `json:"is_active"`
}

func (h *BranchHandler) List(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	branches, err := h.svc.List(c.Request.Context(), actor)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, branches)
}

func (h *BranchHandler) GetByID(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	branchID, err := uuid.Parse(c.Param("branchId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid branchId", nil))
		return
	}

	branch, err := h.svc.GetByID(c.Request.Context(), actor, branchID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, branch)
}

func (h *BranchHandler) Create(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	var req createBranchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, domain.ErrValidation("invalid branch payload", map[string]any{"reason": err.Error()}))
		return
	}

	branch, err := h.svc.Create(c.Request.Context(), actor, service.CreateBranchInput{
		Code:                  req.Code,
		Name:                  req.Name,
		Address:               req.Address,
		Timezone:              req.Timezone,
		MaxRecall:             req.MaxRecall,
		RecallCooldownSeconds: req.RecallCooldownSeconds,
		RequeueGraceMinutes:   req.RequeueGraceMinutes,
		IsActive:              req.IsActive,
	})
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusCreated, branch)
}

func (h *BranchHandler) Update(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	branchID, err := uuid.Parse(c.Param("branchId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid branchId", nil))
		return
	}

	var req updateBranchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, domain.ErrValidation("invalid branch update payload", map[string]any{"reason": err.Error()}))
		return
	}

	branch, err := h.svc.Update(c.Request.Context(), actor, branchID, service.UpdateBranchInput{
		Code:                  req.Code,
		Name:                  req.Name,
		Address:               req.Address,
		Timezone:              req.Timezone,
		MaxRecall:             req.MaxRecall,
		RecallCooldownSeconds: req.RecallCooldownSeconds,
		RequeueGraceMinutes:   req.RequeueGraceMinutes,
		IsActive:              req.IsActive,
	})
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, branch)
}
