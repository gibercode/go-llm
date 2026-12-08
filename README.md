# gemini-llm

API en Go (Gin) que se conecta a Gemini con el SDK oficial `google.golang.org/genai`.

```bash
export GEMINI_API_KEY=tu_clave   # https://aistudio.google.com/apikey
go run ./cmd/api

curl -s localhost:8080/api/v1/chat -H 'Content-Type: application/json' \
  -d '{"prompt":"Hola, ¿quién eres?"}'

curl -N localhost:8080/api/v1/chat/stream -H 'Content-Type: application/json' \
  -d '{"prompt":"Cuéntame un cuento corto"}'
```

La respuesta del modelo (`data.result`) siempre es JSON válido. Elige la forma con `format`
(`auto` por defecto: el modelo estructura el JSON según tu prompt; o `text`, `list`, `options`) o envía tu propio `schema` (JSON Schema):

```bash
curl -s localhost:8080/api/v1/chat -H 'Content-Type: application/json' \
  -d '{"prompt":"3 frutas tropicales","format":"list"}'
# {"success":true,"data":{"format":"list","result":{"items":["Mango","Papaya","Piña"]},...}}
```

Asistentes con contexto de dominio (`assistant` + `context`):

```bash
curl -s localhost:8080/api/v1/chat -H 'Content-Type: application/json' -d '{
  "assistant":"bodega",
  "prompt":"Doña Marta se llevó 2 harinas y un queso y quedó debiendo",
  "context":{"tasa_bcv":45.5,"precios_usd":{"harina":1.2,"queso":4}}}'
```

Estructura y buenas prácticas: `.claude/skills/gemini-api/SKILL.md`.
