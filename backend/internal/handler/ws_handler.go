package handler

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/middleware"
	"github.com/qflow/backend/internal/service"
	"github.com/qflow/backend/internal/ws"
)

const wsTicketTTL = 30 * time.Second

// WSHandler manages WebSocket handshake tickets, WebSocket upgrades + SNAPSHOT_SYNC, and display snapshots.
type WSHandler struct {
	hub            *ws.Hub
	ticketStore    domain.WSTicketStore
	authSvc        *service.AuthService
	deviceAuthSvc  *service.DeviceAuthService
	snapshotSvc    *service.SnapshotService
	queueSvc       *service.QueueService
	allowedOrigins []string
}

func NewWSHandler(
	hub *ws.Hub,
	ticketStore domain.WSTicketStore,
	authSvc *service.AuthService,
	deviceAuthSvc *service.DeviceAuthService,
	snapshotSvc *service.SnapshotService,
	queueSvc *service.QueueService,
) *WSHandler {
	return &WSHandler{
		hub:            hub,
		ticketStore:    ticketStore,
		authSvc:        authSvc,
		deviceAuthSvc:  deviceAuthSvc,
		snapshotSvc:    snapshotSvc,
		queueSvc:       queueSvc,
		allowedOrigins: middleware.ParseAllowedOrigins(),
	}
}

type issueWSTicketRequest struct {
	Scope         string  `json:"scope" binding:"required"` // "display", "staff", "counter", "journey"
	BranchID      *string `json:"branch_id"`
	BranchCode    *string `json:"branch_code"`
	CounterID     *string `json:"counter_id"`
	TrackingToken *string `json:"tracking_token"`
}

func (h *WSHandler) IssueWSTicket(c *gin.Context) {
	var req issueWSTicketRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		Error(c, domain.ErrValidation("invalid ws ticket payload", map[string]any{"reason": err.Error()}))
		return
	}

	scope := strings.ToLower(strings.TrimSpace(req.Scope))

	// Public visitor tracker room: requires valid tracking_token, no user/device login needed.
	if scope == "journey" {
		if req.TrackingToken == nil || strings.TrimSpace(*req.TrackingToken) == "" {
			Error(c, domain.ErrValidation("tracking_token is required for journey scope", map[string]any{"field": "tracking_token"}))
			return
		}
		token := strings.TrimSpace(*req.TrackingToken)
		track, err := h.queueSvc.TrackJourney(c.Request.Context(), token)
		if err != nil {
			Error(c, err)
			return
		}
		bID := track.Branch.ID
		payload := domain.WSTicketPayload{
			Room:          ws.JourneyRoom(token),
			BranchID:      &bID,
			Role:          domain.RoleVisitor,
			TrackingToken: token,
		}
		h.saveAndRespondWSTicket(c, payload)
		return
	}

	// Authenticated staff, admin, or display/kiosk device scopes.
	actor, err := h.authenticateCaller(c)
	if err != nil {
		Error(c, err)
		return
	}

	targetBranchID, err := h.resolveTargetBranchID(c.Request.Context(), actor, req.BranchID, req.BranchCode)
	if err != nil {
		Error(c, err)
		return
	}
	if actor.Role != domain.RoleSuperAdmin {
		if actor.BranchID == nil || *actor.BranchID != targetBranchID {
			Error(c, domain.ErrForbidden("cross-branch websocket ticket denied"))
			return
		}
	}

	var room string
	switch scope {
	case "display":
		room = ws.BranchDisplayRoom(targetBranchID.String())
	case "staff":
		if actor.Role != domain.RoleSuperAdmin && actor.Role != domain.RoleBranchAdmin && actor.Role != domain.RoleCounterStaff {
			Error(c, domain.ErrForbidden("staff scope requires staff or admin role"))
			return
		}
		room = ws.BranchStaffRoom(targetBranchID.String())
	case "counter":
		if actor.Role != domain.RoleSuperAdmin && actor.Role != domain.RoleBranchAdmin && actor.Role != domain.RoleCounterStaff {
			Error(c, domain.ErrForbidden("counter scope requires staff or admin role"))
			return
		}
		if req.CounterID == nil || strings.TrimSpace(*req.CounterID) == "" {
			Error(c, domain.ErrValidation("counter_id is required for counter scope", map[string]any{"field": "counter_id"}))
			return
		}
		cid, err := uuid.Parse(strings.TrimSpace(*req.CounterID))
		if err != nil {
			Error(c, domain.ErrValidation("invalid counter_id", map[string]any{"field": "counter_id"}))
			return
		}
		room = ws.BranchCounterRoom(targetBranchID.String(), cid.String())
	default:
		Error(c, domain.ErrValidation("scope must be display, staff, counter, or journey", map[string]any{"field": "scope"}))
		return
	}

	payload := domain.WSTicketPayload{
		Room:     room,
		BranchID: &targetBranchID,
		Role:     actor.Role,
	}
	h.saveAndRespondWSTicket(c, payload)
}

func (h *WSHandler) Upgrade(c *gin.Context) {
	origin := c.GetHeader("Origin")
	if origin != "" && !middleware.IsOriginAllowed(origin, h.allowedOrigins) {
		Error(c, domain.ErrForbidden("websocket origin not allowed"))
		return
	}

	ticketStr := strings.TrimSpace(c.Query("ticket"))
	if ticketStr == "" {
		Error(c, domain.ErrUnauthorized("missing websocket ticket"))
		return
	}

	ticketPayload, err := h.ticketStore.Consume(c.Request.Context(), ticketStr)
	if err != nil {
		Error(c, err)
		return
	}

	upgrader := ws.NewUpgrader(func(r *http.Request) bool {
		reqOrigin := r.Header.Get("Origin")
		if reqOrigin == "" {
			return true
		}
		return middleware.IsOriginAllowed(reqOrigin, h.allowedOrigins)
	})
	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}

	client := ws.NewClient(h.hub, conn)
	rooms := []string{ticketPayload.Room}
	if strings.Contains(ticketPayload.Room, ":counter:") && ticketPayload.BranchID != nil {
		rooms = append(rooms, ws.BranchStaffRoom(ticketPayload.BranchID.String()))
	}
	h.hub.Register(client, rooms)
	client.StartPumps()

	// Send initial SNAPSHOT_SYNC immediately after upgrade.
	env, err := h.buildSnapshotEvent(c.Request.Context(), ticketPayload)
	if err != nil {
		slog.Warn("failed to build initial ws SNAPSHOT_SYNC", "room", ticketPayload.Room, "error", err)
		return
	}
	raw, err := json.Marshal(env)
	if err != nil {
		slog.Warn("failed to marshal initial ws SNAPSHOT_SYNC", "room", ticketPayload.Room, "error", err)
		return
	}
	h.hub.SendToClient(client, raw)
}

func (h *WSHandler) GetDisplaySnapshot(c *gin.Context) {
	branchCode := c.Param("branchCode")
	includeStaff := false
	if actor, ok := middleware.ActorFromContext(c); ok {
		if actor.Role == domain.RoleSuperAdmin || actor.Role == domain.RoleBranchAdmin || actor.Role == domain.RoleCounterStaff {
			includeStaff = true
		}
	}

	snap, err := h.snapshotSvc.GetDisplaySnapshotByBranchCode(c.Request.Context(), branchCode, includeStaff)
	if err != nil {
		Error(c, err)
		return
	}
	if actor, ok := middleware.ActorFromContext(c); ok && actor.Role != domain.RoleSuperAdmin {
		if actor.BranchID == nil || *actor.BranchID != snap.Branch.ID {
			Error(c, domain.ErrForbidden("cross-branch display snapshot access denied"))
			return
		}
	}

	Success(c, http.StatusOK, snap)
}

func (h *WSHandler) saveAndRespondWSTicket(c *gin.Context, payload domain.WSTicketPayload) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		Error(c, domain.NewAppError(domain.ErrCodeInternal, "failed to generate ws ticket", nil))
		return
	}
	ticket := base64.RawURLEncoding.EncodeToString(buf)
	if err := h.ticketStore.Save(c.Request.Context(), ticket, payload, wsTicketTTL); err != nil {
		Error(c, err)
		return
	}
	Success(c, http.StatusOK, gin.H{
		"ticket":     ticket,
		"expires_in": int(wsTicketTTL.Seconds()),
		"room":       payload.Room,
	})
}

func (h *WSHandler) authenticateCaller(c *gin.Context) (*domain.Actor, error) {
	if rawDev := strings.TrimSpace(c.GetHeader("X-Device-Token")); rawDev != "" {
		return h.deviceAuthSvc.AuthenticateDeviceToken(c.Request.Context(), rawDev)
	}
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if header == "" {
		return nil, domain.ErrUnauthorized("Authorization or X-Device-Token is required")
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return nil, domain.ErrUnauthorized("invalid Authorization Bearer format")
	}
	claims, err := h.authSvc.ParseAccessToken(strings.TrimSpace(parts[1]))
	if err != nil {
		return nil, err
	}
	uid := claims.UserID
	return &domain.Actor{
		UserID:   &uid,
		BranchID: claims.BranchID,
		Role:     claims.Role,
		Username: claims.Username,
	}, nil
}

func (h *WSHandler) resolveTargetBranchID(ctx context.Context, actor *domain.Actor, branchIDStr, branchCodeStr *string) (uuid.UUID, error) {
	if branchIDStr != nil && strings.TrimSpace(*branchIDStr) != "" {
		id, err := uuid.Parse(strings.TrimSpace(*branchIDStr))
		if err != nil {
			return uuid.Nil, domain.ErrValidation("invalid branch_id", map[string]any{"field": "branch_id"})
		}
		return id, nil
	}
	if branchCodeStr != nil && strings.TrimSpace(*branchCodeStr) != "" {
		snap, err := h.snapshotSvc.GetDisplaySnapshotByBranchCode(ctx, *branchCodeStr, false)
		if err != nil {
			return uuid.Nil, err
		}
		return snap.Branch.ID, nil
	}
	if actor.BranchID != nil {
		return *actor.BranchID, nil
	}
	return uuid.Nil, domain.ErrValidation("branch_id or branch_code is required", nil)
}

func (h *WSHandler) buildSnapshotEvent(ctx context.Context, ticketPayload *domain.WSTicketPayload) (domain.EventEnvelope, error) {
	var branchIDStr string
	if ticketPayload.BranchID != nil {
		branchIDStr = ticketPayload.BranchID.String()
	}

	var payload any
	if ticketPayload.TrackingToken != "" {
		track, err := h.snapshotSvc.GetJourneySnapshot(ctx, ticketPayload.TrackingToken)
		if err != nil {
			return domain.EventEnvelope{}, err
		}
		payload = map[string]any{"journey_detail": track}
	} else if ticketPayload.BranchID != nil {
		includeStaff := ticketPayload.Role == domain.RoleSuperAdmin ||
			ticketPayload.Role == domain.RoleBranchAdmin ||
			ticketPayload.Role == domain.RoleCounterStaff
		snap, err := h.snapshotSvc.GetDisplaySnapshotByBranchID(ctx, *ticketPayload.BranchID, includeStaff)
		if err != nil {
			return domain.EventEnvelope{}, err
		}
		payload = snap
	}

	return domain.EventEnvelope{
		EventID:   "evt_" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16],
		Type:      domain.EventSnapshotSync,
		BranchID:  branchIDStr,
		Timestamp: time.Now(),
		Version:   1,
		Payload:   payload,
	}, nil
}
