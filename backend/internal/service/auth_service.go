package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

const (
	tokenTypeAccess  = "access"
	tokenTypeRefresh = "refresh"
)

// AuthTokens holds issued JWT access and refresh tokens.
type AuthTokens struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int64
	User         domain.User
}

// AccessClaims represents decoded JWT access token identity claims.
type AccessClaims struct {
	UserID   uuid.UUID
	BranchID *uuid.UUID
	Role     domain.Role
	Username string
}

type jwtClaims struct {
	BranchID  *string `json:"branch_id,omitempty"`
	Role      string  `json:"role,omitempty"`
	Username  string  `json:"username,omitempty"`
	TokenType string  `json:"type"`
	jwt.RegisteredClaims
}

// AuthService handles user authentication, JWT issuance, and refresh token rotation.
type AuthService struct {
	users      domain.UserRepository
	tokens     domain.RefreshTokenStore
	jwtSecret  []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	now        func() time.Time
}

func NewAuthService(
	users domain.UserRepository,
	tokens domain.RefreshTokenStore,
	jwtSecret string,
	accessTTL, refreshTTL time.Duration,
) *AuthService {
	return &AuthService{
		users:      users,
		tokens:     tokens,
		jwtSecret:  []byte(jwtSecret),
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		now:        time.Now,
	}
}

func (s *AuthService) Login(ctx context.Context, username, password string) (*AuthTokens, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return nil, domain.ErrValidation("username and password are required", nil)
	}

	user, err := s.users.FindByUsername(ctx, username)
	if err != nil {
		var appErr *domain.AppError
		if errors.As(err, &appErr) && appErr.Code == domain.ErrCodeNotFound {
			return nil, domain.ErrUnauthorized("invalid username or password")
		}
		return nil, err
	}
	if !user.IsActive {
		return nil, domain.ErrUnauthorized("user account is inactive")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, domain.ErrUnauthorized("invalid username or password")
	}

	return s.issueTokenPair(ctx, user)
}

func (s *AuthService) Refresh(ctx context.Context, rawRefreshToken string) (*AuthTokens, error) {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return nil, domain.ErrUnauthorized("refresh token is required")
	}

	claims, err := s.parseJWT(rawRefreshToken, tokenTypeRefresh)
	if err != nil {
		return nil, err
	}
	if claims.ID == "" {
		return nil, domain.ErrUnauthorized("invalid refresh token id")
	}

	userID, err := s.tokens.GetRefreshTokenUserID(ctx, claims.ID)
	if err != nil {
		return nil, err
	}
	if userID.String() != claims.Subject {
		return nil, domain.ErrUnauthorized("refresh token subject mismatch")
	}

	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, domain.ErrUnauthorized("user not found")
	}
	if !user.IsActive {
		_ = s.tokens.RevokeRefreshToken(ctx, claims.ID)
		return nil, domain.ErrUnauthorized("user account is inactive")
	}

	// Rotate refresh token: revoke old jti before issuing new pair.
	if err := s.tokens.RevokeRefreshToken(ctx, claims.ID); err != nil {
		return nil, fmt.Errorf("revoke previous refresh token: %w", err)
	}

	return s.issueTokenPair(ctx, user)
}

func (s *AuthService) Logout(ctx context.Context, rawRefreshToken string) error {
	if strings.TrimSpace(rawRefreshToken) == "" {
		return nil
	}
	claims, err := s.parseJWT(rawRefreshToken, tokenTypeRefresh)
	if err != nil || claims.ID == "" {
		return nil
	}
	return s.tokens.RevokeRefreshToken(ctx, claims.ID)
}

func (s *AuthService) ParseAccessToken(rawToken string) (*AccessClaims, error) {
	claims, err := s.parseJWT(rawToken, tokenTypeAccess)
	if err != nil {
		return nil, err
	}

	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return nil, domain.ErrUnauthorized("invalid subject claim")
	}

	var branchID *uuid.UUID
	if claims.BranchID != nil && *claims.BranchID != "" {
		parsed, err := uuid.Parse(*claims.BranchID)
		if err != nil {
			return nil, domain.ErrUnauthorized("invalid branch_id claim")
		}
		branchID = &parsed
	}

	return &AccessClaims{
		UserID:   userID,
		BranchID: branchID,
		Role:     domain.Role(claims.Role),
		Username: claims.Username,
	}, nil
}

func (s *AuthService) Me(ctx context.Context, userID uuid.UUID) (*domain.User, error) {
	user, err := s.users.FindByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if !user.IsActive {
		return nil, domain.ErrUnauthorized("user account is inactive")
	}
	return user, nil
}

func (s *AuthService) issueTokenPair(ctx context.Context, user *domain.User) (*AuthTokens, error) {
	now := s.now()

	var branchStr *string
	if user.BranchID != nil {
		v := user.BranchID.String()
		branchStr = &v
	}

	accessClaims := jwtClaims{
		BranchID:  branchStr,
		Role:      string(user.Role),
		Username:  user.Username,
		TokenType: tokenTypeAccess,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.accessTTL)),
			ID:        uuid.NewString(),
		},
	}
	accessToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims).SignedString(s.jwtSecret)
	if err != nil {
		return nil, fmt.Errorf("sign access token: %w", err)
	}

	refreshJTI := uuid.NewString()
	refreshClaims := jwtClaims{
		TokenType: tokenTypeRefresh,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.refreshTTL)),
			ID:        refreshJTI,
		},
	}
	refreshToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims).SignedString(s.jwtSecret)
	if err != nil {
		return nil, fmt.Errorf("sign refresh token: %w", err)
	}

	if err := s.tokens.SaveRefreshToken(ctx, refreshJTI, user.ID, s.refreshTTL); err != nil {
		return nil, fmt.Errorf("persist refresh token: %w", err)
	}

	return &AuthTokens{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresIn:    int64(s.accessTTL.Seconds()),
		User:         *user,
	}, nil
}

func (s *AuthService) parseJWT(rawToken, expectedType string) (*jwtClaims, error) {
	claims := &jwtClaims{}
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithTimeFunc(s.now),
	)
	token, err := parser.ParseWithClaims(rawToken, claims, func(_ *jwt.Token) (any, error) {
		return s.jwtSecret, nil
	})
	if err != nil || !token.Valid {
		return nil, domain.ErrUnauthorized("invalid or expired token")
	}
	if claims.TokenType != expectedType {
		return nil, domain.ErrUnauthorized("invalid token type")
	}
	return claims, nil
}
