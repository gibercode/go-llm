package handler

import (
	"github.com/gin-gonic/gin"

	"gemini-llm/internal/response"
)

func Health(c *gin.Context) {
	response.OK(c, gin.H{"status": "ok"})
}
