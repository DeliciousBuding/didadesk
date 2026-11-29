// Package mock provides an isolated in-memory demo account.
package mock

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"github.com/DeliciousBuding/didadesk/internal/domain"
)

type Backend struct {
	mu       sync.Mutex
	now      time.Time
	projects []domain.Project
	tasks    []domain.Task
	revision int64
	sequence int
}

var _ domain.Backend = (*Backend)(nil)

const zone = "Asia/Shanghai"

func New(now time.Time) *Backend {
	if now.IsZero() {
		now = time.Now()
	}
	loc, _ := time.LoadLocation(zone)
	now = now.In(loc)
	b := &Backend{now: now, revision: 1, projects: []domain.Project{
		{ID: "inbox-mock", Name: "收件箱", Inbox: true},
		{ID: "proj-dev", Name: "产品研发", Color: "#0B69D6"},
		{ID: "proj-life", Name: "个人生活", Color: "#16794B"},
		{ID: "proj-study", Name: "阅读与学习", Color: "#9A5B04"},
	}}
	b.seed()
	return b
}

func (*Backend) Mode() string { return "mock" }

func (*Backend) Label() string { return "离线演示" }

func (b *Backend) Doctor(ctx context.Context) (domain.BackendHealth, error) {
	return domain.BackendHealth{Mode: b.Mode(), Ready: true, Message: "合成演示数据"}, ctx.Err()
}

func clone(t domain.Task) domain.Task {
	t.Tags = slices.Clone(t.Tags)
	t.Items = slices.Clone(t.Items)
	t.ExDate = slices.Clone(t.ExDate)
	return t
}

func (b *Backend) SyncAll(ctx context.Context) (domain.SyncResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return domain.SyncResult{}, err
	}
	tasks := slices.Clone(b.tasks)
	for i := range tasks {
		tasks[i] = clone(tasks[i])
	}
	return domain.SyncResult{InboxID: "inbox-mock", Projects: slices.Clone(b.projects), Tasks: tasks, Checkpoint: b.revision, SyncedAt: b.now}, nil
}

func (b *Backend) project(id string) (domain.Project, error) {
	for _, p := range b.projects {
		if p.ID == id {
			return p, nil
		}
	}
	return domain.Project{}, errors.New("找不到目标项目")
}

func (b *Backend) find(id, pid string) (int, error) {
	for i, t := range b.tasks {
		if t.ID == id && t.ProjectID == pid && t.IsActive() {
			return i, nil
		}
	}
	return -1, errors.New("找不到可编辑的任务")
}

func (b *Backend) nextID() string { return fmt.Sprintf("mock-created-%d", b.sequence+1) }

func wire(t time.Time) string { return t.Format(time.RFC3339Nano) }

func localTime(raw string, loc *time.Location) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	for _, layout := range []string{"2006-01-02", "2006-01-02 15:04", "2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, raw, loc); err == nil {
			return t, nil
		}
	}
	if t, ok := domain.ParseTime(raw); ok {
		return t.In(loc), nil
	}
	return time.Time{}, errors.New("日期格式无效")
}

func location(name string) (*time.Location, error) {
	if name == "" {
		name = zone
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, errors.New("时区无效")
	}
	return loc, nil
}

func (b *Backend) normalize(t *domain.Task) error {
	loc, err := location(t.TimeZone)
	if err != nil {
		return err
	}
	start, err := localTime(t.StartDate, loc)
	if err != nil {
		return err
	}
	due, err := localTime(t.DueDate, loc)
	if err != nil {
		return err
	}
	if !start.IsZero() && !due.IsZero() && due.Before(start) {
		return errors.New("截止时间早于开始时间")
	}
	t.StartUnix, t.DueUnix = 0, 0
	if !start.IsZero() {
		t.StartDate = wire(start)
		t.StartUnix = start.Unix()
	}
	if !due.IsZero() {
		t.DueDate = wire(due)
		t.DueUnix = due.Unix()
	}
	t.Overdue = t.IsActive() && !due.IsZero() && due.Before(b.now)
	t.ModifiedTime = wire(b.now)
	t.ModifiedUnix = b.now.Unix()
	return nil
}

func (b *Backend) CreateTask(ctx context.Context, r domain.CreateTaskRequest) (domain.Task, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return domain.Task{}, err
	}
	p, err := b.project(r.ProjectID)
	if err != nil {
		return domain.Task{}, err
	}
	if strings.TrimSpace(r.Title) == "" {
		return domain.Task{}, errors.New("请输入任务标题")
	}
	t := domain.Task{
		ID: b.nextID(), ProjectID: p.ID, ProjectName: p.Name, Title: r.Title, Content: r.Content,
		StartDate: r.StartDate, DueDate: r.DueDate, TimeZone: r.TimeZone,
		AllDay: r.AllDay != nil && *r.AllDay, Priority: r.Priority,
		Tags: slices.Clone(r.Tags), RepeatFlag: r.RepeatFlag,
		CreatedTime: wire(b.now), CreatedUnix: b.now.Unix(),
	}
	if err = b.normalize(&t); err != nil {
		return domain.Task{}, err
	}
	b.tasks = append(b.tasks, t)
	b.revision++
	b.sequence++
	return clone(t), nil
}

func (b *Backend) edit(ctx context.Context, id, pid string, change func(*domain.Task) error) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	i, err := b.find(id, pid)
	if err != nil {
		return err
	}
	t := clone(b.tasks[i])
	if err = change(&t); err != nil {
		return err
	}
	if err = b.normalize(&t); err != nil {
		return err
	}
	b.tasks[i] = t
	b.revision++
	return nil
}

func (b *Backend) UpdateTask(ctx context.Context, r domain.UpdateTaskRequest) error {
	return b.edit(ctx, r.TaskID, r.ProjectID, func(t *domain.Task) error {
		if r.Title != nil {
			if strings.TrimSpace(*r.Title) == "" {
				return errors.New("请输入任务标题")
			}
			t.Title = *r.Title
		}
		if r.Content != nil {
			t.Content = *r.Content
		}
		if r.StartDate != nil {
			t.StartDate = *r.StartDate
		}
		if r.DueDate != nil {
			t.DueDate = *r.DueDate
		}
		if r.TimeZone != "" {
			t.TimeZone = r.TimeZone
		}
		if r.AllDay != nil {
			t.AllDay = *r.AllDay
		}
		if r.Priority != nil {
			t.Priority = *r.Priority
		}
		if r.SetTags {
			t.Tags = slices.Clone(r.Tags)
		}
		return nil
	})
}

func (b *Backend) CompleteTask(ctx context.Context, id, pid string) error {
	return b.edit(ctx, id, pid, func(t *domain.Task) error { t.Status = domain.StatusCompleted; return nil })
}

func (b *Backend) DeleteTask(ctx context.Context, id, pid string) error {
	return b.edit(ctx, id, pid, func(t *domain.Task) error { t.Deleted = 1; return nil })
}

func (b *Backend) MoveTask(ctx context.Context, id, from, to string) error {
	return b.edit(ctx, id, from, func(t *domain.Task) error {
		p, err := b.project(to)
		if err != nil {
			return err
		}
		t.ProjectID = p.ID
		t.ProjectName = p.Name
		return nil
	})
}
