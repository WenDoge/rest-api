package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/WenDoge/rest-api/internal/auth"
	"github.com/WenDoge/rest-api/internal/config"
	"github.com/WenDoge/rest-api/internal/response"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v4"
)

const UserIDKey = "user_id"

func AuthMiddleware(cfg *config.Config) gin.HandlerFunc {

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

		c.Set(UserIDKey, userID)
		c.Next()

	}

}
