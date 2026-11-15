package handlers

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/WenDoge/rest-api/internal/config"
	"github.com/WenDoge/rest-api/internal/models"
	"github.com/WenDoge/rest-api/internal/repository"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

func TestLogin(t *testing.T) {
	cfg := &config.Config{JWTSecret: "test-secret"}

	hash, _ := bcrypt.GenerateFromPassword([]byte("secret"), bcrypt.MinCost)
	user := &models.User{ID: "1", Email: "user@example.com", Password: string(hash)}

	tests := []struct {
		name       string
		body       string
		users      *mockUserRepo
		wantStatus int
		wantCalled string
	}{
		{
			name:       "invalid json",
			body:       `{bad json`,
			users:      &mockUserRepo{},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "empty login",
			body:       `{"login":"","password":"secret"}`,
			users:      &mockUserRepo{},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "user not found by email",
			body:       `{"login":"user@example.com","password":"secret"}`,
			users:      &mockUserRepo{err: repository.ErrUserNotFound},
			wantStatus: http.StatusUnauthorized,
			wantCalled: "email",
		},
		{
			name:       "user not found by username",
			body:       `{"login":"user123","password":"secret"}`,
			users:      &mockUserRepo{err: repository.ErrUserNotFound},
			wantStatus: http.StatusUnauthorized,
			wantCalled: "username",
		},
		{
			name:       "wrong password by email",
			body:       `{"login":"user@example.com","password":"wrong"}`,
			users:      &mockUserRepo{user: user},
			wantStatus: http.StatusUnauthorized,
			wantCalled: "email",
		},
		{
			name:       "wrong password by username",
			body:       `{"login":"user123","password":"wrong"}`,
			users:      &mockUserRepo{user: user},
			wantStatus: http.StatusUnauthorized,
			wantCalled: "username",
		},
		{
			name:       "success by email",
			body:       `{"login":"user@example.com","password":"secret"}`,
			users:      &mockUserRepo{user: user},
			wantStatus: http.StatusOK,
			wantCalled: "email",
		},
		{
			name:       "success by username",
			body:       `{"login":"user123","password":"secret"}`,
			users:      &mockUserRepo{user: user},
			wantStatus: http.StatusOK,
			wantCalled: "username",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := NewAuthHandler(tt.users, &mockTokenRepo{}, cfg, &mockTxManager{})
			router := gin.New()
			router.POST("/auth/login", h.Login)

			w := doRequest(router, http.MethodPost, "/auth/login", tt.body)

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d; body: %s", w.Code, tt.wantStatus, w.Body.String())
			}

			if tt.wantStatus == http.StatusOK && !strings.Contains(w.Body.String(), "access_token") {
				t.Errorf("body has no access_token: %s", w.Body.String())
			}

			if tt.users.calledWith != tt.wantCalled {
				t.Errorf("user called by %v, want %v", tt.users.calledWith, tt.wantCalled)
			}
		})
	}
}

func TestRegister(t *testing.T) {
	cfg := &config.Config{JWTSecret: "test-secret"}

	user := &models.User{ID: "1", Email: "user@example.com"}
	validBody := `{"email":"user@example.com", "username": "user","password":"secret"}`

	tests := []struct {
		name       string
		body       string
		users      *mockUserRepo
		tokens     *mockTokenRepo
		wantStatus int

		wantTx          bool
		wantTokenCreate bool
		wantCommit      bool
	}{
		{
			name:       "invalid json",
			body:       `{bad json`,
			users:      &mockUserRepo{},
			tokens:     &mockTokenRepo{},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:            "success",
			body:            validBody,
			users:           &mockUserRepo{user: user},
			tokens:          &mockTokenRepo{},
			wantStatus:      http.StatusCreated,
			wantTx:          true,
			wantTokenCreate: true,
			wantCommit:      true,
		},
		{
			name:       "user already exists",
			body:       validBody,
			users:      &mockUserRepo{err: repository.ErrUserExists},
			tokens:     &mockTokenRepo{},
			wantStatus: http.StatusConflict,
			wantTx:     true,
		},
		{
			name:       "email already exists",
			body:       validBody,
			users:      &mockUserRepo{err: repository.ErrEmailExists},
			tokens:     &mockTokenRepo{},
			wantStatus: http.StatusConflict,
			wantTx:     true,
		},
		{
			name:       "create user unhandled error",
			body:       validBody,
			users:      &mockUserRepo{err: errors.New("unknown error")},
			tokens:     &mockTokenRepo{},
			wantStatus: http.StatusInternalServerError,
			wantTx:     true,
		},
		{
			name:            "save refresh token error",
			body:            validBody,
			users:           &mockUserRepo{user: user},
			tokens:          &mockTokenRepo{err: errors.New("db down")},
			wantStatus:      http.StatusInternalServerError,
			wantTx:          true,
			wantTokenCreate: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := &mockTxManager{}
			h := NewAuthHandler(tt.users, tt.tokens, cfg, tx)
			router := gin.New()
			router.POST("/auth/register", h.Register)

			w := doRequest(router, http.MethodPost, "/auth/register", tt.body)

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d; body: %s", w.Code, tt.wantStatus, w.Body.String())
			}

			if tt.wantStatus == http.StatusCreated && !strings.Contains(w.Body.String(), "access_token") {
				t.Errorf("body has no access_token: %s", w.Body.String())
			}

			if tx.called != tt.wantTx {
				t.Errorf("tx called = %v, want %v", tx.called, tt.wantTx)
			}

			if tt.tokens.createCalled != tt.wantTokenCreate {
				t.Errorf("token create called = %v, want %v", tt.tokens.createCalled, tt.wantTokenCreate)
			}

			if tx.committed != tt.wantCommit {
				t.Errorf("tx committed = %v, want %v", tx.committed, tt.wantCommit)
			}

			hasCookie := w.Header().Get("Set-Cookie") != ""
			if hasCookie != tt.wantCommit {
				t.Errorf("Set-Cookie present = %v, want %v", hasCookie, tt.wantCommit)
			}
		})
	}
}
