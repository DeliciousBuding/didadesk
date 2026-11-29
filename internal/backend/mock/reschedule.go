package mock

import (
	"context"
	"errors"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/domain"
)

// A timed task keeps its duration. All-day spans count civil dates across DST.
type taskSpan struct {
	duration time.Duration
	days     int
	hasDue   bool
}

func spanOf(start, due time.Time) taskSpan {
	if start.IsZero() || due.IsZero() {
		return taskSpan{}
	}
	midnight := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	return taskSpan{due.Sub(start), int(midnight(due).Sub(midnight(start)) / (24 * time.Hour)), true}
}

func (s taskSpan) shift(t time.Time, direction int, allDay bool) time.Time {
	if allDay {
		return time.Date(t.Year(), t.Month(), t.Day()+direction*s.days, 0, 0, 0, 0, t.Location())
	}
	return t.Add(time.Duration(direction) * s.duration)
}

func (b *Backend) RescheduleTask(ctx context.Context, r domain.RescheduleRequest) (domain.RescheduleResult, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var empty domain.RescheduleResult
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	i, err := b.find(r.TaskID, r.ProjectID)
	if err != nil {
		return empty, err
	}
	series := clone(b.tasks[i])
	if r.NewStart == "" && r.NewDue == "" {
		return empty, errors.New("请提供新的开始或截止时间")
	}
	res := domain.RescheduleResult{Scope: r.Scope, SeriesTaskID: series.ID, DryRun: r.DryRun}
	target := clone(series)
	if r.TimeZone != "" {
		target.TimeZone = r.TimeZone
	}
	if r.AllDay != nil {
		target.AllDay = *r.AllDay
	}
	targetLoc, err := location(target.TimeZone)
	if err != nil {
		return empty, err
	}
	start, err := localTime(r.NewStart, targetLoc)
	if err != nil {
		return empty, err
	}
	due, err := localTime(r.NewDue, targetLoc)
	if err != nil {
		return empty, err
	}
	switch r.Scope {
	case domain.ScopeWholeSeries:
		if !start.IsZero() {
			target.StartDate = wire(start)
		}
		if !due.IsZero() {
			target.DueDate = wire(due)
		}
		if err = b.normalize(&target); err != nil {
			return empty, err
		}
		res.Summary = "整组改期"
		if !r.DryRun {
			b.tasks[i] = target
			b.revision++
		}
		return res, nil
	case domain.ScopeSingleOccurrence:
		if cap := domain.EvaluateSingleOccurrenceCapability(series); !cap.Supported {
			return empty, errors.New(domain.RedactSecrets(cap.Reason))
		}
	default:
		return empty, errors.New("未知的改期范围")
	}
	loc, err := location(series.TimeZone)
	if err != nil {
		return empty, err
	}
	base, err := localTime(series.StartDate, loc)
	if err != nil {
		return empty, err
	}
	originalDue, err := localTime(series.DueDate, loc)
	if err != nil {
		return empty, err
	}
	occ, err := localTime(r.Occurrence, loc)
	if err != nil || occ.IsZero() {
		return empty, errors.New("请选择有效的目标周期")
	}
	rule, err := ParseRecurrenceRule(series.RepeatFlag)
	if err != nil {
		return empty, errors.New(domain.RedactSecrets(err.Error()))
	}
	match, err := rule.LocateOccurrence(base, series.ExDate, occ, loc, series.AllDay)
	if err != nil {
		return empty, errors.New(domain.RedactSecrets(err.Error()))
	}
	span := spanOf(base, originalDue)
	if start.IsZero() {
		start = span.shift(due, -1, target.AllDay)
	} else if due.IsZero() && span.hasDue {
		due = span.shift(start, 1, target.AllDay)
	}
	target.StartDate = wire(start)
	target.DueDate = ""
	if !due.IsZero() {
		target.DueDate = wire(due)
	}
	target.ID = b.nextID()
	target.RepeatTaskID = series.ID
	target.RepeatFlag, target.Repeat, target.RepeatFrom = "", "", ""
	target.ExDate = nil
	target.CreatedTime = wire(b.now)
	target.CreatedUnix = b.now.Unix()
	if err = b.normalize(&target); err != nil {
		return empty, err
	}
	res.ExceptionTaskID = target.ID
	res.Summary = "仅改此周期"
	series.RepeatFlag = rule.DecrementCount()
	if match.IsCurrentSeries {
		next := match.NextSeriesStart.In(loc)
		res.SeriesAction = "advance_series_head"
		res.NextSeriesStart = wire(next)
		series.StartDate = res.NextSeriesStart
		if span.hasDue {
			series.DueDate = wire(span.shift(next, 1, series.AllDay))
		}
	} else {
		res.SeriesAction = "append_exdate"
		series.ExDate = append(series.ExDate, match.ExDateKey)
	}
	if err = b.normalize(&series); err != nil {
		return empty, err
	}
	if !r.DryRun {
		b.tasks[i] = series
		b.tasks = append(b.tasks, target)
		b.revision++
		b.sequence++
	}
	return res, nil
}
