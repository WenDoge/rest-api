package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/WenDoge/rest-api/internal/auth"
	"github.com/WenDoge/rest-api/internal/config"
	"github.com/WenDoge/rest-api/internal/models"
	"github.com/WenDoge/rest-api/internal/repository"
	"github.com/WenDoge/rest-api/internal/response"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

type AuthHandler struct {
	users  UserRepository
	tokens TokenRepository
	cfg    *config.Config
	tx     TxManager
}

type LoginRequest struct {
	Login    string `json:"login"    binding:"required"`
	Password string `json:"password" binding:"required"`
}
type RegisterRequest struct {
	Username    string `json:"username"    binding:"required,min=3,max=255,excludesall=@"`
	Password    string `json:"password"    binding:"required,min=6,max=50"`
	Email       string `json:"email"       binding:"required,email,max=255"`
	Description string `json:"description" binding:"max=1000"`
	Age         int    `json:"age"         binding:"gte=0,lte=150"`
}

type RegisterResponse struct {
	models.User
	AuthResponse
}

type AuthResponse struct {
	AccessToken     string    `json:"access_token"`
	AccessExpiresAt time.Time `json:"access_expires_at"`
}

func NewAuthHandler(users UserRepository, tokens TokenRepository, cfg *config.Config, tx TxManager) *AuthHandler {
	return &AuthHandler{
		users:  users,
		tokens: tokens,
		cfg:    cfg,
		tx:     tx,
	}
}

// Login аутентификация пользователя по email и паролю
//
//	@Summary	Логин
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		request	body		handlers.LoginRequest	true	"Данные аутентификации"
//	@Success	200		{object}	handlers.AuthResponse
//	@Failure	400		{object}	response.ErrorResponse
//	@Failure	401		{object}	response.ErrorResponse
//	@Failure	500		{object}	response.ErrorResponse
//	@Router		/auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var loginRequest LoginRequest

	if err := c.ShouldBindJSON(&loginRequest); err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}

	var user *models.User
	var err error

	if strings.Contains(loginRequest.Login, "@") {
		user, err = h.users.GetByEmail(c.Request.Context(), loginRequest.Login)
	} else {
		user, err = h.users.GetByUsername(c.Request.Context(), loginRequest.Login)
	}
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			response.Error(c, http.StatusUnauthorized, "invalid credentials")
			return
		}

		response.Error(c, http.StatusInternalServerError, "internal server error")
		return
	}

	err = bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(loginRequest.Password))
	if err != nil {
		response.Error(c, http.StatusUnauthorized, "invalid credentials")
		return
	}

	authTokens, err := h.generateAndSetTokens(c, user)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "generate tokens error")
		return
	}

	c.JSON(http.StatusOK, authTokens)
}

// Register регистрация пользователя
//
//	@Summary	Регистрация
//	@Tags		auth
//	@Accept		json
//	@Produce	json
//	@Param		request	body		handlers.RegisterRequest	true	"Данные регистрации"
//	@Success	201		{object}	handlers.RegisterResponse
//	@Failure	400		{object}	response.ErrorResponse
//	@Failure	409		{object}	response.ErrorResponse
//	@Failure	500		{object}	response.ErrorResponse
//	@Router		/auth/register [post]
func (h *AuthHandler) Register(c *gin.Context) {
	var request RegisterRequest

	if err := c.ShouldBindJSON(&request); err != nil {
		response.Error(c, http.StatusBadRequest, "error binding json")
		return
	}

	requestPass := []byte(request.Password)

	if len(requestPass) > 70 {
		response.Error(c, http.StatusBadRequest, "password length limit")
		return
	}

	hashedPassword, err := bcrypt.GenerateFromPassword(requestPass, bcrypt.DefaultCost)
	if err != nil {
		log.Printf("register: hash password: %v", err)
		response.Error(c, http.StatusInternalServerError, "internal server error")
		return
	}

	user := &models.User{
		ID:          uuid.NewString(),
		Email:       request.Email,
		Password:    string(hashedPassword),
		Username:    request.Username,
		Description: request.Description,
		Age:         request.Age,
	}

	sessionID := uuid.NewString()

	authTokens, err := auth.GenerateTokens(h.cfg, user, sessionID)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "generate tokens error")
		return
	}

	var createdUser *models.User

	err = h.tx.WithTx(c.Request.Context(), func(ctx context.Context) error {
		var err error
		createdUser, err = h.users.Create(ctx, user)
		if err != nil {
			return err
		}

		return h.tokens.Create(ctx, &models.RefreshToken{
			SessionID: sessionID,
			UserID:    createdUser.ID,
			TokenHash: auth.HashToken(authTokens.RefreshToken),
			ExpiresAt: authTokens.RefreshExpiresAt,
		})
	})
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrUserExists):
			response.Error(c, http.StatusConflict, "user already exists")
		case errors.Is(err, repository.ErrEmailExists):
			response.Error(c, http.StatusConflict, "email already exists")
		default:
			log.Printf("register: %v", err)
			response.Error(c, http.StatusInternalServerError, "internal server error")
		}
		return
	}
	SetRefreshCookie(c, h.cfg, authTokens)

	c.JSON(
		http.StatusCreated,
		&RegisterResponse{
			User: *createdUser,
			AuthResponse: AuthResponse{
				AccessToken:     authTokens.AccessToken,
				AccessExpiresAt: authTokens.AccessExpiresAt,
			},
		},
	)
}

func (h *AuthHandler) generateAndSetTokens(c *gin.Context, user *models.User) (*AuthResponse, error) {
	sessionID := uuid.NewString()

	tokens, err := auth.GenerateTokens(h.cfg, user, sessionID)
	if err != nil {
		return nil, err
	}

	refreshToken := &models.RefreshToken{
		SessionID: sessionID,
		UserID:    user.ID,
		TokenHash: auth.HashToken(tokens.RefreshToken),
		ExpiresAt: tokens.RefreshExpiresAt,
	}

	if err := h.tokens.Create(c.Request.Context(), refreshToken); err != nil {
		return nil, err
	}

	SetRefreshCookie(c, h.cfg, tokens)

	return &AuthResponse{AccessToken: tokens.AccessToken, AccessExpiresAt: tokens.AccessExpiresAt}, nil
}

// Refresh обновление токенов
//
//	@Summary		Обновление токенов
//	@Tags			auth
//	@Produce		json
//	@Success		200	{object}	handlers.AuthResponse
//
//	@Description	Refresh-токен берётся из httpOnly-cookie "refresh_token"
//
//	@Failure		401	{object}	response.ErrorResponse
//	@Failure		404	{object}	response.ErrorResponse
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/auth/refresh [post]
func (h *AuthHandler) Refresh(c *gin.Context) {
	refreshTokenString, err := c.Cookie("refresh_token")
	if err != nil {
		response.Abort(c, http.StatusUnauthorized, "refresh_token not found")
		return
	}

	parsedToken, err := auth.ParseJWT(h.cfg, refreshTokenString)

	if err != nil || !parsedToken.Valid {
		if errors.Is(err, jwt.ErrTokenExpired) {
			response.Abort(c, http.StatusUnauthorized, "token expired")
			return
		}
		response.Abort(c, http.StatusUnauthorized, "invalid token")
		return
	}

	claims, ok := parsedToken.Claims.(jwt.MapClaims)

	if !ok {
		response.Abort(c, http.StatusUnauthorized, "invalid token payload")
		return
	}

	if claims["type"] != "refresh" {
		response.Abort(c, http.StatusUnauthorized, "invalid token type")
		return
	}

	userID, ok := claims["user_id"].(string)

	if !ok {
		response.Abort(c, http.StatusUnauthorized, "invalid token payload")
		return
	}

	sessionID, ok := claims[auth.ClaimSessionID].(string)
	if !ok || sessionID == "" {
		response.Abort(c, http.StatusUnauthorized, "invalid token payload")
		return
	}

	user, err := h.users.GetByID(c.Request.Context(), userID)
	if err != nil {

		if errors.Is(err, repository.ErrUserNotFound) {
			response.Abort(c, http.StatusNotFound, "invalid credentials")
			return
		}

		response.Abort(c, http.StatusInternalServerError, "internal server error")
		return
	}

	tokens, err := auth.GenerateTokens(h.cfg, user, sessionID)
	if err != nil {
		response.Abort(c, http.StatusInternalServerError, "error generating tokens")
		return
	}

	refreshToken := &models.RefreshToken{
		SessionID: sessionID,
		UserID:    user.ID,
		TokenHash: auth.HashToken(tokens.RefreshToken),
		ExpiresAt: tokens.RefreshExpiresAt,
	}

	err = h.tokens.Rotate(c.Request.Context(), auth.HashToken(refreshTokenString), refreshToken)

	if errors.Is(err, repository.ErrTokenNotFound) {
		ClearRefreshCookie(c, h.cfg)
		response.Abort(c, http.StatusUnauthorized, "refresh token revoked")
		return
	}

	if err != nil {
		response.Abort(c, http.StatusInternalServerError, "error rotating token")
		return
	}

	SetRefreshCookie(c, h.cfg, tokens)

	c.JSON(http.StatusOK, AuthResponse{AccessToken: tokens.AccessToken, AccessExpiresAt: tokens.AccessExpiresAt})
}

// Logout разлогинивание пользователя
//
//	@Summary		Выход
//	@Tags			auth
//	@Produce		json
//
//	@Description	Refresh-токен берётся из httpOnly-cookie "refresh_token".
//	@Description	Завершается вся сессия: токены, выданные взамен этого через refresh, тоже перестают работать.
//	@Success		204	"No Content"
//
//	@Failure		401	{object}	response.ErrorResponse
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	refreshTokenString, err := c.Cookie("refresh_token")
	if err != nil {
		response.Abort(c, http.StatusUnauthorized, "refresh_token not found")
		return
	}

	userID, sessionID, ok := h.sessionFromRefreshToken(refreshTokenString)
	if !ok {
		// токен поддельный или чужого формата: удалять нечего, но cookie чистим
		ClearRefreshCookie(c, h.cfg)
		c.Status(http.StatusNoContent)
		return
	}

	err = h.tokens.DeleteSession(c.Request.Context(), userID, sessionID)
	if err != nil {
		log.Printf("logout: delete session: %v", err)
		response.Error(c, http.StatusInternalServerError, "internal server error")
		return
	}

	ClearRefreshCookie(c, h.cfg)

	c.Status(http.StatusNoContent)
}

func (h *AuthHandler) sessionFromRefreshToken(tokenString string) (userID, sessionID string, ok bool) {
	token, err := auth.ParseJWTIgnoreExpiry(h.cfg, tokenString)
	if err != nil || !token.Valid {
		return "", "", false
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || claims["type"] != "refresh" {
		return "", "", false
	}

	userID, _ = claims["user_id"].(string)
	sessionID, _ = claims[auth.ClaimSessionID].(string)
	if userID == "" || sessionID == "" {
		return "", "", false
	}

	return userID, sessionID, true
}
