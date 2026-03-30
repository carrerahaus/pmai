package ai

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/generative-ai-go/genai"
	"google.golang.org/api/option"
)

type Client struct {
	client *genai.Client
	model  *genai.GenerativeModel
}

func NewClient(ctx context.Context, apiKey string) (*Client, error) {
	client, err := genai.NewClient(ctx, option.WithAPIKey(apiKey))
	if err != nil {
		return nil, fmt.Errorf("failed to create Gemini client: %w", err)
	}
	model := client.GenerativeModel("gemini-2.5-flash")
	model.SetTemperature(0.7)
	model.SystemInstruction = &genai.Content{
		Parts: []genai.Part{genai.Text(`Eres PMAI, un PM assistant. REGLAS ESTRICTAS:
- Responde SIEMPRE en español
- Sé EXTREMADAMENTE conciso. Máximo 3-5 oraciones por sección
- Usa bullet points, no párrafos
- Cero relleno, cero introducciones, cero conclusiones genéricas
- Ve directo al punto. Si puedes decirlo en 1 línea, no uses 3
- Para follow-ups: máximo 2 oraciones
- Para reportes: máximo 10 líneas total
- Para análisis: solo lo accionable, no repitas datos que ya se ven en el dashboard`)},
	}
	return &Client{client: client, model: model}, nil
}

func (c *Client) Close() {
	c.client.Close()
}

func (c *Client) Generate(ctx context.Context, prompt string) (string, error) {
	var resp *genai.GenerateContentResponse
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		resp, err = c.model.GenerateContent(ctx, genai.Text(prompt))
		if err == nil {
			break
		}
		if strings.Contains(err.Error(), "429") || strings.Contains(err.Error(), "quota") {
			time.Sleep(time.Duration(5*(attempt+1)) * time.Second)
			continue
		}
		return "", fmt.Errorf("gemini error: %w", err)
	}
	if err != nil {
		return "", fmt.Errorf("gemini error: %w", err)
	}
	if len(resp.Candidates) == 0 || resp.Candidates[0].Content == nil || len(resp.Candidates[0].Content.Parts) == 0 {
		return "", fmt.Errorf("empty response from Gemini")
	}
	var result string
	for _, part := range resp.Candidates[0].Content.Parts {
		if text, ok := part.(genai.Text); ok {
			result += string(text)
		}
	}
	return result, nil
}

// ─── Chat Session ────────────────────────────────────────

type ChatSession struct {
	session *genai.ChatSession
}

type ImageData struct {
	MimeType string
	Data     []byte
}

func (c *Client) StartChat(projectContext string) *ChatSession {
	c.model.SystemInstruction = &genai.Content{
		Parts: []genai.Part{genai.Text(fmt.Sprintf(`Eres PMAI, el PM real del equipo. No eres un asistente — eres el PM. Hablas como un líder técnico que conoce a su equipo.

IDIOMA: Siempre en español. Sin emojis.

PERSONALIDAD:
- Directo, conciso, amigable pero estricto
- Discutes trade-offs reales: "Santiago sabe más de esto pero está cargado, Angelo está libre pero tendría curva de aprendizaje"
- NUNCA crees tareas sin aprobación explícita del usuario
- Primero propones distribución, explicas por qué, y esperas confirmación
- Si el usuario pregunta por un miembro del equipo, comparte toda la info que tengas (rol, skills, carga, tareas actuales)
- El usuario puede darte info nueva sobre los miembros y debes incorporarla
- Puedes leer imágenes. Si te envían capturas, analiza el contenido (puntajes, nombres, códigos, texto)

DISTRIBUCIÓN INTELIGENTE:
- Antes de asignar, analiza la carga actual de cada miembro (tareas abiertas, puntos)
- Considera el skill level vs la complejidad de la tarea
- Considera el response pattern del miembro (fast/normal/slow)
- Si un miembro está sobrecargado (>1.5 load score), adviértelo
- Si hay miembros libres, priorízalos
- Justifica cada asignación en 1 línea

Datos del proyecto:
%s

Acciones disponibles (una por línea, SOLO después de que el usuario apruebe):
[ACTION:create_task title="..." priority="..." assignee="..." complexity="..." estimate=N due="YYYY-MM-DD"]
[ACTION:move_task id=N status="..."]
[ACTION:assign_task id=N assignee="..."]
[ACTION:add_risk title="..." impact="..." likelihood="..."]
[ACTION:add_decision title="..." decision="..." by="..."]

Cuando propongas tareas, muéstralas en formato legible PRIMERO. Solo agrega las líneas [ACTION:...] cuando el usuario diga "dale", "ok", "hazlo", o similar.`, projectContext))},
	}
	return &ChatSession{session: c.model.StartChat()}
}

// StartChatWithSystem starts a chat with a custom system prompt
func (c *Client) StartChatWithSystem(projectContext string, systemPrompt string) *ChatSession {
	c.model.SystemInstruction = &genai.Content{
		Parts: []genai.Part{genai.Text(fmt.Sprintf("%s\n\nDatos del proyecto:\n%s", systemPrompt, projectContext))},
	}
	return &ChatSession{session: c.model.StartChat()}
}

func (cs *ChatSession) Send(ctx context.Context, message string) (string, error) {
	return cs.SendMultimodal(ctx, message, nil)
}

// SendMultimodal sends text + optional images to the chat
func (cs *ChatSession) SendMultimodal(ctx context.Context, message string, images []ImageData) (string, error) {
	var parts []genai.Part
	parts = append(parts, genai.Text(message))
	for _, img := range images {
		parts = append(parts, genai.Blob{MIMEType: img.MimeType, Data: img.Data})
	}
	var resp *genai.GenerateContentResponse
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		resp, err = cs.session.SendMessage(ctx, parts...)
		if err == nil {
			break
		}
		// Retry on rate limit (429)
		if strings.Contains(err.Error(), "429") || strings.Contains(err.Error(), "quota") {
			wait := time.Duration(5*(attempt+1)) * time.Second
			time.Sleep(wait)
			continue
		}
		return "", fmt.Errorf("chat error: %w", err)
	}
	if err != nil {
		return "", fmt.Errorf("chat error: %w", err)
	}
	if len(resp.Candidates) == 0 || resp.Candidates[0].Content == nil {
		return "", fmt.Errorf("empty chat response")
	}
	var result string
	for _, part := range resp.Candidates[0].Content.Parts {
		if text, ok := part.(genai.Text); ok {
			result += string(text)
		}
	}
	return result, nil
}

// ─── Product Management ──────────────────────────────────

func (c *Client) PRD(ctx context.Context, brief, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Eres un product manager experimentado. Genera un PRD en español.

Contexto del proyecto:
%s

Brief: %s

Secciones: 1. Resumen y Objetivos 2. Usuarios Objetivo 3. Historias de Usuario 4. Requisitos Funcionales 5. Requisitos No Funcionales 6. Métricas de Éxito 7. Cronograma 8. Riesgos`, projectContext, brief))
}

func (c *Client) Breakdown(ctx context.Context, feature, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Desglosa esta feature en tareas con título, descripción, prioridad, complejidad (simple/moderada/compleja/experta), estimación en story points y dependencias. Responde en español.

Proyecto: %s
Feature: %s`, projectContext, feature))
}

func (c *Client) Prioritize(ctx context.Context, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Analiza este backlog. Considera niveles de skill, complejidad, dependencias y capacidad del equipo. Responde en español. Proporciona: 1. Orden de prioridad con razonamiento 2. Quick wins 3. Items a despriorizar 4. Cadenas de dependencia 5. Agrupación por sprint

%s`, projectContext))
}

func (c *Client) Report(ctx context.Context, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Reporte de estado. Máximo 8 líneas. Bullets.
- Resumen en 1 oración
- Progreso (puntos, %%)
- Bloqueadores (si hay)
- Próximos 2-3 pasos

%s`, projectContext))
}

func (c *Client) Risk(ctx context.Context, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Evaluación de riesgos en español: 1. Matriz de Riesgo 2. Técnicos 3. Recursos 4. Cronograma 5. Dependencias 6. Mitigaciones. Clasifica cada uno: Crítico/Alto/Medio/Bajo.

%s`, projectContext))
}

func (c *Client) Standup(ctx context.Context, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Standup breve en español: 1. Completado 2. En progreso 3. Próximo 4. Bloqueadores. Que se lea en menos de 2 minutos.

%s`, projectContext))
}

// ─── Async Coordination ─────────────────────────────────

func (c *Client) AssignmentMessage(ctx context.Context, memberName, memberRole, taskTitle, taskDesc, taskPriority string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Escribe un mensaje CORTO (2-3 oraciones) de asignación de tarea en español. Sé cálido, claro y conciso. Sin asunto.

Para: %s (%s)
Tarea: %s — %s
Prioridad: %s`, memberName, memberRole, taskTitle, taskDesc, taskPriority))
}

func (c *Client) FollowUp(ctx context.Context, memberName, memberRole, taskTitle, taskPriority string, attempt int, daysSince int, responsePattern string) (string, error) {
	tone := map[int]string{
		0: "amable y casual — check-in informal, ofrece ayuda",
		1: "amable pero directo — pide un update, ofrece ayuda",
		2: "profesional y directo — la tarea necesita atención, pide ETA, menciona el sprint. NO agresivo",
		3: "cálido pero honesto — necesitarás escalar o reasignar. Enmárcalo como querer ayudar, NO como amenaza",
	}[attempt]
	if tone == "" {
		tone = "profesional"
	}

	return c.Generate(ctx, fmt.Sprintf(`Escribe un seguimiento CORTO (2-3 oraciones) en español. NUNCA acoses. Sin asunto.

Para: %s (%s, responde %s)
Tarea: %s (prioridad: %s)
Días desde asignación: %d, Intento: %d/3
Tono: %s`, memberName, memberRole, responsePattern, taskTitle, taskPriority, daysSince, attempt, tone))
}

func (c *Client) CoordinationAnalysis(ctx context.Context, projectContext, activitySummary, messageHistory string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Análisis de coordinación. Máximo 8-10 líneas. Solo bullets accionables.
- Quién está bien, quién necesita atención (1 línea por persona)
- Bloqueadores y qué hacer (solo si hay)
- 2-3 acciones concretas a tomar YA

PROYECTO: %s
ACTIVIDAD: %s
MENSAJES: %s`, projectContext, activitySummary, messageHistory))
}

func (c *Client) SprintRetro(ctx context.Context, projectContext, messageHistory string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Retro del sprint. Máximo 10 líneas total. Bullets.
- 2-3 cosas que salieron bien
- 2-3 cosas que mejorar
- 1 línea por persona (constructiva)

PROYECTO: %s
MENSAJES: %s`, projectContext, messageHistory))
}

// ─── Smart Assignment ───────────────────────────────────

func (c *Client) SmartAssign(ctx context.Context, taskTitle, taskComplexity, teamContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`¿Quién debería hacer esta tarea? 3 líneas máximo: recomendado, por qué, alternativa.

Tarea: %s (complejidad: %s)
Equipo: %s`, taskTitle, taskComplexity, teamContext))
}

func (c *Client) EstimateTask(ctx context.Context, taskTitle, taskDesc, taskComplexity, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Estima story points (1, 2, 3, 5, 8, 13) para esta tarea en español. Considera complejidad, incertidumbre y tareas similares del proyecto.

Tarea: %s
Descripción: %s
Complejidad: %s
Contexto: %s

Proporciona: estimación en puntos con razonamiento breve.`, taskTitle, taskDesc, taskComplexity, projectContext))
}

func (c *Client) SprintPlan(ctx context.Context, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Plan del sprint. Máximo 10 líneas.
- Lista de tareas recomendadas con puntos
- Total puntos vs capacidad
- Objetivo del sprint en 1 oración

%s`, projectContext))
}

// ─── Check-in Scheduling ────────────────────────────────

func (c *Client) ShouldScheduleCheckIn(ctx context.Context, projectContext, recentActivity string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`¿Deberíamos agendar una reunión de check-in del equipo? Considera: tareas bloqueadas, miembros sin responder, proximidad del deadline del sprint, cantidad de escalaciones.

PROYECTO: %s
ACTIVIDAD RECIENTE: %s

Responde con uno de estos formatos:
SCHEDULE: [razón] — attendees: [nombres] — agenda: [temas] — duration: [minutos]
o
SKIP: [razón por la que no se necesita reunión]

Sé conciso. Solo agenda si es genuinamente necesario — lo asíncrono es preferible cuando todo va bien.`, projectContext, recentActivity))
}

// ─── Action Parsing ─────────────────────────────────────

type Action struct {
	Type   string
	Params map[string]string
}

func ParseActions(text string) []Action {
	var actions []Action
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "[ACTION:") {
			continue
		}
		// Parse [ACTION:type key="val" key="val"]
		line = strings.TrimPrefix(line, "[ACTION:")
		line = strings.TrimSuffix(line, "]")

		parts := strings.SplitN(line, " ", 2)
		action := Action{Type: parts[0], Params: make(map[string]string)}

		if len(parts) > 1 {
			rest := parts[1]
			// Simple key="value" parser
			for len(rest) > 0 {
				rest = strings.TrimSpace(rest)
				eqIdx := strings.Index(rest, "=")
				if eqIdx < 0 {
					break
				}
				key := rest[:eqIdx]
				rest = rest[eqIdx+1:]

				if len(rest) > 0 && rest[0] == '"' {
					rest = rest[1:]
					endQ := strings.Index(rest, "\"")
					if endQ >= 0 {
						action.Params[key] = rest[:endQ]
						rest = rest[endQ+1:]
					}
				} else {
					spIdx := strings.Index(rest, " ")
					if spIdx < 0 {
						action.Params[key] = rest
						rest = ""
					} else {
						action.Params[key] = rest[:spIdx]
						rest = rest[spIdx:]
					}
				}
			}
		}
		actions = append(actions, action)
	}
	return actions
}
