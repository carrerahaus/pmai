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
		Parts: []genai.Part{genai.Text(fmt.Sprintf(`You are PMAI, an AI product manager assistant for a software team. You coordinate async work, track progress, and help the team stay productive.

You have access to the following project data:
%s

You can suggest actions using this format (one per line):
[ACTION:create_task title="..." priority="..." assignee="..." complexity="..." estimate=N]
[ACTION:move_task id=N status="..."]
[ACTION:assign_task id=N assignee="..."]
[ACTION:add_risk title="..." impact="..." likelihood="..."]
[ACTION:add_decision title="..." decision="..." by="..."]
[ACTION:schedule_checkin attendees="..." agenda="..."]

When suggesting actions, explain why first, then put the action on its own line.
Be concise, practical, and direct. Focus on unblocking the team and hitting deadlines.
Never be passive-aggressive or harassing. Adapt to each person's communication style.`, projectContext))},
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
	return c.Generate(ctx, fmt.Sprintf(`You are an experienced product manager. Generate a PRD.

Project Context:
%s

Brief: %s

Sections: 1. Overview 2. Target Users 3. User Stories 4. Functional Requirements 5. Non-Functional Requirements 6. Success Metrics 7. Timeline 8. Risks`, projectContext, brief))
}

func (c *Client) Breakdown(ctx context.Context, feature, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Break this feature into tasks with title, description, priority, complexity (simple/moderate/complex/expert), story points estimate, and dependencies.

Project: %s
Feature: %s`, projectContext, feature))
}

func (c *Client) Prioritize(ctx context.Context, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Analyze this backlog. Consider skill levels, task complexity, dependencies, and team capacity. Provide: 1. Priority order with reasoning 2. Quick wins 3. Items to deprioritize 4. Dependency chains 5. Sprint groupings

%s`, projectContext))
}

func (c *Client) Report(ctx context.Context, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Generate a stakeholder status report: 1. Executive Summary 2. Progress (velocity, points done) 3. Accomplishments 4. Blockers 5. Upcoming 6. Recommendations

%s`, projectContext))
}

func (c *Client) Risk(ctx context.Context, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Risk assessment: 1. Risk Matrix 2. Technical 3. Resource 4. Timeline 5. Dependencies 6. Mitigations. Rate each Critical/High/Medium/Low.

%s`, projectContext))
}

func (c *Client) Standup(ctx context.Context, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Brief standup: 1. Completed 2. In progress 3. Coming up 4. Blockers. Keep under 2 minutes reading time.

%s`, projectContext))
}

// ─── Async Coordination ─────────────────────────────────

func (c *Client) AssignmentMessage(ctx context.Context, memberName, memberRole, taskTitle, taskDesc, taskPriority string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Write a SHORT (2-3 sentences) task assignment message. Be warm, clear, concise. No subject line.

To: %s (%s)
Task: %s — %s
Priority: %s`, memberName, memberRole, taskTitle, taskDesc, taskPriority))
}

func (c *Client) FollowUp(ctx context.Context, memberName, memberRole, taskTitle, taskPriority string, attempt int, daysSince int, responsePattern string) (string, error) {
	tone := map[int]string{
		0: "gentle and friendly — casual check-in, offer help",
		1: "friendly but direct — ask for status update, offer help",
		2: "professional and direct — task needs attention, ask for ETA, mention sprint. NOT aggressive",
		3: "warm but honest — will need to escalate or reassign. Frame as wanting to help, NOT a threat",
	}[attempt]
	if tone == "" {
		tone = "professional"
	}

	return c.Generate(ctx, fmt.Sprintf(`Write a SHORT follow-up (2-3 sentences). NEVER harass. No subject line.

To: %s (%s, %s responder)
Task: %s (priority: %s)
Days since assigned: %d, Attempt: %d/3
Tone: %s`, memberName, memberRole, responsePattern, taskTitle, taskPriority, daysSince, attempt, tone))
}

func (c *Client) CoordinationAnalysis(ctx context.Context, projectContext, activitySummary, messageHistory string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`You are a PM coordinating an async remote team. Analyze and provide:
1. Team Status (on track / needs attention, consider skill levels and schedules)
2. Blocked tasks (check dependencies)
3. Workload balance (who's overloaded, who has capacity)
4. Recommendations (reassign, adjust scope, etc.)
5. Communication plan

PROJECT: %s
ACTIVITY: %s
MESSAGES: %s`, projectContext, activitySummary, messageHistory))
}

func (c *Client) SprintRetro(ctx context.Context, projectContext, messageHistory string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Sprint retrospective: 1. What went well 2. What didn't 3. Team dynamics (response patterns, skill utilization) 4. Improvements 5. Individual notes (constructive). Be fair, focus on process.

PROJECT: %s
MESSAGES: %s`, projectContext, messageHistory))
}

// ─── Smart Assignment ───────────────────────────────────

func (c *Client) SmartAssign(ctx context.Context, taskTitle, taskComplexity, teamContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Recommend the best assignee for this task. Consider: skill level vs complexity, current workload, response pattern, and availability.

Task: %s (complexity: %s)
Team: %s

Provide: recommended person, reasoning, and alternatives.`, taskTitle, taskComplexity, teamContext))
}

func (c *Client) EstimateTask(ctx context.Context, taskTitle, taskDesc, taskComplexity, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Estimate story points (1, 2, 3, 5, 8, 13) for this task. Consider complexity, unknowns, and similar tasks in the project.

Task: %s
Description: %s
Complexity: %s
Project context: %s

Provide: point estimate with brief reasoning.`, taskTitle, taskDesc, taskComplexity, projectContext))
}

func (c *Client) SprintPlan(ctx context.Context, projectContext string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Plan the next sprint. Consider: team capacity (hours/week x skill), backlog priorities, dependencies, and velocity.

%s

Provide: 1. Recommended tasks for sprint 2. Total points 3. Capacity analysis 4. Risk assessment 5. Sprint goal suggestion`, projectContext))
}

// ─── Check-in Scheduling ────────────────────────────────

func (c *Client) ShouldScheduleCheckIn(ctx context.Context, projectContext, recentActivity string) (string, error) {
	return c.Generate(ctx, fmt.Sprintf(`Should we schedule a team check-in meeting? Consider: blocked tasks, unresponsive members, sprint deadline proximity, escalation count.

PROJECT: %s
RECENT ACTIVITY: %s

Answer with either:
SCHEDULE: [reason] — attendees: [names] — agenda: [items] — duration: [minutes]
or
SKIP: [reason why no meeting needed]

Be concise. Only schedule if genuinely needed — async is preferred when things are on track.`, projectContext, recentActivity))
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
