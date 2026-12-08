package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"

	"google.golang.org/genai"
)

var (
	// ErrBlocked indica que Gemini no devolvió texto (p. ej. filtros de seguridad).
	ErrBlocked = errors.New("gemini: response blocked or empty")
	// ErrTruncated indica que la salida se cortó por MaxOutputTokens y el JSON quedó incompleto.
	ErrTruncated = errors.New("gemini: output truncated")
)

const jsonInstruction = "Responde SIEMPRE y únicamente con un objeto o array JSON válido (cumple el esquema si se indica; si no, estructura los datos con claves descriptivas). " +
	"Sin markdown, sin bloques de código y sin texto fuera del JSON."

type Service struct {
	client *genai.Client
	model  string
}

type GenerateOptions struct {
	SystemInstruction string
	Temperature       *float32
	MaxOutputTokens   int32
	Schema            map[string]any
}

type Result struct {
	JSON         json.RawMessage
	FinishReason string
	TotalTokens  int32
}

func New(ctx context.Context, apiKey, model string) (*Service, error) {
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		return nil, fmt.Errorf("create genai client: %w", err)
	}
	return &Service{client: client, model: model}, nil
}

func (o GenerateOptions) config() *genai.GenerateContentConfig {
	system := jsonInstruction
	if o.SystemInstruction != "" {
		system += "\n\n" + o.SystemInstruction
	}
	cfg := &genai.GenerateContentConfig{
		Temperature:       o.Temperature,
		MaxOutputTokens:   o.MaxOutputTokens,
		SystemInstruction: genai.NewContentFromText(system, genai.RoleUser),
		ResponseMIMEType:  "application/json",
	}
	if o.Schema != nil { // sin esquema: JSON libre; el modelo estructura según el prompt
		cfg.ResponseJsonSchema = o.Schema
	}
	return cfg
}

// Generate devuelve siempre un JSON válido y sanitizado. Si la salida no se puede
// limpiar hasta ser JSON válido, reintenta una vez antes de fallar.
func (s *Service) Generate(ctx context.Context, prompt string, opts GenerateOptions) (*Result, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		resp, err := s.client.Models.GenerateContent(ctx, s.model, genai.Text(prompt), opts.config())
		if err != nil {
			return nil, fmt.Errorf("generate content: %w", err)
		}
		raw := resp.Text()
		if raw == "" {
			return nil, ErrBlocked
		}
		res := &Result{}
		if len(resp.Candidates) > 0 {
			res.FinishReason = string(resp.Candidates[0].FinishReason)
		}
		if resp.UsageMetadata != nil {
			res.TotalTokens = resp.UsageMetadata.TotalTokenCount
		}
		clean, err := CleanJSON(raw)
		if err == nil {
			res.JSON = clean
			return res, nil
		}
		if res.FinishReason == string(genai.FinishReasonMaxTokens) {
			return nil, ErrTruncated // reintentar no ayuda: se volvería a cortar
		}
		lastErr = err
	}
	return nil, lastErr
}

// Stream emite fragmentos crudos del JSON conforme llegan. El llamador debe
// pasar el texto acumulado por CleanJSON para obtener el resultado final válido.
func (s *Service) Stream(ctx context.Context, prompt string, opts GenerateOptions) iter.Seq2[string, error] {
	return func(yield func(string, error) bool) {
		for resp, err := range s.client.Models.GenerateContentStream(ctx, s.model, genai.Text(prompt), opts.config()) {
			if err != nil {
				yield("", fmt.Errorf("stream content: %w", err))
				return
			}
			if !yield(resp.Text(), nil) {
				return
			}
		}
	}
}
