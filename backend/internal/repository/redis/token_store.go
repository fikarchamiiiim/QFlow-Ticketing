package redis

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/qflow/backend/internal/domain"
	goredis "github.com/redis/go-redis/v9"
)

const refreshTokenKeyPrefix = "qflow:auth:refresh:"

// TokenStore implements domain.RefreshTokenStore using Redis.
type TokenStore struct {
	rdb *goredis.Client
}

func NewTokenStore(rdb *goredis.Client) *TokenStore {
	return &TokenStore{rdb: rdb}
}

func (s *TokenStore) SaveRefreshToken(ctx context.Context, jti string, userID uuid.UUID, ttl time.Duration) error {
	return s.rdb.Set(ctx, refreshTokenKeyPrefix+jti, userID.String(), ttl).Err()
}

// ConsumeRefreshTokenUserID atomically retrieves and deletes a refresh token JTI so it can only be rotated once.
func (s *TokenStore) ConsumeRefreshTokenUserID(ctx context.Context, jti string) (uuid.UUID, error) {
	val, err := s.rdb.GetDel(ctx, refreshTokenKeyPrefix+jti).Result()
	if errors.Is(err, goredis.Nil) {
		return uuid.Nil, domain.ErrUnauthorized("refresh token is invalid or revoked")
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("consume refresh token from redis: %w", err)
	}
	userID, err := uuid.Parse(val)
	if err != nil {
		return uuid.Nil, domain.ErrUnauthorized("invalid token subject")
	}
	return userID, nil
}

func (s *TokenStore) RevokeRefreshToken(ctx context.Context, jti string) error {
	return s.rdb.Del(ctx, refreshTokenKeyPrefix+jti).Err()
}
