package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/middleware"
	"github.com/qflow/backend/internal/service"
)

// DeviceHandler handles IoT device registration, listing, and secret rotation endpoints.
type DeviceHandler struct {
	svc *service.DeviceService
}

func NewDeviceHandler(svc *service.DeviceService) *DeviceHandler {
	return &DeviceHandler{svc: svc}
}

type registerDeviceRequest struct {
	DeviceUID       string            `json:"device_uid" binding:"required"`
	DeviceType      domain.DeviceType `json:"device_type" binding:"required"`
	CounterID       *string           `json:"counter_id"`
	FirmwareVersion *string           `json:"firmware_version"`
}

func (h *DeviceHandler) ListByBranch(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	branchID, err := uuid.Parse(c.Param("branchId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid branchId", nil))
		return
	}

	devices, err := h.svc.ListByBranch(c.Request.Context(), actor, branchID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, devices)
}

func (h *DeviceHandler) Register(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	branchID, err := uuid.Parse(c.Param("branchId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid branchId", nil))
		return
	}

	var req registerDeviceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, domain.ErrValidation("invalid device payload", map[string]any{"reason": err.Error()}))
		return
	}

	var counterID *uuid.UUID
	if req.CounterID != nil && *req.CounterID != "" {
		parsed, err := uuid.Parse(*req.CounterID)
		if err != nil {
			Error(c, domain.ErrValidation("invalid counter_id", map[string]any{"field": "counter_id"}))
			return
		}
		counterID = &parsed
	}

	res, err := h.svc.RegisterDevice(c.Request.Context(), actor, branchID, service.RegisterDeviceInput{
		DeviceUID:       req.DeviceUID,
		DeviceType:      req.DeviceType,
		CounterID:       counterID,
		FirmwareVersion: req.FirmwareVersion,
	})
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusCreated, res)
}

func (h *DeviceHandler) RotateSecret(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	deviceID, err := uuid.Parse(c.Param("deviceId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid deviceId", nil))
		return
	}

	res, err := h.svc.RotateSecret(c.Request.Context(), actor, deviceID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, res)
}
