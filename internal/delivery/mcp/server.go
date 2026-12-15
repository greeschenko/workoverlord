// Package mcpapi exposes WorkOverlord as a Model Context Protocol server over
// Streamable HTTP. It is a thin delivery adapter: every tool calls the
// application AgentService, which enforces privacy tiers and domain rules.
package mcpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"workoverlord/internal/application"
	"workoverlord/internal/domain"
)

// Config controls the /mcp endpoint. A non-empty Token requires
// Authorization: Bearer <token>; without a token only loopback clients are
// accepted.
type Config struct {
	Disabled bool
	Token    string
}

// NewHandler builds the authenticated Streamable HTTP MCP handler.
func NewHandler(agent *application.AgentService, cfg Config) http.Handler {
	server := newServer(agent)
	streamable := sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server {
		return server
	}, &sdk.StreamableHTTPOptions{JSONResponse: true})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if cfg.Disabled {
			http.NotFound(w, r)
			return
		}
		if cfg.Token != "" {
			auth := strings.TrimSpace(r.Header.Get("Authorization"))
			const prefix = "Bearer "
			if !strings.HasPrefix(auth, prefix) ||
				subtle.ConstantTimeCompare([]byte(auth[len(prefix):]), []byte(cfg.Token)) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="workoverlord-mcp"`)
				writeJSONError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid bearer token")
				return
			}
		} else if !isLoopbackRemote(r.RemoteAddr) {
			writeJSONError(w, http.StatusForbidden, "forbidden", "MCP is loopback-only without MCP_TOKEN")
			return
		}
		streamable.ServeHTTP(w, r)
	})
}

func isLoopbackRemote(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{"code": code, "message": message},
	})
}

func newServer(agent *application.AgentService) *sdk.Server {
	server := sdk.NewServer(&sdk.Implementation{Name: "workoverlord", Version: "1.0.0"}, &sdk.ServerOptions{
		Instructions: "WorkOverlord notes, tasks, graph relations and canvas positions. " +
			"Reads are pruned to the configured privacy tier (public notes by default). " +
			"Prefer search_notes/get_note before editing; use append_body when adding text. " +
			"Deletes are soft and reversible. Changes take effect immediately.",
	})
	registerReadTools(server, agent)
	registerWriteTools(server, agent)
	return server
}

func register[In any](server *sdk.Server, name, desc string, fn func(context.Context, In) (map[string]any, error)) {
	sdk.AddTool[In, map[string]any](server, &sdk.Tool{Name: name, Description: desc},
		func(ctx context.Context, _ *sdk.CallToolRequest, in In) (*sdk.CallToolResult, map[string]any, error) {
			out, err := fn(ctx, in)
			if err != nil {
				return nil, nil, err
			}
			if out == nil {
				out = map[string]any{"ok": true}
			}
			return nil, out, nil
		})
}

// --- read tool inputs ---

type searchInput struct {
	Query string `json:"query" jsonschema:"full-text search query"`
	Type  string `json:"type,omitempty" jsonschema:"optional note type filter"`
	Tag   string `json:"tag,omitempty" jsonschema:"optional exact tag filter"`
	Limit *int   `json:"limit,omitempty" jsonschema:"max hits (default 20, max 100)"`
}

type getNoteInput struct {
	ID string `json:"id" jsonschema:"note id"`
}

type listNotesInput struct {
	Type   string `json:"type,omitempty" jsonschema:"optional note type filter"`
	Tag    string `json:"tag,omitempty" jsonschema:"optional exact tag filter"`
	Status string `json:"status,omitempty" jsonschema:"optional task status filter"`
	Limit  *int   `json:"limit,omitempty" jsonschema:"max notes (default 50, max 200)"`
}

type nowToolInput struct {
	Tags             []string `json:"tags,omitempty" jsonschema:"optional context tags"`
	AvailableMinutes *int     `json:"available_minutes,omitempty" jsonschema:"optional available minutes"`
	Limit            *int     `json:"limit,omitempty" jsonschema:"max candidates"`
}

type goalNextInput struct {
	GoalID string `json:"goal_id" jsonschema:"goal note id"`
	Limit  *int   `json:"limit,omitempty" jsonschema:"max candidates"`
}

type noteIDInput struct {
	NoteID string `json:"note_id" jsonschema:"note id"`
}

type emptyInput struct{}

func registerReadTools(server *sdk.Server, agent *application.AgentService) {
	register(server, "search_notes", "Full-text search over visible notes; returns compact summaries.", func(ctx context.Context, in searchInput) (map[string]any, error) {
		res, err := agent.Search(ctx, in.Query, in.Type, in.Tag, intValue(in.Limit))
		if err != nil {
			return nil, err
		}
		return map[string]any{"query": res.Query, "hits": res.Hits}, nil
	})
	register(server, "get_note", "Get a visible note with its body, task attributes, visible relations and attachments metadata.", func(ctx context.Context, in getNoteInput) (map[string]any, error) {
		d, err := agent.GetNote(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		return detailMap(d), nil
	})
	register(server, "list_notes", "List visible notes with optional type/tag/status filters.", func(ctx context.Context, in listNotesInput) (map[string]any, error) {
		notes, err := agent.ListNotes(ctx, application.AgentListInput{Type: in.Type, Tag: in.Tag, Status: in.Status, Limit: intValue(in.Limit)})
		if err != nil {
			return nil, err
		}
		return map[string]any{"notes": notes}, nil
	})
	register(server, "now", "Ranked 'what should I do now?' projection over visible tasks.", func(ctx context.Context, in nowToolInput) (map[string]any, error) {
		res, err := agent.Now(ctx, application.NowInput{
			Limit: intValue(in.Limit), ContextTags: in.Tags,
			AvailableMinutes: intValue(in.AvailableMinutes),
		})
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"candidates": res.Candidates, "excluded": res.Excluded, "generated_at": res.GeneratedAt,
		}, nil
	})
	register(server, "goal_next", "Ranked next actions for a visible goal.", func(ctx context.Context, in goalNextInput) (map[string]any, error) {
		res, err := agent.GoalNext(ctx, in.GoalID, intValue(in.Limit))
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"goal": res.Goal, "candidates": res.Candidates, "excluded": res.Excluded,
			"generated_at": res.GeneratedAt,
		}, nil
	})
	register(server, "list_positions", "List stored canvas positions for visible notes and attachments.", func(ctx context.Context, _ emptyInput) (map[string]any, error) {
		nodes, err := agent.ListPositions(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"nodes": nodes}, nil
	})
	register(server, "list_executions", "List a task's work-session history.", func(ctx context.Context, in noteIDInput) (map[string]any, error) {
		execs, err := agent.ListExecutions(ctx, in.NoteID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"executions": execs}, nil
	})
	register(server, "list_instances", "List a task template's occurrences.", func(ctx context.Context, in noteIDInput) (map[string]any, error) {
		insts, err := agent.ListInstances(ctx, in.NoteID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"instances": insts}, nil
	})
	register(server, "list_attachments", "List attachment metadata for a visible note.", func(ctx context.Context, in noteIDInput) (map[string]any, error) {
		atts, err := agent.ListAttachments(ctx, in.NoteID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"attachments": atts}, nil
	})
}

// --- write tool inputs ---

type taskInput struct {
	Status     string           `json:"status,omitempty" jsonschema:"pending | in_progress | done | cancelled"`
	Importance *int             `json:"importance,omitempty" jsonschema:"1..5"`
	EffortMin  *int             `json:"effort_min,omitempty" jsonschema:"estimated minutes"`
	DueAt      *string          `json:"due_at,omitempty" jsonschema:"RFC3339 timestamp; empty clears due on replace_task"`
	Recurrence *recurrenceInput `json:"recurrence,omitempty" jsonschema:"recurrence rule"`
}

type recurrenceInput struct {
	Frequency string `json:"frequency" jsonschema:"daily | weekly | monthly"`
	Interval  *int   `json:"interval,omitempty" jsonschema:"every N units (default 1)"`
}

type createNoteInput struct {
	Type            string     `json:"type,omitempty" jsonschema:"info | task | goal | plan | intent (default info)"`
	Title           string     `json:"title" jsonschema:"note title"`
	Body            string     `json:"body,omitempty" jsonschema:"markdown body"`
	Tags            []string   `json:"tags,omitempty" jsonschema:"tags"`
	Privacy         string     `json:"privacy,omitempty" jsonschema:"public | local-ai | cloud-forbidden (default public)"`
	Task            *taskInput `json:"task,omitempty" jsonschema:"task attributes for type=task"`
	ParentIDs       []string   `json:"parent_ids,omitempty" jsonschema:"optional part_of parent note ids"`
	PreferredParent string     `json:"preferred_parent,omitempty" jsonschema:"preferred parent for tree rendering"`
}

type updateNoteInput struct {
	ID              string     `json:"id" jsonschema:"note id"`
	Title           *string    `json:"title,omitempty" jsonschema:"new title"`
	Body            *string    `json:"body,omitempty" jsonschema:"replacement body"`
	Tags            *[]string  `json:"tags,omitempty" jsonschema:"replacement tags"`
	Privacy         *string    `json:"privacy,omitempty" jsonschema:"new privacy scope"`
	PreferredParent *string    `json:"preferred_parent,omitempty" jsonschema:"new preferred parent"`
	Task            *taskInput `json:"task,omitempty" jsonschema:"partial task update (non-zero fields only)"`
}

type appendBodyInput struct {
	ID   string `json:"id" jsonschema:"note id"`
	Text string `json:"text" jsonschema:"text to append to the body"`
}

type idInput struct {
	ID string `json:"id" jsonschema:"note id"`
}

type convertTypeInput struct {
	ID   string `json:"id" jsonschema:"note id"`
	Type string `json:"type" jsonschema:"target note type"`
}

type promoteInput struct {
	ID   string     `json:"id" jsonschema:"info note id"`
	Task *taskInput `json:"task,omitempty" jsonschema:"initial task attributes"`
}

type replaceTaskInput struct {
	ID   string    `json:"id" jsonschema:"task note id"`
	Task taskInput `json:"task" jsonschema:"complete task attributes (omitted due/recurrence clear them)"`
}

type relationInput struct {
	From string `json:"from" jsonschema:"source note id"`
	To   string `json:"to" jsonschema:"target note id"`
	Kind string `json:"kind" jsonschema:"part_of | depends_on | related_to | derived_from"`
}

type moveNoteInput struct {
	ID        string   `json:"id" jsonschema:"note id"`
	ParentIDs []string `json:"parent_ids" jsonschema:"complete list of part_of parents; empty = root"`
}

type positionInput struct {
	Kind   string  `json:"kind" jsonschema:"note | attachment"`
	NodeID string  `json:"node_id" jsonschema:"node id"`
	X      float64 `json:"x" jsonschema:"world x"`
	Y      float64 `json:"y" jsonschema:"world y"`
	Pinned *bool   `json:"pinned,omitempty" jsonschema:"keep position through arrange"`
}

type positionsInput struct {
	Nodes []positionInput `json:"nodes" jsonschema:"positions to upsert"`
}

type executionEndInput struct {
	NoteID string `json:"note_id" jsonschema:"task note id"`
	Status string `json:"status" jsonschema:"done | cancelled | deferred"`
	Effort int    `json:"effort_min" jsonschema:"actual effort in minutes"`
}

type executionIDInput struct {
	ID string `json:"id" jsonschema:"execution id"`
}

type materializeInput struct {
	NoteID       string `json:"note_id" jsonschema:"task template note id"`
	HorizonHours *int   `json:"horizon_hours,omitempty" jsonschema:"materialization horizon in hours"`
}

type updateInstanceInput struct {
	ID       string  `json:"id" jsonschema:"instance id"`
	Status   *string `json:"status,omitempty" jsonschema:"pending | in_progress | done | cancelled"`
	Override *bool   `json:"override,omitempty" jsonschema:"override flag"`
}

type instanceIDInput struct {
	ID string `json:"id" jsonschema:"instance id"`
}

type addLinkInput struct {
	NoteID string `json:"note_id" jsonschema:"note id"`
	URL    string `json:"url" jsonschema:"http(s) URL"`
	Title  string `json:"title,omitempty" jsonschema:"optional title override"`
}

type linkAttachmentInput struct {
	AttachmentID string `json:"attachment_id" jsonschema:"attachment id"`
	NoteID       string `json:"note_id" jsonschema:"note id"`
}

type attachmentIDInput struct {
	ID string `json:"id" jsonschema:"attachment id"`
}

func registerWriteTools(server *sdk.Server, agent *application.AgentService) {
	register(server, "create_note", "Create a note (default privacy public), optionally under part_of parents.", func(ctx context.Context, in createNoteInput) (map[string]any, error) {
		task, err := convertTask(in.Task)
		if err != nil {
			return nil, err
		}
		d, err := agent.CreateNote(ctx, application.AgentCreateInput{
			Type: domain.NoteType(in.Type), Title: in.Title, Body: in.Body, Tags: in.Tags,
			Privacy: in.Privacy, Task: task, ParentIDs: in.ParentIDs,
			PreferredParent: in.PreferredParent,
		})
		if err != nil {
			return nil, err
		}
		return detailMap(d), nil
	})
	register(server, "update_note", "Partially update a visible note's title/body/tags/privacy/task or preferred parent.", func(ctx context.Context, in updateNoteInput) (map[string]any, error) {
		task, err := convertTask(in.Task)
		if err != nil {
			return nil, err
		}
		d, err := agent.UpdateNote(ctx, in.ID, application.AgentUpdateInput{
			Title: in.Title, Body: in.Body, Tags: in.Tags, Privacy: in.Privacy,
			PreferredParent: in.PreferredParent, Task: task,
		})
		if err != nil {
			return nil, err
		}
		return detailMap(d), nil
	})
	register(server, "append_body", "Append text to a visible note's markdown body without replacing existing content.", func(ctx context.Context, in appendBodyInput) (map[string]any, error) {
		d, err := agent.AppendBody(ctx, in.ID, in.Text)
		if err != nil {
			return nil, err
		}
		return detailMap(d), nil
	})
	register(server, "delete_note", "Soft-delete a visible note (reversible with restore_note).", func(ctx context.Context, in idInput) (map[string]any, error) {
		if err := agent.DeleteNote(ctx, in.ID); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "id": in.ID}, nil
	})
	register(server, "restore_note", "Restore a soft-deleted visible note.", func(ctx context.Context, in idInput) (map[string]any, error) {
		d, err := agent.RestoreNote(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		return detailMap(d), nil
	})
	register(server, "convert_type", "Convert a visible note to another type (domain guards apply).", func(ctx context.Context, in convertTypeInput) (map[string]any, error) {
		d, err := agent.ConvertType(ctx, in.ID, domain.NoteType(in.Type))
		if err != nil {
			return nil, err
		}
		return detailMap(d), nil
	})
	register(server, "promote_note", "Promote a visible info note to a task.", func(ctx context.Context, in promoteInput) (map[string]any, error) {
		task, err := convertTask(in.Task)
		if err != nil {
			return nil, err
		}
		d, err := agent.PromoteNote(ctx, in.ID, task)
		if err != nil {
			return nil, err
		}
		return detailMap(d), nil
	})
	register(server, "demote_note", "Demote a visible task to info (blocked while children or dependents exist).", func(ctx context.Context, in idInput) (map[string]any, error) {
		d, err := agent.DemoteNote(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		return detailMap(d), nil
	})
	register(server, "replace_task", "Replace all task attributes on a visible task note (omitted due/recurrence are cleared).", func(ctx context.Context, in replaceTaskInput) (map[string]any, error) {
		task, err := convertTask(&in.Task)
		if err != nil {
			return nil, err
		}
		if task == nil {
			task = &domain.TaskAttributes{}
		}
		d, err := agent.ReplaceTask(ctx, in.ID, *task)
		if err != nil {
			return nil, err
		}
		return detailMap(d), nil
	})
	register(server, "add_relation", "Add a validated relation between two visible notes.", func(ctx context.Context, in relationInput) (map[string]any, error) {
		if err := agent.AddRelation(ctx, in.From, in.To, domain.RelationKind(in.Kind)); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	register(server, "remove_relation", "Remove a relation between two visible notes.", func(ctx context.Context, in relationInput) (map[string]any, error) {
		if err := agent.RemoveRelation(ctx, in.From, in.To, domain.RelationKind(in.Kind)); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	register(server, "move_note", "Replace a visible note's part_of parents (empty list detaches to root).", func(ctx context.Context, in moveNoteInput) (map[string]any, error) {
		d, err := agent.MoveNote(ctx, in.ID, in.ParentIDs)
		if err != nil {
			return nil, err
		}
		return detailMap(d), nil
	})
	register(server, "set_position", "Move or pin a visible note/attachment node on the canvas.", func(ctx context.Context, in positionInput) (map[string]any, error) {
		nodes, err := agent.SetPositions(ctx, []application.AgentPositionInput{{
			Kind: in.Kind, NodeID: in.NodeID, X: in.X, Y: in.Y, Pinned: in.Pinned,
		}})
		if err != nil {
			return nil, err
		}
		return map[string]any{"nodes": nodes}, nil
	})
	register(server, "set_positions", "Bulk-move or pin visible canvas nodes.", func(ctx context.Context, in positionsInput) (map[string]any, error) {
		inputs := make([]application.AgentPositionInput, 0, len(in.Nodes))
		for _, n := range in.Nodes {
			inputs = append(inputs, application.AgentPositionInput{
				Kind: n.Kind, NodeID: n.NodeID, X: n.X, Y: n.Y, Pinned: n.Pinned,
			})
		}
		nodes, err := agent.SetPositions(ctx, inputs)
		if err != nil {
			return nil, err
		}
		return map[string]any{"nodes": nodes}, nil
	})
	register(server, "start_execution", "Start an open work session on a visible task.", func(ctx context.Context, in noteIDInput) (map[string]any, error) {
		ex, err := agent.StartExecution(ctx, in.NoteID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"execution": ex}, nil
	})
	register(server, "end_execution", "Finish a task's open work session.", func(ctx context.Context, in executionEndInput) (map[string]any, error) {
		ex, err := agent.EndExecution(ctx, in.NoteID, domain.ExecutionStatus(in.Status), in.Effort)
		if err != nil {
			return nil, err
		}
		return map[string]any{"execution": ex}, nil
	})
	register(server, "reopen_execution", "Reopen a deferred execution.", func(ctx context.Context, in executionIDInput) (map[string]any, error) {
		ex, err := agent.ReopenExecution(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"execution": ex}, nil
	})
	register(server, "materialize_instances", "Materialize task occurrences for a visible task template.", func(ctx context.Context, in materializeInput) (map[string]any, error) {
		insts, err := agent.MaterializeInstances(ctx, in.NoteID, intValue(in.HorizonHours))
		if err != nil {
			return nil, err
		}
		return map[string]any{"instances": insts}, nil
	})
	register(server, "update_instance", "Partially update a visible task occurrence.", func(ctx context.Context, in updateInstanceInput) (map[string]any, error) {
		var status *domain.TaskStatus
		if in.Status != nil {
			s := domain.TaskStatus(*in.Status)
			status = &s
		}
		inst, err := agent.UpdateInstance(ctx, in.ID, status, in.Override)
		if err != nil {
			return nil, err
		}
		return map[string]any{"instance": inst}, nil
	})
	register(server, "complete_instance", "Complete a visible task occurrence.", func(ctx context.Context, in instanceIDInput) (map[string]any, error) {
		inst, err := agent.CompleteInstance(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"instance": inst}, nil
	})
	register(server, "cancel_instance", "Cancel a visible task occurrence.", func(ctx context.Context, in instanceIDInput) (map[string]any, error) {
		inst, err := agent.CancelInstance(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"instance": inst}, nil
	})
	register(server, "add_link", "Add an external link attachment (YouTube/Maps/generic URL).", func(ctx context.Context, in addLinkInput) (map[string]any, error) {
		a, err := agent.AddLink(ctx, in.NoteID, in.URL, in.Title)
		if err != nil {
			return nil, err
		}
		return map[string]any{"attachment": a}, nil
	})
	register(server, "refresh_link", "Refetch metadata/preview for a visible link attachment.", func(ctx context.Context, in attachmentIDInput) (map[string]any, error) {
		a, err := agent.RefreshLink(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"attachment": a}, nil
	})
	register(server, "link_attachment", "Reuse a visible attachment on another visible note.", func(ctx context.Context, in linkAttachmentInput) (map[string]any, error) {
		if err := agent.LinkAttachment(ctx, in.AttachmentID, in.NoteID); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	register(server, "unlink_attachment", "Remove an attachment reuse edge from a note.", func(ctx context.Context, in linkAttachmentInput) (map[string]any, error) {
		if err := agent.UnlinkAttachment(ctx, in.AttachmentID, in.NoteID); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, nil
	})
	register(server, "delete_attachment", "Soft-delete a visible attachment (reversible with restore_attachment).", func(ctx context.Context, in attachmentIDInput) (map[string]any, error) {
		if err := agent.DeleteAttachment(ctx, in.ID); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "id": in.ID}, nil
	})
	register(server, "restore_attachment", "Restore a soft-deleted visible attachment.", func(ctx context.Context, in attachmentIDInput) (map[string]any, error) {
		a, err := agent.RestoreAttachment(ctx, in.ID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"attachment": a}, nil
	})
}

func detailMap(d *application.AgentNoteDetail) map[string]any {
	return map[string]any{"note": d.Note, "relations": d.Relations, "attachments": d.Attachments}
}

func intValue(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

func convertTask(in *taskInput) (*domain.TaskAttributes, error) {
	if in == nil {
		return nil, nil
	}
	ta := &domain.TaskAttributes{
		Status:    domain.TaskStatus(in.Status),
		EffortMin: intValue(in.EffortMin),
	}
	if in.Importance != nil {
		ta.Importance = *in.Importance
	}
	if in.DueAt != nil && strings.TrimSpace(*in.DueAt) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*in.DueAt))
		if err != nil {
			return nil, fmt.Errorf("due_at must be RFC3339: %w", err)
		}
		ta.DueAt = &parsed
	}
	if in.Recurrence != nil {
		interval := 1
		if in.Recurrence.Interval != nil {
			interval = *in.Recurrence.Interval
		}
		ta.Recurrence = &domain.Recurrence{
			Frequency: domain.Frequency(in.Recurrence.Frequency),
			Interval:  interval,
		}
	}
	if ta.Status == "" && ta.Importance == 0 && ta.EffortMin == 0 && ta.DueAt == nil && ta.Recurrence == nil {
		return nil, nil
	}
	return ta, nil
}
