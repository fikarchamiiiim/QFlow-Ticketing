package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/qflow/backend/internal/domain"
)

type stubRateLimiterStore struct {
	mu     sync.Mutex
	counts map[string]int
}

func (s *stubRateLimiterStore) Allow(_ context.Context, key string, limit int, window time.Duration) (bool, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts[key]++
	if s.counts[key] > limit {
		return false, int(window.Seconds()), nil
	}
	return true, 0, nil
}

func TestRateLimitMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &stubRateLimiterStore{counts: make(map[string]int)}

	r := gin.New()
	r.POST("/kiosk/:branchCode/tickets",
		RateLimitMiddleware(store, "kiosk", 2, time.Minute),
		func(c *gin.Context) { c.Status(http.StatusCreated) },
	)

	for i := range 2 {
		req := httptest.NewRequest(http.MethodPost, "/kiosk/RS-PUSAT/tickets", nil)
		req.Header.Set("X-Device-Token", "kiosk-01:secret")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusCreated {
			t.Fatalf("request %d expected 201, got %d", i+1, w.Code)
		}
	}

	// 3rd request must return 429 RATE_LIMITED with Retry-After header
	req3 := httptest.NewRequest(http.MethodPost, "/kiosk/RS-PUSAT/tickets", nil)
	req3.Header.Set("X-Device-Token", "kiosk-01:secret")
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)

	if w3.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429, got %d", w3.Code)
	}
	if w3.Header().Get("Retry-After") == "" {
		t.Fatalf("expected Retry-After header to be set")
	}
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(w3.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal 429 body: %v", err)
	}
	if body.Error.Code != domain.ErrCodeRateLimited {
		t.Fatalf("expected %s, got %s", domain.ErrCodeRateLimited, body.Error.Code)
	}
}

func TestRateLimitMiddleware_IgnoresUnverifiedHeader(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &stubRateLimiterStore{counts: make(map[string]int)}

	r := gin.New()
	r.POST("/kiosk/:branchCode/tickets",
		RateLimitMiddleware(store, "kiosk", 1, time.Minute),
		func(c *gin.Context) { c.Status(http.StatusCreated) },
	)

	req1 := httptest.NewRequest(http.MethodPost, "/kiosk/RS-PUSAT/tickets", nil)
	req1.Header.Set("X-Device-Token", "fake-1:secret")
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, req1)
	if w1.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d", w1.Code)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/kiosk/RS-PUSAT/tickets", nil)
	req2.Header.Set("X-Device-Token", "fake-2:secret")
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when rotating fake X-Device-Token, got %d", w2.Code)
	}
}

func TestCORS_WildcardDisablesCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("CORS_ALLOWED_ORIGINS", "*")

	r := gin.New()
	r.Use(CORS())
	r.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "https://evil.example")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("expected '*', got %q", got)
	}
	if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Fatalf("expected no Allow-Credentials on wildcard, got %q", got)
	}
}
