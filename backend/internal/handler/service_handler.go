package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/middleware"
	"github.com/qflow/backend/internal/service"
)

// ServiceHandler handles branch service/department catalog endpoints.
type ServiceHandler struct {
	svc *service.ServiceCatalogService
}

func NewServiceHandler(svc *service.ServiceCatalogService) *ServiceHandler {
	return &ServiceHandler{svc: svc}
}

type createServiceRequest struct {
	Code               string `json:"code" binding:"required"`
	Name               string `json:"name" binding:"required"`
	Prefix             string `json:"prefix" binding:"required"`
	AvgServiceSeconds  *int   `json:"avg_service_seconds"`
	PriorityRatioLimit *int   `json:"priority_ratio_limit"`
	OpenTime           string `json:"open_time"`
	CloseTime          string `json:"close_time"`
	IsActive           *bool  `json:"is_active"`
}

type updateServiceRequest struct {
	Code               *string `json:"code"`
	Name               *string `json:"name"`
	Prefix             *string `json:"prefix"`
	AvgServiceSeconds  *int    `json:"avg_service_seconds"`
	PriorityRatioLimit *int    `json:"priority_ratio_limit"`
	OpenTime           *string `json:"open_time"`
	CloseTime          *string `json:"close_time"`
	IsActive           *bool   `json:"is_active"`
}

func (h *ServiceHandler) ListByBranch(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	branchID, err := uuid.Parse(c.Param("branchId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid branchId", nil))
		return
	}

	services, err := h.svc.ListByBranch(c.Request.Context(), actor, branchID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, services)
}

func (h *ServiceHandler) Create(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	branchID, err := uuid.Parse(c.Param("branchId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid branchId", nil))
		return
	}

	var req createServiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, domain.ErrValidation("invalid service payload", map[string]any{"reason": err.Error()}))
		return
	}

	svc, err := h.svc.Create(c.Request.Context(), actor, branchID, service.CreateServiceInput{
		Code:               req.Code,
		Name:               req.Name,
		Prefix:             req.Prefix,
		AvgServiceSeconds:  req.AvgServiceSeconds,
		PriorityRatioLimit: req.PriorityRatioLimit,
		OpenTime:           req.OpenTime,
		CloseTime:          req.CloseTime,
		IsActive:           req.IsActive,
	})
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusCreated, svc)
}

func (h *ServiceHandler) Update(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	serviceID, err := uuid.Parse(c.Param("serviceId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid serviceId", nil))
		return
	}

	var req updateServiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, domain.ErrValidation("invalid service update payload", map[string]any{"reason": err.Error()}))
		return
	}

	svc, err := h.svc.Update(c.Request.Context(), actor, serviceID, service.UpdateServiceInput{
		Code:               req.Code,
		Name:               req.Name,
		Prefix:             req.Prefix,
		AvgServiceSeconds:  req.AvgServiceSeconds,
		PriorityRatioLimit: req.PriorityRatioLimit,
		OpenTime:           req.OpenTime,
		CloseTime:          req.CloseTime,
		IsActive:           req.IsActive,
	})
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, svc)
}

func (h *ServiceHandler) Delete(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	serviceID, err := uuid.Parse(c.Param("serviceId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid serviceId", nil))
		return
	}

	svc, err := h.svc.Deactivate(c.Request.Context(), actor, serviceID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, svc)
}
