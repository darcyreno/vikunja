package main

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// result is every tool's structured output: the Vikunja objects involved.
type result struct {
	Data any `json:"data"`
}

type project struct {
	ID              int64  `json:"id"`
	Title           string `json:"title"`
	Description     string `json:"description,omitempty"`
	Identifier      string `json:"identifier,omitempty"`
	ParentProjectID int64  `json:"parent_project_id,omitempty"`
	IsArchived      bool   `json:"is_archived"`
}

type label struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	HexColor string `json:"hex_color,omitempty"`
}

type comment struct {
	ID      int64  `json:"id"`
	Comment string `json:"comment"`
	Created string `json:"created"`
	Author  struct {
		Username string `json:"username"`
	} `json:"author"`
}

type task struct {
	ID          int64     `json:"id"`
	Identifier  string    `json:"identifier,omitempty"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	ProjectID   int64     `json:"project_id"`
	Done        bool      `json:"done"`
	DueDate     string    `json:"due_date,omitempty"`
	Priority    int64     `json:"priority,omitempty"`
	PercentDone float64   `json:"percent_done,omitempty"`
	Labels      []label   `json:"labels,omitempty"`
	Comments    []comment `json:"comments,omitempty"`
	Updated     string    `json:"updated,omitempty"`
}

// Vikunja uses 0001-01-01 for "no date"; agents should see an empty value.
func (t *task) tidy() {
	if strings.HasPrefix(t.DueDate, "0001-") {
		t.DueDate = ""
	}
}

// parseDate accepts YYYY-MM-DD (end of that day, UTC) or RFC 3339; "" clears it.
func parseDate(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "none") {
		return "0001-01-01T00:00:00Z", nil
	}
	if d, err := time.Parse("2006-01-02", s); err == nil {
		return d.Add(23*time.Hour + 59*time.Minute).Format(time.RFC3339), nil
	}
	if d, err := time.Parse(time.RFC3339, s); err == nil {
		return d.Format(time.RFC3339), nil
	}
	return "", fmt.Errorf("due_date %q: use YYYY-MM-DD or RFC 3339, or \"none\" to clear", s)
}

func ok(v any) (*mcp.CallToolResult, result, error) { return nil, result{Data: v}, nil }

func id(n int64) string { return strconv.FormatInt(n, 10) }

func register(s *mcp.Server, c *client) {
	type listProjectsIn struct {
		IncludeArchived bool `json:"include_archived,omitempty" jsonschema:"also list archived projects"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "list_projects", Description: "List Vikunja projects (id, title, parent, archived)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in listProjectsIn) (*mcp.CallToolResult, result, error) {
			q := url.Values{"per_page": {"250"}}
			if in.IncludeArchived {
				q.Set("is_archived", "true")
			}
			var ps []project
			if err := c.do(ctx, http.MethodGet, "/projects", q, nil, &ps); err != nil {
				return nil, result{}, err
			}
			return ok(ps)
		})

	type createProjectIn struct {
		Title           string `json:"title" jsonschema:"project title"`
		Description     string `json:"description,omitempty" jsonschema:"project description (HTML or plain text)"`
		ParentProjectID int64  `json:"parent_project_id,omitempty" jsonschema:"id of the parent project, for a sub-project"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "create_project", Description: "Create a project, optionally under a parent project."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in createProjectIn) (*mcp.CallToolResult, result, error) {
			body := map[string]any{"title": in.Title, "description": in.Description}
			if in.ParentProjectID > 0 {
				body["parent_project_id"] = in.ParentProjectID
			}
			var p project
			if err := c.do(ctx, http.MethodPut, "/projects", nil, body, &p); err != nil {
				return nil, result{}, err
			}
			return ok(p)
		})

	type projectIn struct {
		ProjectID int64 `json:"project_id" jsonschema:"the project's id"`
	}
	archive := func(archived bool) mcp.ToolHandlerFor[projectIn, result] {
		return func(ctx context.Context, _ *mcp.CallToolRequest, in projectIn) (*mcp.CallToolResult, result, error) {
			p, err := c.patch(ctx, "/projects/"+id(in.ProjectID), map[string]any{"is_archived": archived})
			if err != nil {
				return nil, result{}, err
			}
			return ok(map[string]any{"id": p["id"], "title": p["title"], "is_archived": p["is_archived"]})
		}
	}
	mcp.AddTool(s, &mcp.Tool{Name: "archive_project", Description: "Archive a project. Its tasks stay but become read-only. Reversible with unarchive_project."}, archive(true))
	mcp.AddTool(s, &mcp.Tool{Name: "unarchive_project", Description: "Unarchive a project."}, archive(false))

	type searchIn struct {
		Query       string `json:"query,omitempty" jsonschema:"words to match in task titles or descriptions"`
		ProjectID   int64  `json:"project_id,omitempty" jsonschema:"only tasks in this project"`
		IncludeDone bool   `json:"include_done,omitempty" jsonschema:"also return completed tasks"`
		Page        int    `json:"page,omitempty" jsonschema:"page number, from 1; 50 tasks per page"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "search_tasks", Description: "Find tasks by text and/or project. Open tasks only unless include_done is true."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in searchIn) (*mcp.CallToolResult, result, error) {
			q := url.Values{"per_page": {"50"}, "sort_by": {"due_date", "id"}, "order_by": {"asc", "desc"}}
			if in.Page > 1 {
				q.Set("page", strconv.Itoa(in.Page))
			}
			if in.Query != "" {
				q.Set("s", in.Query)
			}
			if !in.IncludeDone {
				q.Set("filter", "done = false")
			}
			path := "/tasks"
			if in.ProjectID > 0 {
				path = "/projects/" + id(in.ProjectID) + "/tasks"
			}
			var ts []task
			if err := c.do(ctx, http.MethodGet, path, q, nil, &ts); err != nil {
				return nil, result{}, err
			}
			for i := range ts {
				ts[i].tidy()
			}
			return ok(ts)
		})

	type taskIn struct {
		TaskID int64 `json:"task_id" jsonschema:"the task's numeric id"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "get_task", Description: "Read one task with its labels and comments."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in taskIn) (*mcp.CallToolResult, result, error) {
			var t task
			if err := c.do(ctx, http.MethodGet, "/tasks/"+id(in.TaskID), nil, nil, &t); err != nil {
				return nil, result{}, err
			}
			var cs []comment
			if err := c.do(ctx, http.MethodGet, "/tasks/"+id(in.TaskID)+"/comments", nil, nil, &cs); err != nil {
				return nil, result{}, err
			}
			t.Comments = cs
			t.tidy()
			return ok(t)
		})

	type createTaskIn struct {
		ProjectID   int64  `json:"project_id" jsonschema:"project to add the task to"`
		Title       string `json:"title" jsonschema:"task title"`
		Description string `json:"description,omitempty" jsonschema:"details (HTML or plain text)"`
		DueDate     string `json:"due_date,omitempty" jsonschema:"YYYY-MM-DD or RFC 3339"`
		Priority    int64  `json:"priority,omitempty" jsonschema:"0 unset, 1 low, 2 medium, 3 high, 4 urgent, 5 do now"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "create_task", Description: "Create a task in a project."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in createTaskIn) (*mcp.CallToolResult, result, error) {
			body := map[string]any{"title": in.Title, "description": in.Description, "priority": in.Priority}
			if in.DueDate != "" {
				d, err := parseDate(in.DueDate)
				if err != nil {
					return nil, result{}, err
				}
				body["due_date"] = d
			}
			var t task
			if err := c.do(ctx, http.MethodPut, "/projects/"+id(in.ProjectID)+"/tasks", nil, body, &t); err != nil {
				return nil, result{}, err
			}
			t.tidy()
			return ok(t)
		})

	type updateTaskIn struct {
		TaskID      int64    `json:"task_id" jsonschema:"the task's numeric id"`
		Title       *string  `json:"title,omitempty" jsonschema:"new title"`
		Description *string  `json:"description,omitempty" jsonschema:"new description (replaces the old one)"`
		DueDate     *string  `json:"due_date,omitempty" jsonschema:"YYYY-MM-DD, RFC 3339, or none to clear"`
		Priority    *int64   `json:"priority,omitempty" jsonschema:"0-5"`
		ProjectID   *int64   `json:"project_id,omitempty" jsonschema:"move the task to this project"`
		PercentDone *float64 `json:"percent_done,omitempty" jsonschema:"progress from 0 to 1"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "update_task", Description: "Change a task's title, description, due date, priority, progress or project. Only the given fields change."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in updateTaskIn) (*mcp.CallToolResult, result, error) {
			change := map[string]any{}
			if in.Title != nil {
				change["title"] = *in.Title
			}
			if in.Description != nil {
				change["description"] = *in.Description
			}
			if in.DueDate != nil {
				d, err := parseDate(*in.DueDate)
				if err != nil {
					return nil, result{}, err
				}
				change["due_date"] = d
			}
			if in.Priority != nil {
				change["priority"] = *in.Priority
			}
			if in.ProjectID != nil {
				change["project_id"] = *in.ProjectID
			}
			if in.PercentDone != nil {
				change["percent_done"] = *in.PercentDone
			}
			if len(change) == 0 {
				return nil, result{}, fmt.Errorf("nothing to change")
			}
			t, err := c.patch(ctx, "/tasks/"+id(in.TaskID), change)
			if err != nil {
				return nil, result{}, err
			}
			return ok(map[string]any{"id": t["id"], "title": t["title"], "project_id": t["project_id"], "due_date": t["due_date"], "priority": t["priority"], "done": t["done"]})
		})

	done := func(isDone bool) mcp.ToolHandlerFor[taskIn, result] {
		return func(ctx context.Context, _ *mcp.CallToolRequest, in taskIn) (*mcp.CallToolResult, result, error) {
			t, err := c.patch(ctx, "/tasks/"+id(in.TaskID), map[string]any{"done": isDone})
			if err != nil {
				return nil, result{}, err
			}
			return ok(map[string]any{"id": t["id"], "title": t["title"], "done": t["done"]})
		}
	}
	mcp.AddTool(s, &mcp.Tool{Name: "complete_task", Description: "Mark a task done. Use this instead of deleting."}, done(true))
	mcp.AddTool(s, &mcp.Tool{Name: "reopen_task", Description: "Mark a done task as not done."}, done(false))

	type commentIn struct {
		TaskID  int64  `json:"task_id" jsonschema:"the task's numeric id"`
		Comment string `json:"comment" jsonschema:"comment text (HTML or plain text)"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "add_comment", Description: "Add a comment to a task, e.g. progress notes or a link to a commit."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in commentIn) (*mcp.CallToolResult, result, error) {
			var cm comment
			if err := c.do(ctx, http.MethodPut, "/tasks/"+id(in.TaskID)+"/comments", nil, map[string]any{"comment": in.Comment}, &cm); err != nil {
				return nil, result{}, err
			}
			return ok(cm)
		})

	type noIn struct{}
	mcp.AddTool(s, &mcp.Tool{Name: "list_labels", Description: "List labels (id, title, colour)."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ noIn) (*mcp.CallToolResult, result, error) {
			var ls []label
			if err := c.do(ctx, http.MethodGet, "/labels", url.Values{"per_page": {"250"}}, nil, &ls); err != nil {
				return nil, result{}, err
			}
			return ok(ls)
		})

	type createLabelIn struct {
		Title    string `json:"title" jsonschema:"label title"`
		HexColor string `json:"hex_color,omitempty" jsonschema:"colour as 6 hex digits, e.g. 1973ff"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "create_label", Description: "Create a label."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in createLabelIn) (*mcp.CallToolResult, result, error) {
			var l label
			if err := c.do(ctx, http.MethodPut, "/labels", nil, map[string]any{"title": in.Title, "hex_color": strings.TrimPrefix(in.HexColor, "#")}, &l); err != nil {
				return nil, result{}, err
			}
			return ok(l)
		})

	type labelTaskIn struct {
		TaskID  int64 `json:"task_id" jsonschema:"the task's numeric id"`
		LabelID int64 `json:"label_id" jsonschema:"the label's id (see list_labels)"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "add_label", Description: "Put a label on a task."},
		func(ctx context.Context, _ *mcp.CallToolRequest, in labelTaskIn) (*mcp.CallToolResult, result, error) {
			if err := c.do(ctx, http.MethodPut, "/tasks/"+id(in.TaskID)+"/labels", nil, map[string]any{"label_id": in.LabelID}, nil); err != nil {
				return nil, result{}, err
			}
			return ok(map[string]any{"task_id": in.TaskID, "label_id": in.LabelID})
		})
}
