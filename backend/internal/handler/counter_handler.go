package handler

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/middleware"
	"github.com/qflow/backend/internal/service"
)

// CounterHandler handles counter management and status endpoints.
type CounterHandler struct {
	svc *service.CounterService
}

func NewCounterHandler(svc *service.CounterService) *CounterHandler {
	return &CounterHandler{svc: svc}
}

type createCounterRequest struct {
	Code           string                `json:"code" binding:"required"`
	Name           string                `json:"name" binding:"required"`
	Status         *domain.CounterStatus `json:"status"`
	AssignedUserID *uuid.UUID            `json:"assigned_user_id"`
	ServiceIDs     []uuid.UUID           `json:"service_ids"`
}

type nullableUUID struct {
	Set   bool
	Value *uuid.UUID
}

func (n *nullableUUID) UnmarshalJSON(data []byte) error {
	n.Set = true
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		n.Value = nil
		return nil
	}
	var id uuid.UUID
	if err := json.Unmarshal(data, &id); err != nil {
		return err
	}
	n.Value = &id
	return nil
}

type updateCounterRequest struct {
	Code           *string               `json:"code"`
	Name           *string               `json:"name"`
	Status         *domain.CounterStatus `json:"status"`
	AssignedUserID nullableUUID          `json:"assigned_user_id"`
	ServiceIDs     *[]uuid.UUID          `json:"service_ids"`
}

func (h *CounterHandler) ListByBranch(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	branchID, err := uuid.Parse(c.Param("branchId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid branchId", nil))
		return
	}

	counters, err := h.svc.ListByBranch(c.Request.Context(), actor, branchID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, counters)
}

func (h *CounterHandler) Create(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	branchID, err := uuid.Parse(c.Param("branchId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid branchId", nil))
		return
	}

	var req createCounterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, domain.ErrValidation("invalid counter payload", map[string]any{"reason": err.Error()}))
		return
	}

	counter, err := h.svc.Create(c.Request.Context(), actor, branchID, service.CreateCounterInput{
		Code:           req.Code,
		Name:           req.Name,
		Status:         req.Status,
		AssignedUserID: req.AssignedUserID,
		ServiceIDs:     req.ServiceIDs,
	})
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusCreated, counter)
}

func (h *CounterHandler) Update(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	counterID, err := uuid.Parse(c.Param("counterId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid counterId", nil))
		return
	}

	var req updateCounterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, domain.ErrValidation("invalid counter update payload", map[string]any{"reason": err.Error()}))
		return
	}

	in := service.UpdateCounterInput{
		Code:              req.Code,
		Name:              req.Name,
		Status:            req.Status,
		AssignedUserID:    req.AssignedUserID.Value,
		HasAssignedUserID: req.AssignedUserID.Set,
	}
	if req.ServiceIDs != nil {
		in.HasServiceIDs = true
		in.ServiceIDs = *req.ServiceIDs
	}

	counter, err := h.svc.Update(c.Request.Context(), actor, counterID, in)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, counter)
}
