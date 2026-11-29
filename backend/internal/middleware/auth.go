package middleware

import (
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/service"
)

const ContextKeyActor = "auth_actor"

// ActorFromContext extracts the authenticated domain.Actor from Gin context.
func ActorFromContext(c *gin.Context) (*domain.Actor, bool) {
	v, exists := c.Get(ContextKeyActor)
	if !exists {
		return nil, false
	}
	actor, ok := v.(*domain.Actor)
	return actor, ok && actor != nil
}

// AuthMiddleware validates JWT Bearer tokens and attaches domain.Actor to context.
func AuthMiddleware(authSvc *service.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, appErr := authenticateBearer(c, authSvc)
		if appErr != nil {
			abortError(c, http.StatusUnauthorized, appErr)
			return
		}
		c.Set(ContextKeyActor, actor)
		c.Next()
	}
}

// DeviceTokenMiddleware validates X-Device-Token headers for web kiosk and display clients.
func DeviceTokenMiddleware(deviceAuthSvc *service.DeviceAuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		rawToken := strings.TrimSpace(c.GetHeader("X-Device-Token"))
		if rawToken == "" {
			abortError(c, http.StatusUnauthorized, domain.ErrUnauthorized("X-Device-Token header is required"))
			return
		}
		actor, err := deviceAuthSvc.AuthenticateDeviceToken(c.Request.Context(), rawToken)
		if err != nil {
			abortError(c, http.StatusUnauthorized, domain.ErrUnauthorized("invalid device token"))
			return
		}
		c.Set(ContextKeyActor, actor)
		c.Next()
	}
}

// AuthOrDeviceMiddleware accepts either a JWT Bearer token or an X-Device-Token header.
func AuthOrDeviceMiddleware(authSvc *service.AuthService, deviceAuthSvc *service.DeviceAuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		if rawDevice := strings.TrimSpace(c.GetHeader("X-Device-Token")); rawDevice != "" {
			actor, err := deviceAuthSvc.AuthenticateDeviceToken(c.Request.Context(), rawDevice)
			if err != nil {
				abortError(c, http.StatusUnauthorized, domain.ErrUnauthorized("invalid device token"))
				return
			}
			c.Set(ContextKeyActor, actor)
			c.Next()
			return
		}

		actor, appErr := authenticateBearer(c, authSvc)
		if appErr != nil {
			abortError(c, http.StatusUnauthorized, appErr)
			return
		}
		c.Set(ContextKeyActor, actor)
		c.Next()
	}
}

// RequireRoles restricts access to callers possessing one of the allowed roles.
func RequireRoles(roles ...domain.Role) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := ActorFromContext(c)
		if !ok {
			abortError(c, http.StatusUnauthorized, domain.ErrUnauthorized("authentication required"))
			return
		}
		if !slices.Contains(roles, actor.Role) {
			abortError(c, http.StatusForbidden, domain.ErrForbidden("insufficient role permissions"))
			return
		}
		c.Next()
	}
}

// BranchScopeMiddleware enforces that non-super_admin callers only access their own branchId route parameter.
func BranchScopeMiddleware(paramName string) gin.HandlerFunc {
	return func(c *gin.Context) {
		actor, ok := ActorFromContext(c)
		if !ok {
			abortError(c, http.StatusUnauthorized, domain.ErrUnauthorized("authentication required"))
			return
		}
		if actor.Role == domain.RoleSuperAdmin {
			c.Next()
			return
		}

		rawBranchID := c.Param(paramName)
		targetBranchID, err := uuid.Parse(rawBranchID)
		if err != nil {
			abortError(c, http.StatusBadRequest, domain.ErrValidation("invalid branch id parameter", map[string]any{"param": paramName}))
			return
		}

		if actor.BranchID == nil || *actor.BranchID != targetBranchID {
			abortError(c, http.StatusForbidden, domain.ErrForbidden("cross-branch access is forbidden"))
			return
		}
		c.Next()
	}
}

func authenticateBearer(c *gin.Context, authSvc *service.AuthService) (*domain.Actor, *domain.AppError) {
	header := strings.TrimSpace(c.GetHeader("Authorization"))
	if header == "" {
		return nil, domain.ErrUnauthorized("Authorization header is required")
	}
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
		return nil, domain.ErrUnauthorized("invalid Authorization Bearer format")
	}

	claims, err := authSvc.ParseAccessToken(strings.TrimSpace(parts[1]))
	if err != nil {
		return nil, domain.ErrUnauthorized("invalid or expired access token")
	}

	userID := claims.UserID
	return &domain.Actor{
		UserID:   &userID,
		BranchID: claims.BranchID,
		Role:     claims.Role,
		Username: claims.Username,
		IsDevice: false,
	}, nil
}

func abortError(c *gin.Context, status int, appErr *domain.AppError) {
	c.AbortWithStatusJSON(status, gin.H{
		"error": gin.H{
			"code":    appErr.Code,
			"message": appErr.Message,
			"details": appErr.Details,
		},
	})
}
