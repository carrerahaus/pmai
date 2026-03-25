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
