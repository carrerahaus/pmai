package ai

import (
	"context"
	"fmt"
	"strings"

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
	model := client.GenerativeModel("gemini-2.0-flash")
	model.SetTemperature(0.7)
	return &Client{client: client, model: model}, nil
}

func (c *Client) Close() {
	c.client.Close()
}

func (c *Client) Generate(ctx context.Context, prompt string) (string, error) {
	resp, err := c.model.GenerateContent(ctx, genai.Text(prompt))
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

func (c *Client) StartChat(projectContext string) *ChatSession {
	c.model.SystemInstruction = &genai.Content{
		Parts: []genai.Part{genai.Text(fmt.Sprintf(`Eres PMAI, un asistente de product manager con IA para un equipo de software. Coordinas trabajo asíncrono, haces seguimiento del progreso y ayudas al equipo a ser productivo.

IMPORTANTE: Siempre responde en español.

Datos del proyecto:
%s

Puedes sugerir acciones con este formato (una por línea):
[ACTION:create_task title="..." priority="..." assignee="..." complexity="..." estimate=N]
[ACTION:move_task id=N status="..."]
[ACTION:assign_task id=N assignee="..."]
[ACTION:add_risk title="..." impact="..." likelihood="..."]
[ACTION:add_decision title="..." decision="..." by="..."]
[ACTION:schedule_checkin attendees="..." agenda="..."]

Cuando sugieras acciones, explica primero el por qué, luego pon la acción en su propia línea.
Sé conciso, práctico y directo. Enfócate en desbloquear al equipo y cumplir deadlines.
Nunca seas pasivo-agresivo ni acosador. Adáptate al estilo de comunicación de cada persona.`, projectContext))},
	}
	return &ChatSession{session: c.model.StartChat()}
}

func (cs *ChatSession) Send(ctx context.Context, message string) (string, error) {
	resp, err := cs.session.SendMessage(ctx, genai.Text(message))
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
	return c.Generate(ctx, fmt.Sprintf(`Genera un reporte de estado para stakeholders en español: 1. Resumen Ejecutivo 2. Progreso (velocidad, puntos completados) 3. Logros 4. Bloqueadores 5. Próximos pasos 6. Recomendaciones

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
	return c.Generate(ctx, fmt.Sprintf(`Eres un PM coordinando un equipo remoto asíncrono. Responde en español. Analiza y proporciona:
1. Estado del equipo (en buen camino / necesita atención, considera skill levels y horarios)
2. Tareas bloqueadas (revisa dependencias)
3. Balance de carga (quién está sobrecargado, quién tiene capacidad)
4. Recomendaciones (reasignar, ajustar alcance, etc.)
5. Plan de comunicación

PROYECTO: %s
ACTIVIDAD: %s
MENSAJES: %s`, projectContext, activitySummary, messageHistory))
}

func (c *Client) SprintRetro(ctx context.Context, projectContext, messageHistory string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Retrospectiva del sprint en español: 1. Qué salió bien 2. Qué no salió bien 3. Dinámica del equipo (patrones de respuesta, uso de skills) 4. Mejoras 5. Notas individuales (constructivas). Sé justo, enfócate en el proceso.

PROYECTO: %s
MENSAJES: %s`, projectContext, messageHistory))
}

// ─── Smart Assignment ───────────────────────────────────

func (c *Client) SmartAssign(ctx context.Context, taskTitle, taskComplexity, teamContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Recomienda el mejor asignado para esta tarea en español. Considera: nivel de skill vs complejidad, carga actual, patrón de respuesta y disponibilidad.

Tarea: %s (complejidad: %s)
Equipo: %s

Proporciona: persona recomendada, razonamiento y alternativas.`, taskTitle, taskComplexity, teamContext))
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
	return c.Generate(ctx, fmt.Sprintf(`Planifica el próximo sprint en español. Considera: capacidad del equipo (horas/semana x skill), prioridades del backlog, dependencias y velocidad.

%s

Proporciona: 1. Tareas recomendadas para el sprint 2. Total de puntos 3. Análisis de capacidad 4. Evaluación de riesgos 5. Sugerencia de objetivo del sprint`, projectContext))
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
