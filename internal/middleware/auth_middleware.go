package middleware

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/WenDoge/rest-api/internal/auth"
	"github.com/WenDoge/rest-api/internal/config"
	"github.com/WenDoge/rest-api/internal/models"
	"github.com/WenDoge/rest-api/internal/repository"
	"github.com/WenDoge/rest-api/internal/response"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"
)

const (
	UserIDKey = "user_id"

	userKey = "user"
)

type UserGetter interface {
	GetByID(ctx context.Context, id string) (*models.User, error)
}

func AuthMiddleware(cfg *config.Config, users UserGetter) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")

		if authHeader == "" {
			response.Abort(c, http.StatusUnauthorized, "auth header required")
			return
		}

		tokenString := strings.TrimPrefix(authHeader, "Bearer ")

		if tokenString == "" || tokenString == authHeader {
			response.Abort(c, http.StatusUnauthorized, "invalid auth header")
			return
		}

		token, err := auth.ParseJWT(cfg, tokenString)

		if err != nil || !token.Valid {
			if errors.Is(err, jwt.ErrTokenExpired) {
				response.Abort(c, http.StatusUnauthorized, "token expired")
				return
			}
			response.Abort(c, http.StatusUnauthorized, "invalid token:")
			return
		}

		claims, ok := token.Claims.(jwt.MapClaims)

		if !ok {
			response.Abort(c, http.StatusUnauthorized, "invalid token payload")
			return
		}

		if claims["type"] != "access" {
			response.Abort(c, http.StatusUnauthorized, "invalid token type")
			return
		}

		userID, ok := claims[UserIDKey].(string)

		if !ok {
			response.Abort(c, http.StatusUnauthorized, "invalid token payload")
			return
		}

		user, err := users.GetByID(c.Request.Context(), userID)
		if err != nil {
			if errors.Is(err, repository.ErrUserNotFound) {
				response.Abort(c, http.StatusUnauthorized, "user not found")
				return
			}

			response.Abort(c, http.StatusInternalServerError, "internal server error")
			return
		}

		SetUser(c, user)
		c.Next()
	}
}

func UserFromContext(c *gin.Context) (*models.User, bool) {
	v, exists := c.Get(userKey)
	if !exists {
		return nil, false
	}

	user, ok := v.(*models.User)
	return user, ok && user != nil
}

func SetUser(c *gin.Context, user *models.User) {
	c.Set(UserIDKey, user.ID)
	c.Set(userKey, user)
}
