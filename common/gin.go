package common

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Response envelope shared with the frontend: {"success": bool, "message": string, "data": any}.
// Like new-api, business errors are returned with HTTP 200 and success=false.

func ApiSuccess(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{"success": true, "message": "", "data": data})
}

func ApiErrorMsg(c *gin.Context, msg string) {
	c.JSON(http.StatusOK, gin.H{"success": false, "message": msg})
}

func ApiError(c *gin.Context, err error) {
	ApiErrorMsg(c, err.Error())
}
