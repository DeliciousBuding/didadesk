package domain

import (
	"strings"
	"testing"
	"time"
)

func TestEvaluateSingleOccurrenceCapability(t *testing.T) {
	base := Task{
		ID:        "t1",
		ProjectID: "p1",
		Title:     "Weekly Sync",
		StartDate: "2026-11-30T10:00:00.000+0000",
	}

	cases := []struct {
		name      string
		mutate    func(*Task)
		supported bool
		reasonSub string
	}{
		{
			name:      "non-recurring",
			mutate:    func(tk *Task) { tk.RepeatFlag = "" },
			supported: false,
			reasonSub: "非重复任务",
		},
		{
			name:      "daily standard",
			mutate:    func(tk *Task) { tk.RepeatFlag = "RRULE:FREQ=DAILY;INTERVAL=1;COUNT=10" },
			supported: true,
		},
		{
			name:      "weekly byday",
			mutate:    func(tk *Task) { tk.RepeatFlag = "RRULE:FREQ=WEEKLY;INTERVAL=1;BYDAY=MO,WE" },
			supported: true,
		},
		{
			name:      "monthly bymonthday",
			mutate:    func(tk *Task) { tk.RepeatFlag = "RRULE:FREQ=MONTHLY;INTERVAL=1;BYMONTHDAY=15" },
			supported: true,
		},
		{
			name:      "yearly with bymonth",
			mutate:    func(tk *Task) { tk.RepeatFlag = "RRULE:FREQ=YEARLY;INTERVAL=1;BYMONTH=11;BYMONTHDAY=29" },
			supported: true,
		},
		{
			name:      "repeatFrom completion date rejected",
			mutate:    func(tk *Task) { tk.RepeatFlag = "RRULE:FREQ=MONTHLY;INTERVAL=3"; tk.RepeatFrom = "2" },
			supported: false,
			reasonSub: "repeatFrom=2",
		},
		{
			name:      "missing startDate rejected",
			mutate:    func(tk *Task) { tk.RepeatFlag = "RRULE:FREQ=DAILY;INTERVAL=1"; tk.StartDate = "" },
			supported: false,
			reasonSub: "startDate",
		},
		{
			name:      "ERULE forgetting curve rejected",
			mutate:    func(tk *Task) { tk.RepeatFlag = "ERULE:NAME=EBBINGHAUS;INTERVAL=1" },
			supported: false,
			reasonSub: "ERULE",
		},
		{
			name:      "proprietary TT_SKIP clause rejected",
			mutate:    func(tk *Task) { tk.RepeatFlag = "RRULE:FREQ=DAILY;INTERVAL=1;TT_SKIP=WEEKEND" },
			supported: false,
			reasonSub: "TT_SKIP",
		},
		{
			name:      "weekly ordinal BYDAY rejected",
			mutate:    func(tk *Task) { tk.RepeatFlag = "RRULE:FREQ=WEEKLY;INTERVAL=1;BYDAY=2MO" },
			supported: false,
			reasonSub: "序数",
		},
		{
			name:      "monthly combined BYDAY and BYMONTHDAY rejected",
			mutate:    func(tk *Task) { tk.RepeatFlag = "RRULE:FREQ=MONTHLY;BYDAY=MO;BYMONTHDAY=1" },
			supported: false,
			reasonSub: "BYDAY",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tk := base
			tc.mutate(&tk)
			got := EvaluateSingleOccurrenceCapability(tk)
			if got.Supported != tc.supported {
				t.Fatalf("Supported=%v want %v (reason=%q)", got.Supported, tc.supported, got.Reason)
			}
			if !tc.supported && tc.reasonSub != "" && !strings.Contains(got.Reason, tc.reasonSub) {
				t.Fatalf("Reason=%q missing %q", got.Reason, tc.reasonSub)
			}
		})
	}
}

func TestFilterAndCounts(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 11, 29, 10, 0, 0, 0, loc)
	tasks := []Task{
		{ID: "overdue", ProjectID: "dev", Title: "Overdue bug", DueUnix: now.Add(-24 * time.Hour).Unix(), Priority: PriorityHigh},
		{ID: "today", ProjectID: "dev", Title: "Today task", DueUnix: now.Add(4 * time.Hour).Unix(), Priority: PriorityMedium},
		{ID: "upcoming", ProjectID: "life", Title: "In 3 days", DueUnix: now.Add(72 * time.Hour).Unix(), Priority: PriorityLow},
		{ID: "later", ProjectID: "life", Title: "In 20 days", DueUnix: now.Add(20 * 24 * time.Hour).Unix()},
		{ID: "inbox-note", ProjectID: "inbox", Title: "Quick capture", Tags: []string{"idea"}},
		{ID: "completed", ProjectID: "dev", Title: "Done", Status: StatusCompleted, DueUnix: now.Unix()},
		{ID: "deleted", ProjectID: "dev", Title: "Deleted", Deleted: 1, DueUnix: now.Unix()},
	}

	today, inbox, upcoming, all, perProj := ViewCounts(tasks, "inbox", 7, now)
	if today != 2 || inbox != 1 || upcoming != 3 || all != 5 {
		t.Fatalf("counts got today=%d inbox=%d upcoming=%d all=%d", today, inbox, upcoming, all)
	}
	if perProj["dev"] != 2 || perProj["life"] != 2 || perProj["inbox"] != 1 {
		t.Fatalf("perProj=%v", perProj)
	}

	gotToday := FilterTasks(tasks, FilterQuery{View: ViewToday, InboxID: "inbox", Now: now})
	if len(gotToday) != 2 || gotToday[0].ID != "overdue" || gotToday[1].ID != "today" {
		t.Fatalf("unexpected today tasks: %+v", gotToday)
	}

	gotSearch := FilterTasks(tasks, FilterQuery{View: ViewAll, Search: "IDEA", Now: now})
	if len(gotSearch) != 1 || gotSearch[0].ID != "inbox-note" {
		t.Fatalf("unexpected search result: %+v", gotSearch)
	}
}

func TestRedactSecrets(t *testing.T) {
	bearerVal := "secret_" + "token_1234567890"
	cookieVal := "abcdef" + "1234567890"
	mcpVal := "dp_" + "live_abcdef123456"
	raw := "auth failed: Bearer " + bearerVal + " cookie t=" + cookieVal + " token " + mcpVal
	redacted := RedactSecrets(raw)
	for _, leak := range []string{bearerVal, cookieVal, mcpVal} {
		if strings.Contains(redacted, leak) {
			t.Fatalf("secret leaked in %q", redacted)
		}
	}
	if !strings.Contains(redacted, "[REDACTED]") {
		t.Fatalf("expected redaction marker in %q", redacted)
	}
}
