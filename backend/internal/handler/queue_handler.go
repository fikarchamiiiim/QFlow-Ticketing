package handler

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/middleware"
	"github.com/qflow/backend/internal/service"
)

// QueueHandler handles Kiosk, Public Tracker, Counter Call Next, and Ticket Lifecycle endpoints.
type QueueHandler struct {
	svc *service.QueueService
}

func NewQueueHandler(svc *service.QueueService) *QueueHandler {
	return &QueueHandler{svc: svc}
}

type issueTicketRequest struct {
	ServiceID    string                `json:"service_id" binding:"required"`
	Priority     domain.TicketPriority `json:"priority"`
	VisitorLabel *string               `json:"visitor_label"`
}

type holdTicketRequest struct {
	Reason string `json:"reason"`
}

type resumeTicketRequest struct {
	CounterID *string `json:"counter_id"`
}

type transferTicketRequest struct {
	TargetServiceID string                `json:"target_service_id" binding:"required"`
	Priority        domain.TicketPriority `json:"priority"`
}

type cancelTicketRequest struct {
	Reason string `json:"reason"`
}

func (h *QueueHandler) GetKioskMenu(c *gin.Context) {
	branchCode := c.Param("branchCode")
	menu, err := h.svc.GetKioskMenu(c.Request.Context(), branchCode)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, menu)
}

func (h *QueueHandler) IssueTicket(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	branchCode := c.Param("branchCode")

	var req issueTicketRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, domain.ErrValidation("invalid issue ticket payload", map[string]any{"reason": err.Error()}))
		return
	}

	serviceID, err := uuid.Parse(req.ServiceID)
	if err != nil {
		Error(c, domain.ErrValidation("invalid service_id", map[string]any{"field": "service_id"}))
		return
	}

	result, err := h.svc.IssueTicket(c.Request.Context(), actor, branchCode, service.IssueTicketInput{
		ServiceID:    serviceID,
		Priority:     req.Priority,
		VisitorLabel: req.VisitorLabel,
	})
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusCreated, result)
}

func (h *QueueHandler) TrackJourney(c *gin.Context) {
	token := c.Param("trackingToken")
	result, err := h.svc.TrackJourney(c.Request.Context(), token)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, result)
}

func (h *QueueHandler) CallNext(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	counterID, err := uuid.Parse(c.Param("counterId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid counterId", nil))
		return
	}

	ticket, err := h.svc.CallNextTicket(c.Request.Context(), actor, counterID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, ticket)
}

func (h *QueueHandler) Recall(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	ticketID, err := uuid.Parse(c.Param("ticketId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid ticketId", nil))
		return
	}

	ticket, err := h.svc.RecallTicket(c.Request.Context(), actor, ticketID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, ticket)
}

func (h *QueueHandler) Serve(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	ticketID, err := uuid.Parse(c.Param("ticketId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid ticketId", nil))
		return
	}

	ticket, err := h.svc.StartServing(c.Request.Context(), actor, ticketID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, ticket)
}

func (h *QueueHandler) Hold(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	ticketID, err := uuid.Parse(c.Param("ticketId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid ticketId", nil))
		return
	}

	var req holdTicketRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		Error(c, domain.ErrValidation("invalid hold payload", map[string]any{"reason": err.Error()}))
		return
	}

	ticket, err := h.svc.HoldTicket(c.Request.Context(), actor, ticketID, req.Reason)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, ticket)
}

func (h *QueueHandler) Resume(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	ticketID, err := uuid.Parse(c.Param("ticketId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid ticketId", nil))
		return
	}

	var req resumeTicketRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		Error(c, domain.ErrValidation("invalid resume payload", map[string]any{"reason": err.Error()}))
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

	ticket, err := h.svc.ResumeTicket(c.Request.Context(), actor, ticketID, counterID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, ticket)
}

func (h *QueueHandler) Skip(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	ticketID, err := uuid.Parse(c.Param("ticketId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid ticketId", nil))
		return
	}

	ticket, err := h.svc.SkipTicket(c.Request.Context(), actor, ticketID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, ticket)
}

func (h *QueueHandler) Requeue(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	ticketID, err := uuid.Parse(c.Param("ticketId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid ticketId", nil))
		return
	}

	ticket, err := h.svc.RequeueTicket(c.Request.Context(), actor, ticketID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, ticket)
}

func (h *QueueHandler) Complete(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	ticketID, err := uuid.Parse(c.Param("ticketId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid ticketId", nil))
		return
	}

	ticket, err := h.svc.CompleteTicket(c.Request.Context(), actor, ticketID)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, ticket)
}

func (h *QueueHandler) Transfer(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	ticketID, err := uuid.Parse(c.Param("ticketId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid ticketId", nil))
		return
	}

	var req transferTicketRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, domain.ErrValidation("invalid transfer payload", map[string]any{"reason": err.Error()}))
		return
	}

	targetServiceID, err := uuid.Parse(req.TargetServiceID)
	if err != nil {
		Error(c, domain.ErrValidation("invalid target_service_id", map[string]any{"field": "target_service_id"}))
		return
	}

	res, err := h.svc.TransferTicket(c.Request.Context(), actor, ticketID, targetServiceID, req.Priority)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, res)
}

func (h *QueueHandler) Cancel(c *gin.Context) {
	actor, _ := middleware.ActorFromContext(c)
	ticketID, err := uuid.Parse(c.Param("ticketId"))
	if err != nil {
		Error(c, domain.ErrValidation("invalid ticketId", nil))
		return
	}

	var req cancelTicketRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		Error(c, domain.ErrValidation("invalid cancel payload", map[string]any{"reason": err.Error()}))
		return
	}

	ticket, err := h.svc.CancelTicket(c.Request.Context(), actor, ticketID, req.Reason)
	if err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, ticket)
}
