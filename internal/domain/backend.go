package domain

import (
	"context"
	"sort"
	"strings"
	"time"
)

// Backend defines the strict protocol adapter boundary between DidaDesk's core
// state machine and the upstream execution transport (DidaCLI adapter or Synthetic Mock).
// UI code MUST NEVER import or call a Backend directly; it only talks to core.Service.
type Backend interface {
	Mode() string
	Label() string
	Doctor(ctx context.Context) (BackendHealth, error)
	SyncAll(ctx context.Context) (SyncResult, error)
	CreateTask(ctx context.Context, req CreateTaskRequest) (Task, error)
	UpdateTask(ctx context.Context, req UpdateTaskRequest) error
	RescheduleTask(ctx context.Context, req RescheduleRequest) (RescheduleResult, error)
	CompleteTask(ctx context.Context, taskID, projectID string) error
	DeleteTask(ctx context.Context, taskID, projectID string) error
	MoveTask(ctx context.Context, taskID, fromProjectID, toProjectID string) error
}

// SyncResult is the normalized full-sync payload returned by a Backend.
type SyncResult struct {
	InboxID    string
	Checkpoint int64
	Projects   []Project
	Tasks      []Task
	SyncedAt   time.Time
}

// NormalizeSyncInbox resolves a reliable InboxID for r without ever guessing
// an ordinary named project as the inbox or carrying unverified IDs across accounts.
// Priority:
//  1. Explicit r.InboxID.
//  2. A unique project in r.Projects explicitly marked Inbox: true.
//
// Conflicting multiple Inbox: true markers leave InboxID empty (fail-closed).
func NormalizeSyncInbox(r *SyncResult) {
	if r == nil {
		return
	}
	r.InboxID = strings.TrimSpace(r.InboxID)
	if r.InboxID == "" {
		var flaggedID string
		flaggedCount := 0
		for _, p := range r.Projects {
			if p.Inbox && strings.TrimSpace(p.ID) != "" {
				flaggedID = strings.TrimSpace(p.ID)
				flaggedCount++
			}
		}
		if flaggedCount == 1 {
			r.InboxID = flaggedID
		}
	}

	names := make(map[string]string, len(r.Projects))
	foundInbox := false
	for i := range r.Projects {
		p := &r.Projects[i]
		p.ID = strings.TrimSpace(p.ID)
		names[p.ID] = p.Name
		p.Inbox = r.InboxID != "" && p.ID == r.InboxID
		if p.Inbox {
			foundInbox = true
		}
	}
	if r.InboxID != "" && !foundInbox {
		names[r.InboxID] = "收件箱"
		r.Projects = append(r.Projects, Project{ID: r.InboxID, Name: "收件箱", Inbox: true})
	}
	for i := range r.Tasks {
		t := &r.Tasks[i]
		if t.ProjectName == "" {
			t.ProjectName = names[t.ProjectID]
		}
	}
}

// FilterQuery describes client-side task projection rules.
type FilterQuery struct {
	View         NavView
	ProjectID    string
	InboxID      string
	Search       string
	UpcomingDays int
	Now          time.Time
}

// FilterTasks projects tasks for the selected navigation view + optional search string.
// Pure function with deterministic ordering: overdue/earliest due first, then higher priority, then title.
func FilterTasks(tasks []Task, q FilterQuery) []Task {
	now := q.Now
	if now.IsZero() {
		now = time.Now()
	}
	days := q.UpcomingDays
	if days <= 0 {
		days = 7
	}
	endOfToday := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, int(time.Second-time.Nanosecond), now.Location())
	endOfUpcoming := endOfToday.AddDate(0, 0, days)
	search := strings.ToLower(strings.TrimSpace(q.Search))

	out := make([]Task, 0, len(tasks))
	for _, t := range tasks {
		if !t.IsActive() {
			continue
		}
		if search != "" && !matchesSearch(t, search) {
			continue
		}
		switch q.View {
		case ViewToday:
			due, ok := effectiveDate(t, now.Location())
			if !ok || due.After(endOfToday) {
				continue
			}
		case ViewInbox:
			if q.InboxID == "" || t.ProjectID != q.InboxID {
				continue
			}
		case ViewUpcoming:
			due, ok := effectiveDate(t, now.Location())
			if !ok || due.After(endOfUpcoming) {
				continue
			}
		case ViewProject:
			if q.ProjectID == "" || t.ProjectID != q.ProjectID {
				continue
			}
		case ViewAll:
			// include all active tasks
		}
		out = append(out, t)
	}

	SortTasks(out, now)
	return out
}

// ViewCounts returns badge counts for Today, Inbox, Upcoming, All, and each project ID.
func ViewCounts(tasks []Task, inboxID string, upcomingDays int, now time.Time) (today, inbox, upcoming, all int, perProject map[string]int) {
	if now.IsZero() {
		now = time.Now()
	}
	if upcomingDays <= 0 {
		upcomingDays = 7
	}
	endOfToday := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, int(time.Second-time.Nanosecond), now.Location())
	endOfUpcoming := endOfToday.AddDate(0, 0, upcomingDays)
	perProject = make(map[string]int)

	for _, t := range tasks {
		if !t.IsActive() {
			continue
		}
		all++
		if t.ProjectID != "" {
			perProject[t.ProjectID]++
		}
		if inboxID != "" && t.ProjectID == inboxID {
			inbox++
		}
		if due, ok := effectiveDate(t, now.Location()); ok {
			if !due.After(endOfToday) {
				today++
			}
			if !due.After(endOfUpcoming) {
				upcoming++
			}
		}
	}
	return today, inbox, upcoming, all, perProject
}

// SortTasks sorts tasks deterministically: dated before undated, earlier due first,
// then higher priority, then title, then stable ID tie-breaker.
func SortTasks(tasks []Task, now time.Time) {
	loc := now.Location()
	if now.IsZero() {
		loc = time.Local
	}
	sort.SliceStable(tasks, func(i, j int) bool {
		a, b := tasks[i], tasks[j]
		aDate, aOK := effectiveDate(a, loc)
		bDate, bOK := effectiveDate(b, loc)
		if aOK != bOK {
			return aOK
		}
		if aOK && !aDate.Equal(bDate) {
			return aDate.Before(bDate)
		}
		if a.Priority != b.Priority {
			return a.Priority > b.Priority
		}
		at, bt := strings.ToLower(a.Title), strings.ToLower(b.Title)
		if at != bt {
			return at < bt
		}
		return a.ID < b.ID
	})
}

func effectiveDate(t Task, loc *time.Location) (time.Time, bool) {
	if t.DueUnix != 0 {
		return time.Unix(t.DueUnix, 0).In(loc), true
	}
	if ts, ok := ParseTime(t.DueDate); ok {
		return ts.In(loc), true
	}
	if t.StartUnix != 0 {
		return time.Unix(t.StartUnix, 0).In(loc), true
	}
	if ts, ok := ParseTime(t.StartDate); ok {
		return ts.In(loc), true
	}
	return time.Time{}, false
}

func matchesSearch(t Task, query string) bool {
	if strings.Contains(strings.ToLower(t.Title), query) ||
		strings.Contains(strings.ToLower(t.Content), query) ||
		strings.Contains(strings.ToLower(t.ProjectName), query) {
		return true
	}
	for _, tag := range t.Tags {
		if strings.Contains(strings.ToLower(tag), query) {
			return true
		}
	}
	return false
}
