package mock

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/domain"
)

var fixed = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

func syncView(t *testing.T, b *Backend) domain.SyncResult {
	t.Helper()
	s, err := b.SyncAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func getTask(t *testing.T, s domain.SyncResult, id string) domain.Task {
	t.Helper()
	for _, v := range s.Tasks {
		if v.ID == id {
			return v
		}
	}
	t.Fatal("missing task", id)
	return domain.Task{}
}

func TestSeedViewsAndOwnership(t *testing.T) {
	b := New(fixed)
	s := syncView(t, b)
	if !reflect.DeepEqual(s, syncView(t, New(fixed))) || len(s.Tasks) != 12 || len(s.Projects) != 4 {
		t.Fatal("unexpected demo data")
	}
	today, inbox, upcoming, all, projects := domain.ViewCounts(s.Tasks, s.InboxID, 7, fixed)
	if today < 3 || inbox < 1 || upcoming <= today || all != 12 || len(projects) != 4 {
		t.Fatal(today, inbox, upcoming, all, projects)
	}
	for _, task := range s.Tasks {
		if len(task.Items) > 0 {
			task.Items[0].Title = "modified"
		}
		if len(task.Tags) > 0 {
			task.Tags[0] = "modified"
		}
	}
	if reflect.DeepEqual(s, syncView(t, b)) {
		t.Fatal("returned shared slices")
	}
}

func TestOccurrenceTransitions(t *testing.T) {
	for _, id := range []string{"mock-daily", "mock-weekly"} {
		for _, head := range []bool{true, false} {
			b := New(fixed)
			before := syncView(t, b)
			series := getTask(t, before, id)
			base, _ := domain.ParseTime(series.StartDate)
			step := 1
			if id == "mock-weekly" {
				step = 7
			}
			occ := base
			if !head {
				occ = occ.AddDate(0, 0, step)
			}
			r := domain.RescheduleRequest{TaskID: id, ProjectID: series.ProjectID, Scope: domain.ScopeSingleOccurrence, Occurrence: wire(occ), NewStart: wire(occ.Add(3 * time.Hour)), DryRun: true}
			preview, err := b.RescheduleTask(t.Context(), r)
			if err != nil || !preview.DryRun || !reflect.DeepEqual(before, syncView(t, b)) {
				t.Fatal(preview, err)
			}
			r.DryRun = false
			out, err := b.RescheduleTask(t.Context(), r)
			if err != nil || out.ExceptionTaskID != preview.ExceptionTaskID {
				t.Fatal(out, err)
			}
			after := syncView(t, b)
			exception := getTask(t, after, out.ExceptionTaskID)
			changed := getTask(t, after, id)
			if after.Checkpoint != before.Checkpoint+1 || len(after.Tasks) != len(before.Tasks)+1 || exception.RepeatTaskID != id || exception.IsRecurring() || exception.StartDate != r.NewStart || exception.DueUnix-exception.StartUnix != series.DueUnix-series.StartUnix {
				t.Fatal(after)
			}
			if id == "mock-daily" && changed.RepeatFlag != "RRULE:FREQ=DAILY;INTERVAL=1;COUNT=13" {
				t.Fatal(changed.RepeatFlag)
			}
			if head {
				if out.SeriesAction != "advance_series_head" || changed.StartUnix != base.AddDate(0, 0, step).Unix() || changed.StartDate != out.NextSeriesStart || changed.DueUnix-changed.StartUnix != series.DueUnix-series.StartUnix {
					t.Fatal(changed, out)
				}
			} else if out.SeriesAction != "append_exdate" || !reflect.DeepEqual(changed.ExDate, []string{occ.Format("20060102")}) || series.StartDate != changed.StartDate {
				t.Fatal(changed, out)
			}
			if _, err = b.RescheduleTask(t.Context(), r); err == nil || !reflect.DeepEqual(after, syncView(t, b)) {
				t.Fatal("duplicate detach succeeded")
			}
		}
	}
}

func TestUnsupportedAndInvalidOccurrenceRollback(t *testing.T) {
	b := New(fixed)
	extra, err := b.CreateTask(t.Context(), domain.CreateTaskRequest{ProjectID: "proj-life", Title: "缺日期", RepeatFlag: "RRULE:FREQ=DAILY"})
	if err != nil {
		t.Fatal(err)
	}
	before := syncView(t, b)
	for _, id := range []string{"mock-vocab", "mock-filter", "mock-market", extra.ID, "mock-weekly"} {
		series := getTask(t, before, id)
		for _, preview := range []bool{true, false} {
			_, err := b.RescheduleTask(t.Context(), domain.RescheduleRequest{Scope: domain.ScopeSingleOccurrence, TaskID: id, ProjectID: series.ProjectID, Occurrence: wire(fixed.AddDate(0, 0, 3)), NewDue: wire(fixed), DryRun: preview})
			if err == nil || !reflect.DeepEqual(before, syncView(t, b)) {
				t.Fatal(id, err)
			}
		}
	}
}

func TestEditMoveCompleteDelete(t *testing.T) {
	b := New(fixed)
	ctx := t.Context()
	created, err := b.CreateTask(ctx, domain.CreateTaskRequest{ProjectID: "inbox-mock", Title: "待分类"})
	if err != nil {
		t.Fatal(err)
	}
	title := "已整理"
	if err = b.UpdateTask(ctx, domain.UpdateTaskRequest{TaskID: created.ID, ProjectID: created.ProjectID, Title: &title, SetTags: true, Tags: []string{"合成"}}); err != nil {
		t.Fatal(err)
	}
	if err = b.MoveTask(ctx, created.ID, created.ProjectID, "proj-life"); err != nil {
		t.Fatal(err)
	}
	task := getTask(t, syncView(t, b), created.ID)
	if task.ProjectName != "个人生活" || task.Title != title || len(task.Tags) != 1 {
		t.Fatal(task)
	}
	before := syncView(t, b)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err = b.DeleteTask(cancelled, created.ID, "proj-life"); err == nil || !reflect.DeepEqual(before, syncView(t, b)) {
		t.Fatal("cancelled delete committed")
	}
	if err = b.CompleteTask(ctx, created.ID, "proj-life"); err != nil {
		t.Fatal(err)
	}
	if err = b.DeleteTask(ctx, "mock-idea", "inbox-mock"); err != nil {
		t.Fatal(err)
	}
	s := syncView(t, b)
	if getTask(t, s, created.ID).IsActive() || getTask(t, s, "mock-idea").Deleted == 0 {
		t.Fatal("terminal states absent")
	}
}
