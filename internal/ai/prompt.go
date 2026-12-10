package ai

import (
	"encoding/json"
	"fmt"
	"strings"

	"workoverlord/internal/domain"
	"workoverlord/internal/repository"
)

const systemPrompt = `You are WorkOverlord's planning assistant. You receive a privacy-pruned
snapshot of notes and a goal. Propose only changes that are useful for the goal.

Return ONE JSON object, with no markdown and no prose, matching:
{
  "tasks": [
    {"note_id": "<existing task id>", "reason": "...", "status": "pending|in_progress|done|cancelled",
     "importance": 1-5, "effort_min": 0+, "due_at": "<RFC3339 timestamp>",
     "recurrence": {"frequency": "daily|weekly|monthly", "interval": 1+}}
  ],
  "plans": [
    {"title": "...", "type": "info|task|goal|plan|intent", "reason": "...",
     "parent_id": "<existing note id or omit>",
     "task": {"status": "pending", "importance": 1-5, "effort_min": 0+}}
  ]
}

Omit task delta fields you do not want to change. Never reference note ids or parents
outside the supplied context. A recurring task needs a due_at anchor. Keep proposals few
and concrete.`

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type promptPayload struct {
	Goal  string                 `json:"goal"`
	Notes []domain.AIContextNote `json:"notes"`
}

func promptMessages(req repository.AIRequest) []chatMessage {
	payload, err := json.Marshal(promptPayload{Goal: req.Goal, Notes: req.Context})
	if err != nil {
		payload = []byte(`{"goal":"","notes":[]}`)
	}
	return []chatMessage{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: string(payload)},
	}
}

func parseProposalContent(content string) (*repository.AIProposeResult, error) {
	trimmed := strings.TrimSpace(content)
	// Local models sometimes wrap JSON in a markdown fence despite the prompt.
	if strings.HasPrefix(trimmed, "```") {
		trimmed = strings.TrimPrefix(trimmed, "```json")
		trimmed = strings.TrimPrefix(trimmed, "```")
		trimmed = strings.TrimSuffix(trimmed, "```")
		trimmed = strings.TrimSpace(trimmed)
	}
	start := strings.Index(trimmed, "{")
	end := strings.LastIndex(trimmed, "}")
	if start < 0 || end < start {
		return nil, fmt.Errorf("ai: response is not a JSON object")
	}
	body := trimmed[start : end+1]

	var direct repository.AIProposeResult
	if err := json.Unmarshal([]byte(body), &direct); err == nil {
		return normalizeProposals(&direct), nil
	}
	var wrapped struct {
		Proposals repository.AIProposeResult `json:"proposals"`
	}
	if err := json.Unmarshal([]byte(body), &wrapped); err != nil {
		return nil, fmt.Errorf("ai: parse proposal JSON: %w", err)
	}
	return normalizeProposals(&wrapped.Proposals), nil
}

func normalizeProposals(res *repository.AIProposeResult) *repository.AIProposeResult {
	if res.Tasks == nil {
		res.Tasks = []domain.TaskProposal{}
	}
	if res.Plans == nil {
		res.Plans = []domain.PlanProposal{}
	}
	return res
}
