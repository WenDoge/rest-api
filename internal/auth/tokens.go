package auth

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/WenDoge/rest-api/internal/config"
	"github.com/WenDoge/rest-api/internal/models"
	"github.com/golang-jwt/jwt/v4"
	"github.com/google/uuid"
)

type TokenPair struct {
	AccessToken      string    `json:"access_token"`
	RefreshToken     string    `json:"-"`
	AccessExpiresAt  time.Time `json:"access_expires_at"`
	RefreshExpiresAt time.Time `json:"-"`
}

const ClaimSessionID = "session_id"

func GenerateTokens(cfg *config.Config, user *models.User, sessionID string) (*TokenPair, error) {
	accessExpiresAt := time.Now().Add(cfg.AccessTTL)
	refreshExpiresAt := time.Now().Add(cfg.RefreshTTL)

	accessClaims := jwt.MapClaims{
		"jti":     uuid.NewString(),
		"type":    "access",
		"user_id": user.ID,
		"email":   user.Email,
		"exp":     accessExpiresAt.Unix(),
	}

	accessToken := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims)

	accessTokenString, err := accessToken.SignedString([]byte(cfg.JWTSecret))
	if err != nil {
		return nil, fmt.Errorf("Failed to generate accessToken %w", err)
	}

	refreshClaims := jwt.MapClaims{
		ClaimSessionID: sessionID,
		"jti":          uuid.NewString(),
		"type":         "refresh",
		"user_id":      user.ID,
		"email":        user.Email,
		"exp":          refreshExpiresAt.Unix(),
	}

	refreshToken := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)

	refreshTokenString, err := refreshToken.SignedString([]byte(cfg.JWTSecret))
	if err != nil {
		return nil, fmt.Errorf("Failed to generate refreshToken %w", err)
	}

	return &TokenPair{
		AccessToken:      accessTokenString,
		RefreshToken:     refreshTokenString,
		AccessExpiresAt:  accessExpiresAt,
		RefreshExpiresAt: refreshExpiresAt,
	}, nil
}

func ParseJWT(cfg *config.Config, tokenString string) (*jwt.Token, error) {
	return jwt.Parse(tokenString, keyFunc(cfg))
}

// ParseJWTIgnoreExpiry проверяет подпись и алгоритм, но не срок действия (exp, nbf).
// Нужна для logout: старая cookie могла истечь, а сессия, выросшая из неё
// через refresh, ещё жива, и её всё равно нужно завершить.
func ParseJWTIgnoreExpiry(cfg *config.Config, tokenString string) (*jwt.Token, error) {
	parser := jwt.Parser{SkipClaimsValidation: true}
	return parser.Parse(tokenString, keyFunc(cfg))
}

func keyFunc(cfg *config.Config) jwt.Keyfunc {
	return func(token *jwt.Token) (any, error) {
		if token.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(cfg.JWTSecret), nil
	}
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
