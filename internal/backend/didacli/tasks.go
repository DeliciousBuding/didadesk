package didacli

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/DeliciousBuding/didadesk/internal/domain"
)

type flags []string

func (a *flags) optional(name, value string) {
	if value != "" {
		*a = append(*a, name, value)
	}
}

func (a *flags) dates(start, due, zone string, allDay *bool) {
	a.optional("--start", start)
	a.optional("--due", due)
	a.optional("--timezone", zone)
	if allDay != nil {
		if *allDay {
			*a = append(*a, "--all-day")
		} else {
			*a = append(*a, "--not-all-day")
		}
	}
}

func updateArgs(id, project string) flags { return flags{"task", "update", id, "--project", project} }

type mutation struct {
	TaskID          string `json:"taskId"`
	ProjectID       string `json:"projectId"`
	DryRun          bool
	Payload         domain.RescheduleResult
	ExceptionTaskID string
	SeriesAction    string
	NextSeriesStart string
	Result          struct {
		Errors map[string]json.RawMessage `json:"id2error"`
	}
}

func (b *Backend) mutate(ctx context.Context, args []string) (mutation, error) {
	var m mutation
	_, err := b.call(ctx, args, &m)
	if err == nil && len(m.Result.Errors) > 0 {
		err = safe("DidaCLI 报告任务写入失败")
	}
	return m, err
}

func (b *Backend) CreateTask(ctx context.Context, r domain.CreateTaskRequest) (domain.Task, error) {
	if strings.TrimSpace(r.ProjectID) == "" {
		return domain.Task{}, safe("缺少目标清单 ID（未识别收件箱时请先选择具体清单或重新同步）")
	}
	a := flags{"task", "create", "--project", r.ProjectID, "--title", r.Title}
	a.optional("--content", r.Content)
	a.dates(r.StartDate, r.DueDate, r.TimeZone, r.AllDay)
	a.optional("--priority", strconv.Itoa(r.Priority))
	a.optional("--tags", strings.Join(r.Tags, ","))
	a.optional("--repeat-flag", r.RepeatFlag)
	m, err := b.mutate(ctx, a)
	if err != nil {
		return domain.Task{}, err
	}
	if m.TaskID == "" {
		return domain.Task{}, safe("DidaCLI 未返回新任务 ID")
	}
	return domain.Task{
		ID: m.TaskID, ProjectID: m.ProjectID, Title: r.Title, Content: r.Content,
		StartDate: r.StartDate, DueDate: r.DueDate, TimeZone: r.TimeZone,
		Priority: r.Priority, AllDay: r.AllDay != nil && *r.AllDay,
		Tags: slices.Clone(r.Tags), RepeatFlag: r.RepeatFlag,
	}, nil
}

func (b *Backend) UpdateTask(ctx context.Context, r domain.UpdateTaskRequest) error {
	a := updateArgs(r.TaskID, r.ProjectID)
	for _, field := range []struct {
		name  string
		value *string
	}{{"--title", r.Title}, {"--content", r.Content}, {"--start", r.StartDate}, {"--due", r.DueDate}} {
		if field.value != nil {
			if *field.value == "" {
				return safe("当前 DidaCLI 不支持清空该字段")
			}
			a.optional(field.name, *field.value)
		}
	}
	a.dates("", "", r.TimeZone, r.AllDay)
	if r.Priority != nil {
		a.optional("--priority", strconv.Itoa(*r.Priority))
	}
	if r.SetTags {
		if len(r.Tags) == 0 {
			return safe("当前 DidaCLI 不支持清空标签")
		}
		a.optional("--tags", strings.Join(r.Tags, ","))
	}
	_, err := b.mutate(ctx, a)
	return err
}

func (b *Backend) RescheduleTask(ctx context.Context, r domain.RescheduleRequest) (domain.RescheduleResult, error) {
	var result domain.RescheduleResult
	a := updateArgs(r.TaskID, r.ProjectID)
	if strings.TrimSpace(r.NewStart) == "" && strings.TrimSpace(r.NewDue) == "" {
		return result, safe("请提供新的开始或截止时间")
	}
	switch r.Scope {
	case domain.ScopeSingleOccurrence:
		if strings.TrimSpace(r.Occurrence) == "" {
			return result, safe("缺少目标周期")
		}
		a = append(a, "--occurrence", r.Occurrence)
	case domain.ScopeWholeSeries:
	default:
		return result, safe("未知的改期范围")
	}
	a.dates(r.NewStart, r.NewDue, r.TimeZone, r.AllDay)
	if r.DryRun {
		a = append(a, "--dry-run")
	}
	m, err := b.mutate(ctx, a)
	if err != nil {
		return result, err
	}
	if m.DryRun != r.DryRun {
		return result, safe("DidaCLI 改期预览状态不匹配")
	}
	result = domain.RescheduleResult{Scope: r.Scope, SeriesTaskID: r.TaskID, DryRun: r.DryRun, Summary: "整组改期"}
	if r.Scope == domain.ScopeSingleOccurrence {
		if r.DryRun {
			m.ExceptionTaskID = m.Payload.ExceptionTaskID
			m.SeriesAction = m.Payload.SeriesAction
			m.NextSeriesStart = m.Payload.NextSeriesStart
		}
		if m.ExceptionTaskID == "" || (m.SeriesAction != "advance_series_head" && m.SeriesAction != "append_exdate") {
			return domain.RescheduleResult{}, safe("DidaCLI 未返回单周期改期计划")
		}
		result.ExceptionTaskID = m.ExceptionTaskID
		result.SeriesAction = m.SeriesAction
		result.NextSeriesStart = m.NextSeriesStart
		result.Summary = "仅改此周期"
	}
	return result, nil
}

func (b *Backend) CompleteTask(ctx context.Context, id, project string) error {
	_, err := b.mutate(ctx, []string{"task", "complete", id, "--project", project})
	return err
}

func (b *Backend) DeleteTask(ctx context.Context, id, project string) error {
	_, err := b.mutate(ctx, []string{"task", "delete", id, "--project", project, "--yes"})
	return err
}

func (b *Backend) MoveTask(ctx context.Context, id, from, to string) error {
	_, err := b.mutate(ctx, []string{"task", "move", id, "--from", from, "--to", to})
	return err
}
