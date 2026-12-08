package router

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"gemini-llm/internal/gemini"
	"gemini-llm/internal/handler"
	"gemini-llm/internal/middleware"
	"gemini-llm/internal/response"
)

func New(svc *gemini.Service, timeout time.Duration) *gin.Engine {
	r := gin.New()
	r.HandleMethodNotAllowed = true
	r.Use(middleware.RequestID(), gin.Logger(), middleware.Recovery())

	r.NoRoute(func(c *gin.Context) {
		response.Fail(c, http.StatusNotFound, "not_found", "route not found", nil)
	})
	r.NoMethod(func(c *gin.Context) {
		response.Fail(c, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed", nil)
	})

	r.GET("/health", handler.Health)

	chat := handler.NewChatHandler(svc, timeout)
	v1 := r.Group("/api/v1")
	{
		v1.POST("/chat", chat.Chat)
		v1.POST("/chat/stream", chat.ChatStream)
	}
	return r
}
