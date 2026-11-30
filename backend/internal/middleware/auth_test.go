package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"github.com/qflow/backend/internal/service"
	"golang.org/x/crypto/bcrypt"
)

type mockUserRepo struct {
	users map[uuid.UUID]domain.User
}

func (m *mockUserRepo) FindByUsername(_ context.Context, username string) (*domain.User, error) {
	for _, u := range m.users {
		if u.Username == username {
			cp := u
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound("not found")
}

func (m *mockUserRepo) FindByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	u, ok := m.users[id]
	if !ok {
		return nil, domain.ErrNotFound("not found")
	}
	cp := u
	return &cp, nil
}

func (m *mockUserRepo) List(_ context.Context, _ *uuid.UUID) ([]domain.User, error) { return nil, nil }
func (m *mockUserRepo) Create(_ context.Context, _ *domain.User) error              { return nil }

type mockTokenStore struct{}

func (m *mockTokenStore) SaveRefreshToken(_ context.Context, _ string, _ uuid.UUID, _ time.Duration) error {
	return nil
}
func (m *mockTokenStore) ConsumeRefreshTokenUserID(_ context.Context, _ string) (uuid.UUID, error) {
	return uuid.Nil, domain.ErrUnauthorized("missing")
}
func (m *mockTokenStore) RevokeRefreshToken(_ context.Context, _ string) error { return nil }

type mockDeviceRepo struct {
	devices map[string]domain.IoTDevice
}

func (m *mockDeviceRepo) ListByBranch(_ context.Context, _ uuid.UUID) ([]domain.IoTDevice, error) {
	return nil, nil
}
func (m *mockDeviceRepo) FindByID(_ context.Context, _ uuid.UUID) (*domain.IoTDevice, error) {
	return nil, domain.ErrNotFound("not found")
}
func (m *mockDeviceRepo) FindByUID(_ context.Context, uid string) (*domain.IoTDevice, error) {
	d, ok := m.devices[uid]
	if !ok {
		return nil, domain.ErrNotFound("not found")
	}
	cp := d
	return &cp, nil
}
func (m *mockDeviceRepo) Create(_ context.Context, _ *domain.IoTDevice) error { return nil }
func (m *mockDeviceRepo) UpdateSecretHash(_ context.Context, _ uuid.UUID, _ string, _ time.Time) error {
	return nil
}
func (m *mockDeviceRepo) UpdatePresence(_ context.Context, _ string, _ domain.DeviceStatus, _ time.Time, _ *string, _ map[string]any) error {
	return nil
}
func (m *mockDeviceRepo) UpsertByUID(_ context.Context, _ *domain.IoTDevice) error { return nil }

func TestBranchScopeAndRolesMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	branchA := uuid.New()
	branchB := uuid.New()
	hash, _ := bcrypt.GenerateFromPassword([]byte("Password123!"), bcrypt.MinCost)

	adminA := domain.User{
		ID:           uuid.New(),
		BranchID:     &branchA,
		Username:     "admin_a",
		PasswordHash: string(hash),
		Role:         domain.RoleBranchAdmin,
		IsActive:     true,
	}
	superAdmin := domain.User{
		ID:           uuid.New(),
		Username:     "superadmin",
		PasswordHash: string(hash),
		Role:         domain.RoleSuperAdmin,
		IsActive:     true,
	}

	userRepo := &mockUserRepo{users: map[uuid.UUID]domain.User{
		adminA.ID:     adminA,
		superAdmin.ID: superAdmin,
	}}
	authSvc := service.NewAuthService(userRepo, &mockTokenStore{}, "test-secret-for-middleware-32bytes", 15*time.Minute, 24*time.Hour)

	adminAToken, err := authSvc.Login(context.Background(), "admin_a", "Password123!")
	if err != nil {
		t.Fatalf("login admin_a: %v", err)
	}
	superToken, err := authSvc.Login(context.Background(), "superadmin", "Password123!")
	if err != nil {
		t.Fatalf("login superadmin: %v", err)
	}

	router := gin.New()
	router.GET("/branches/:branchId/services",
		AuthMiddleware(authSvc),
		RequireRoles(domain.RoleSuperAdmin, domain.RoleBranchAdmin),
		BranchScopeMiddleware("branchId"),
		func(c *gin.Context) { c.Status(http.StatusOK) },
	)

	tests := []struct {
		name       string
		branchID   string
		token      string
		wantStatus int
	}{
		{name: "missing auth", branchID: branchA.String(), token: "", wantStatus: http.StatusUnauthorized},
		{name: "branch_admin own branch", branchID: branchA.String(), token: adminAToken.AccessToken, wantStatus: http.StatusOK},
		{name: "branch_admin cross branch forbidden", branchID: branchB.String(), token: adminAToken.AccessToken, wantStatus: http.StatusForbidden},
		{name: "super_admin any branch", branchID: branchB.String(), token: superToken.AccessToken, wantStatus: http.StatusOK},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/branches/"+tc.branchID+"/services", nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d (body: %s)", tc.wantStatus, w.Code, w.Body.String())
			}
		})
	}
}

func TestDeviceTokenMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)

	branchA := uuid.New()
	secretHash, _ := bcrypt.GenerateFromPassword([]byte("dev-secret-123"), bcrypt.MinCost)
	devRepo := &mockDeviceRepo{
		devices: map[string]domain.IoTDevice{
			"kiosk-a-01": {
				ID:             uuid.New(),
				BranchID:       branchA,
				DeviceUID:      "kiosk-a-01",
				DeviceType:     domain.DeviceKioskWeb,
				AuthSecretHash: string(secretHash),
			},
		},
	}
	devSvc := service.NewDeviceAuthService(devRepo)

	router := gin.New()
	router.GET("/branches/:branchId/services",
		DeviceTokenMiddleware(devSvc),
		BranchScopeMiddleware("branchId"),
		func(c *gin.Context) { c.Status(http.StatusOK) },
	)

	tests := []struct {
		name       string
		header     string
		branchID   uuid.UUID
		wantStatus int
	}{
		{name: "valid device token own branch", header: "kiosk-a-01:dev-secret-123", branchID: branchA, wantStatus: http.StatusOK},
		{name: "valid device token cross branch", header: "kiosk-a-01:dev-secret-123", branchID: uuid.New(), wantStatus: http.StatusForbidden},
		{name: "wrong secret", header: "kiosk-a-01:wrong", branchID: branchA, wantStatus: http.StatusUnauthorized},
		{name: "missing header", header: "", branchID: branchA, wantStatus: http.StatusUnauthorized},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/branches/"+tc.branchID.String()+"/services", nil)
			if tc.header != "" {
				req.Header.Set("X-Device-Token", tc.header)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			if w.Code != tc.wantStatus {
				t.Fatalf("expected status %d, got %d", tc.wantStatus, w.Code)
			}
		})
	}
}
