package ai

import (
	"context"
	"fmt"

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

// --- Product Management ---

func (c *Client) PRD(ctx context.Context, brief, projectContext string) (string, error) {
	prompt := fmt.Sprintf(`You are an experienced product manager. Generate a detailed Product Requirements Document (PRD) based on the following brief.

Project Context:
%s

Brief: %s

Generate a complete PRD with these sections:
1. Overview & Objectives
2. Target Users
3. User Stories
4. Functional Requirements
5. Non-Functional Requirements
6. Success Metrics
7. Timeline & Milestones
8. Risks & Mitigations

Be specific and actionable.`, projectContext, brief)

	return c.Generate(ctx, prompt)
}

func (c *Client) Breakdown(ctx context.Context, feature, projectContext string) (string, error) {
	prompt := fmt.Sprintf(`You are an experienced product manager. Break down the following feature into actionable development tasks.

Project Context:
%s

Feature: %s

For each task provide:
- Title (concise)
- Description (1-2 sentences)
- Priority (critical/high/medium/low)
- Estimated complexity (small/medium/large)
- Dependencies (if any)

Format as a numbered list. Be practical and specific.`, projectContext, feature)

	return c.Generate(ctx, prompt)
}

func (c *Client) Prioritize(ctx context.Context, projectContext string) (string, error) {
	prompt := fmt.Sprintf(`You are an experienced product manager. Analyze the following project backlog and provide prioritization recommendations.

%s

Provide:
1. Recommended priority order with reasoning
2. Quick wins (high impact, low effort)
3. Items that should be deprioritized
4. Dependencies to consider
5. Suggested sprint groupings

Be specific and reference tasks by their IDs.`, projectContext)

	return c.Generate(ctx, prompt)
}

func (c *Client) Report(ctx context.Context, projectContext string) (string, error) {
	prompt := fmt.Sprintf(`You are an experienced product manager. Generate a status report for the following project.

%s

Generate a concise status report with:
1. Executive Summary (2-3 sentences)
2. Progress Overview (percentage done, velocity)
3. Key Accomplishments
4. Current Blockers & Risks
5. Upcoming Priorities
6. Recommendations

Use a professional tone suitable for stakeholder communication.`, projectContext)

	return c.Generate(ctx, prompt)
}

func (c *Client) Risk(ctx context.Context, projectContext string) (string, error) {
	prompt := fmt.Sprintf(`You are an experienced product manager. Perform a risk assessment for the following project.

%s

Analyze and provide:
1. Risk Matrix (likelihood x impact)
2. Technical Risks
3. Resource Risks
4. Timeline Risks
5. Dependency Risks
6. Mitigation Strategies for each risk

Rate each risk as: Critical, High, Medium, or Low.`, projectContext)

	return c.Generate(ctx, prompt)
}

func (c *Client) Standup(ctx context.Context, projectContext string) (string, error) {
	prompt := fmt.Sprintf(`You are an experienced product manager. Generate a standup summary based on the current project state.

%s

Generate a brief standup report:
1. What was completed recently
2. What's currently in progress
3. What's coming up next
4. Any blockers or concerns

Keep it concise — this should take 2 minutes to read.`, projectContext)

	return c.Generate(ctx, prompt)
}

// --- Async Coordination ---

func (c *Client) AssignmentMessage(ctx context.Context, memberName, memberRole, taskTitle, taskDesc, taskPriority string) (string, error) {
	prompt := fmt.Sprintf(`You are a friendly but professional product manager. Write a SHORT task assignment message (2-3 sentences max) for a team member.

Team member: %s (%s)
Task: %s
Description: %s
Priority: %s

Be warm, concise, and clear about what's expected. Don't be robotic. No subject line, just the message body.`, memberName, memberRole, taskTitle, taskDesc, taskPriority)

	return c.Generate(ctx, prompt)
}

func (c *Client) FollowUp(ctx context.Context, memberName, memberRole, taskTitle, taskPriority string, attempt int, daysSinceAssign int, responsePattern string) (string, error) {
	tone := "gentle and friendly"
	instruction := "Send a casual check-in. Ask if they need help or have questions."

	switch attempt {
	case 1:
		tone = "friendly but slightly more direct"
		instruction = "Politely ask for a status update. Offer help if they're blocked."
	case 2:
		tone = "professional and direct, but still respectful"
		instruction = "Clearly state that the task needs attention. Ask for an ETA. Mention the sprint depends on it. Do NOT be aggressive or passive-aggressive."
	case 3:
		tone = "warm but honest"
		instruction = "Let them know you'll need to escalate or reassign if you don't hear back. Frame it as wanting to help, not as a threat."
	}

	prompt := fmt.Sprintf(`You are a product manager. Write a SHORT follow-up message (2-3 sentences max) to a team member about their task.

Team member: %s (%s)
Their communication style: %s responder
Task: %s (priority: %s)
Days since assigned: %d
Follow-up attempt: %d of 3

Tone: %s
Instructions: %s

IMPORTANT: Never be harassing, passive-aggressive, or threatening. Be human. No subject line.`, memberName, memberRole, responsePattern, taskTitle, taskPriority, daysSinceAssign, attempt, tone, instruction)

	return c.Generate(ctx, prompt)
}

func (c *Client) CoordinationAnalysis(ctx context.Context, projectContext, activitySummary, messageHistory string) (string, error) {
	prompt := fmt.Sprintf(`You are an experienced product manager coordinating an async remote team. Analyze the current project state and provide coordination recommendations.

PROJECT STATE:
%s

RECENT ACTIVITY:
%s

MESSAGE HISTORY:
%s

Provide a brief coordination analysis:
1. Team Status - who's on track, who needs attention
2. Blockers & Risks - what could derail the sprint
3. Recommendations - specific actions to take (reassign tasks, adjust scope, etc.)
4. Communication Plan - who to follow up with and how

Keep it actionable and concise. Reference specific tasks and people.`, projectContext, activitySummary, messageHistory)

	return c.Generate(ctx, prompt)
}

func (c *Client) SprintRetro(ctx context.Context, projectContext, messageHistory string) (string, error) {
	prompt := fmt.Sprintf(`You are an experienced product manager. Generate a sprint retrospective based on the project data and communication history.

PROJECT STATE:
%s

COMMUNICATION HISTORY:
%s

Generate a retrospective with:
1. What went well
2. What didn't go well
3. Team dynamics observations (response patterns, collaboration)
4. Actionable improvements for next sprint
5. Individual notes (constructive, supportive)

Be fair, constructive, and specific. Focus on process improvement, not blame.`, projectContext, messageHistory)

	return c.Generate(ctx, prompt)
}
