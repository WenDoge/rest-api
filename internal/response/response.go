package response

import "github.com/gin-gonic/gin"

type ErrorResponse struct {
	Error string `json:"error" example:"invalid credentials"`
}

func Error(c *gin.Context, status int, msg string) {
	c.JSON(status, ErrorResponse{Error: msg})
}

func Abort(c *gin.Context, status int, msg string) {
	c.AbortWithStatusJSON(status, ErrorResponse{Error: msg})
}
