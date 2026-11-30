package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

type stubUserRepo struct {
	users map[uuid.UUID]domain.User
}

func newStubUserRepo(users ...domain.User) *stubUserRepo {
	m := make(map[uuid.UUID]domain.User, len(users))
	for _, u := range users {
		m[u.ID] = u
	}
	return &stubUserRepo{users: m}
}

func (r *stubUserRepo) FindByUsername(_ context.Context, username string) (*domain.User, error) {
	for _, u := range r.users {
		if u.Username == username {
			cp := u
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound("user not found")
}

func (r *stubUserRepo) FindByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	u, ok := r.users[id]
	if !ok {
		return nil, domain.ErrNotFound("user not found")
	}
	cp := u
	return &cp, nil
}

func (r *stubUserRepo) List(_ context.Context, branchID *uuid.UUID) ([]domain.User, error) {
	var out []domain.User
	for _, u := range r.users {
		if branchID != nil && (u.BranchID == nil || *u.BranchID != *branchID) {
			continue
		}
		out = append(out, u)
	}
	return out, nil
}

func (r *stubUserRepo) Create(_ context.Context, user *domain.User) error {
	for _, u := range r.users {
		if u.Username == user.Username {
			return domain.ErrConflict("username exists", nil)
		}
	}
	r.users[user.ID] = *user
	return nil
}

type stubTokenStore struct {
	mu     sync.Mutex
	tokens map[string]uuid.UUID
}

func newStubTokenStore() *stubTokenStore {
	return &stubTokenStore{tokens: make(map[string]uuid.UUID)}
}

func (s *stubTokenStore) SaveRefreshToken(_ context.Context, jti string, userID uuid.UUID, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[jti] = userID
	return nil
}

func (s *stubTokenStore) ConsumeRefreshTokenUserID(_ context.Context, jti string) (uuid.UUID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.tokens[jti]
	if !ok {
		return uuid.Nil, domain.ErrUnauthorized("revoked or missing refresh token")
	}
	delete(s.tokens, jti)
	return id, nil
}

func (s *stubTokenStore) RevokeRefreshToken(_ context.Context, jti string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tokens, jti)
	return nil
}

func TestAuthService_Login(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("Secret123!"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	branchID := uuid.New()
	activeUser := domain.User{
		ID:           uuid.New(),
		BranchID:     &branchID,
		Username:     "staff1",
		FullName:     "Staff Satu",
		PasswordHash: string(hash),
		Role:         domain.RoleCounterStaff,
		IsActive:     true,
	}
	inactiveUser := domain.User{
		ID:           uuid.New(),
		BranchID:     &branchID,
		Username:     "inactive1",
		FullName:     "Inactive",
		PasswordHash: string(hash),
		Role:         domain.RoleCounterStaff,
		IsActive:     false,
	}

	repo := newStubUserRepo(activeUser, inactiveUser)
	store := newStubTokenStore()
	svc := NewAuthService(repo, store, "test-jwt-secret-key-32-bytes-min", 15*time.Minute, 7*24*time.Hour)

	tests := []struct {
		name     string
		username string
		password string
		wantCode string
	}{
		{name: "valid credentials", username: "staff1", password: "Secret123!"},
		{name: "wrong password", username: "staff1", password: "WrongPassword", wantCode: domain.ErrCodeUnauthorized},
		{name: "unknown user", username: "ghost", password: "Secret123!", wantCode: domain.ErrCodeUnauthorized},
		{name: "inactive user", username: "inactive1", password: "Secret123!", wantCode: domain.ErrCodeUnauthorized},
		{name: "empty username", username: "", password: "Secret123!", wantCode: domain.ErrCodeValidation},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tokens, err := svc.Login(context.Background(), tc.username, tc.password)
			if tc.wantCode == "" {
				if err != nil {
					t.Fatalf("expected nil error, got %v", err)
				}
				if tokens.AccessToken == "" || tokens.RefreshToken == "" {
					t.Fatalf("expected both access and refresh tokens")
				}
				claims, err := svc.ParseAccessToken(tokens.AccessToken)
				if err != nil {
					t.Fatalf("ParseAccessToken failed: %v", err)
				}
				if claims.UserID != activeUser.ID || claims.Role != domain.RoleCounterStaff {
					t.Fatalf("unexpected claims: %+v", claims)
				}
				return
			}

			var appErr *domain.AppError
			if !errors.As(err, &appErr) || appErr.Code != tc.wantCode {
				t.Fatalf("expected error code %s, got %v", tc.wantCode, err)
			}
		})
	}
}

func TestAuthService_RefreshAndExpiryAndRevocation(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("Secret123!"), bcrypt.MinCost)
	user := domain.User{
		ID:           uuid.New(),
		Username:     "superadmin",
		FullName:     "Super Admin",
		PasswordHash: string(hash),
		Role:         domain.RoleSuperAdmin,
		IsActive:     true,
	}

	repo := newStubUserRepo(user)
	store := newStubTokenStore()
	svc := NewAuthService(repo, store, "test-jwt-secret-key-32-bytes-min", 15*time.Minute, 24*time.Hour)

	currentTime := time.Date(2026, 11, 28, 8, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return currentTime }

	initial, err := svc.Login(context.Background(), "superadmin", "Secret123!")
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}

	// Expired access token check
	svc.now = func() time.Time { return currentTime.Add(20 * time.Minute) }
	if _, err := svc.ParseAccessToken(initial.AccessToken); err == nil {
		t.Fatalf("expected expired access token error")
	}

	// Refresh succeeds and rotates token
	rotated, err := svc.Refresh(context.Background(), initial.RefreshToken)
	if err != nil {
		t.Fatalf("refresh failed: %v", err)
	}
	if rotated.RefreshToken == initial.RefreshToken {
		t.Fatalf("expected rotated refresh token to differ from initial")
	}

	// Reusing old refresh token must fail
	if _, err := svc.Refresh(context.Background(), initial.RefreshToken); err == nil {
		t.Fatalf("expected reused refresh token to be rejected")
	}

	// Logout revokes active refresh token
	if err := svc.Logout(context.Background(), rotated.RefreshToken); err != nil {
		t.Fatalf("logout failed: %v", err)
	}
	if _, err := svc.Refresh(context.Background(), rotated.RefreshToken); err == nil {
		t.Fatalf("expected revoked refresh token to be rejected after logout")
	}
}

func TestAuthService_ConcurrentRefreshOnlyOneSucceeds(t *testing.T) {
	hash, _ := bcrypt.GenerateFromPassword([]byte("Secret123!"), bcrypt.MinCost)
	user := domain.User{
		ID:           uuid.New(),
		Username:     "concurrent_admin",
		FullName:     "Concurrent Admin",
		PasswordHash: string(hash),
		Role:         domain.RoleSuperAdmin,
		IsActive:     true,
	}

	repo := newStubUserRepo(user)
	store := newStubTokenStore()
	svc := NewAuthService(repo, store, "test-jwt-secret-key-32-bytes-min", 15*time.Minute, 24*time.Hour)

	initial, err := svc.Login(context.Background(), "concurrent_admin", "Secret123!")
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}

	const workers = 10
	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.Refresh(context.Background(), initial.RefreshToken); err == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if successes != 1 {
		t.Fatalf("expected exactly 1 concurrent refresh to succeed, got %d", successes)
	}
}
