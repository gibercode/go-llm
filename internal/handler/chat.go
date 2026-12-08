package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-playground/validator/v10"
	"google.golang.org/genai"

	"gemini-llm/internal/assistant"
	"gemini-llm/internal/gemini"
	"gemini-llm/internal/response"
)

type ChatHandler struct {
	svc     *gemini.Service
	timeout time.Duration
}

func NewChatHandler(svc *gemini.Service, timeout time.Duration) *ChatHandler {
	return &ChatHandler{svc: svc, timeout: timeout}
}

type chatRequest struct {
	Prompt            string         `json:"prompt" binding:"required,max=32000"`
	SystemInstruction string         `json:"system_instruction" binding:"max=8000"`
	Format            string         `json:"format" binding:"omitempty,oneof=auto text list options"`
	Schema            map[string]any `json:"schema"`
	Assistant         string         `json:"assistant" binding:"max=40"`
	Context           map[string]any `json:"context"`
	Temperature       *float32       `json:"temperature" binding:"omitempty,gte=0,lte=2"`
	MaxOutputTokens   int32          `json:"max_output_tokens" binding:"gte=0,lte=65536"`
}

// chatData: result es siempre JSON válido producido por el modelo y sanitizado.
type chatData struct {
	Format       string          `json:"format"`
	Result       json.RawMessage `json:"result"`
	FinishReason string          `json:"finish_reason"`
	TotalTokens  int32           `json:"total_tokens"`
}

type streamFragment struct {
	Fragment string `json:"fragment"`
}

type streamDone struct {
	Format string          `json:"format"`
	Result json.RawMessage `json:"result"`
}

var fieldNames = map[string]string{
	"Prompt":            "prompt",
	"SystemInstruction": "system_instruction",
	"Format":            "format",
	"Assistant":         "assistant",
	"Temperature":       "temperature",
	"MaxOutputTokens":   "max_output_tokens",
}

// bind valida la petición y devuelve el formato resuelto y las opciones para el modelo.
func bind(c *gin.Context) (string, string, gemini.GenerateOptions, bool) {
	var req chatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		var verrs validator.ValidationErrors
		if errors.As(err, &verrs) {
			fields := make(map[string]string, len(verrs))
			for _, fe := range verrs {
				fields[fieldNames[fe.Field()]] = fe.Tag()
			}
			response.Fail(c, http.StatusBadRequest, "invalid_request", "request validation failed", fields)
		} else {
			response.Fail(c, http.StatusBadRequest, "invalid_json", "request body is not valid JSON", nil)
		}
		return "", "", gemini.GenerateOptions{}, false
	}
	prompt := response.SanitizeText(req.Prompt)
	if prompt == "" {
		response.Fail(c, http.StatusBadRequest, "invalid_request", "prompt must not be empty", map[string]string{"prompt": "required"})
		return "", "", gemini.GenerateOptions{}, false
	}
	system := response.SanitizeText(req.SystemInstruction)
	if req.Assistant != "" {
		prof, found := assistant.Get(req.Assistant)
		if !found {
			response.Fail(c, http.StatusBadRequest, "invalid_request", "unknown assistant",
				map[string]string{"assistant": "oneof " + strings.Join(assistant.Names(), "|")})
			return "", "", gemini.GenerateOptions{}, false
		}
		built, err := assistant.BuildPrompt(prompt, req.Context)
		if err != nil {
			response.Fail(c, http.StatusBadRequest, "invalid_request", "context is not serializable", map[string]string{"context": "invalid"})
			return "", "", gemini.GenerateOptions{}, false
		}
		prompt = built
		system = strings.TrimSpace(prof.Instruction + "\n\n" + system)
		if req.Schema == nil {
			req.Schema = prof.Schema
		}
	}
	format, schema, err := gemini.SchemaFor(req.Format, req.Schema)
	if req.Assistant != "" {
		format = req.Assistant
	}
	if err != nil {
		response.Fail(c, http.StatusBadRequest, "invalid_request", "unknown format", map[string]string{"format": "oneof"})
		return "", "", gemini.GenerateOptions{}, false
	}
	return prompt, format, gemini.GenerateOptions{
		SystemInstruction: system,
		Temperature:       req.Temperature,
		MaxOutputTokens:   req.MaxOutputTokens,
		Schema:            schema,
	}, true
}

// Chat POST /api/v1/chat
func (h *ChatHandler) Chat(c *gin.Context) {
	prompt, format, opts, ok := bind(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()

	res, err := h.svc.Generate(ctx, prompt, opts)
	if err != nil {
		respondError(c, err)
		return
	}
	response.OK(c, chatData{Format: format, Result: res.JSON, FinishReason: res.FinishReason, TotalTokens: res.TotalTokens})
}

// ChatStream POST /api/v1/chat/stream (Server-Sent Events).
// "message" entrega fragmentos del JSON; "done" entrega el resultado completo, validado y sanitizado.
func (h *ChatHandler) ChatStream(c *gin.Context) {
	prompt, format, opts, ok := bind(c)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), h.timeout)
	defer cancel()

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")

	var buf strings.Builder
	for chunk, err := range h.svc.Stream(ctx, prompt, opts) {
		if err != nil {
			c.SSEvent("error", response.ErrorBody{Code: "stream_interrupted", Message: "stream interrupted"})
			c.Writer.Flush()
			return
		}
		buf.WriteString(chunk)
		c.SSEvent("message", streamFragment{Fragment: strings.ToValidUTF8(chunk, "")})
		c.Writer.Flush()
	}
	clean, err := gemini.CleanJSON(buf.String())
	if err != nil {
		c.SSEvent("error", response.ErrorBody{Code: "invalid_model_output", Message: "model output is not valid JSON"})
		c.Writer.Flush()
		return
	}
	c.SSEvent("done", streamDone{Format: format, Result: clean})
	c.Writer.Flush()
}

// respondError traduce errores del SDK a la respuesta JSON estándar sin filtrar detalles internos.
func respondError(c *gin.Context, err error) {
	var apiErr genai.APIError
	switch {
	case errors.Is(err, gemini.ErrBlocked):
		response.Fail(c, http.StatusUnprocessableEntity, "empty_response", "the model returned no content", nil)
	case errors.Is(err, gemini.ErrTruncated):
		response.Fail(c, http.StatusUnprocessableEntity, "output_truncated", "model output was cut off; increase max_output_tokens", nil)
	case errors.Is(err, gemini.ErrInvalidJSON):
		response.Fail(c, http.StatusBadGateway, "invalid_model_output", "model output is not valid JSON", nil)
	case errors.Is(err, context.DeadlineExceeded):
		response.Fail(c, http.StatusGatewayTimeout, "upstream_timeout", "upstream timeout", nil)
	case errors.Is(err, context.Canceled):
		response.Fail(c, http.StatusRequestTimeout, "request_canceled", "request canceled", nil)
	case errors.As(err, &apiErr) && apiErr.Code == http.StatusTooManyRequests:
		c.Header("Retry-After", "30")
		response.Fail(c, http.StatusTooManyRequests, "rate_limited", "rate limited by upstream", nil)
	default:
		_ = c.Error(err)
		response.Fail(c, http.StatusBadGateway, "upstream_error", "upstream error", nil)
	}
}
