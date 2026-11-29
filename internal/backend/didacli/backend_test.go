package didacli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/domain"
)

func fixture(t *testing.T, want []string, data string) *Backend {
	t.Helper()
	calls := 0
	t.Cleanup(func() {
		if calls != 1 {
			t.Errorf("calls=%d", calls)
		}
	})
	return NewWithRunner("test-bin", func(ctx context.Context, bin string, args ...string) ([]byte, error) {
		calls++
		if !slices.Equal(args, append(slices.Clone(want), "--json")) || bin != "test-bin" {
			t.Fatalf("unexpected %s %q", bin, args)
		}
		d, ok := ctx.Deadline()
		if !ok || time.Until(d) > 30*time.Second {
			t.Fatal("missing subprocess deadline")
		}
		name := want[0]
		if name != "doctor" {
			name += " " + want[1]
		}
		return []byte(`{"ok":true,"command":"` + name + `","meta":{"checkpoint":1234567890123456789},"data":` + data + `}`), nil
	})
}

func TestSyncAndDoctor(t *testing.T) {
	b := fixture(t, []string{"sync", "all"}, `{"inboxId":"in","projects":[{"id":"p","name":"测试","closed":true}],"tasks":[{"id":"t","projectId":"p","startDate":"2026-11-01T09:00:00.000+0800","dueUnix":77,"createdTime":"2026-11-01","modifiedTime":"2026-11-02","allDay":true,"items":[{"id":"c","title":"子项","status":2}],"repeatFrom":"2","raw":{"unused":"private"}},{"id":"i","projectId":"in"}]}`)
	r, err := b.SyncAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	task := r.Tasks[0]
	if r.Checkpoint != 1234567890123456789 || len(r.Projects) != 2 || !r.Projects[1].Inbox || r.Tasks[1].ProjectName != "收件箱" || task.ProjectName != "测试" || task.StartUnix != 1793494800 || task.DueUnix != 77 || task.CreatedUnix == 0 || task.ModifiedUnix == 0 || !task.AllDay || task.Items[0].Status != 2 || task.RepeatFrom != "2" {
		t.Fatalf("%+v", r)
	}
	b = fixture(t, []string{"doctor"}, `{"auth_sources":{"cookie":true,"official_mcp":true,"openapi_oauth":true},"version":"1.2.3","identity_match":null,"identities":{"internal":"discard-me"}}`)
	h, err := b.Doctor(t.Context())
	raw, _ := json.Marshal(h)
	if err != nil || !h.Ready || !h.CookiePresent || !h.OpenAPIPresent || !h.MCPPresent || h.IdentityMatch || h.Version != "1.2.3" || strings.Contains(string(raw), "discard-me") {
		t.Fatal(h, err)
	}
}

func TestTaskArguments(t *testing.T) {
	ctx := t.Context()
	yes, no := true, false
	start, due, title, content, zone := "2026-11-01", "2026-11-02", "空 格 & 标题", "正文", "Asia/Shanghai"
	p := 3
	tags := []string{"开发", "文档"}
	r := domain.CreateTaskRequest{ProjectID: "p", Title: title, Content: content, StartDate: start, DueDate: due, TimeZone: zone, AllDay: &yes, Priority: p, Tags: tags, RepeatFlag: "RRULE:FREQ=DAILY"}
	b := fixture(t, []string{"task", "create", "--project", "p", "--title", title, "--content", content, "--start", start, "--due", due, "--timezone", zone, "--all-day", "--priority", "3", "--tags", "开发,文档", "--repeat-flag", r.RepeatFlag}, `{"taskId":"new","projectId":"p"}`)
	created, err := b.CreateTask(ctx, r)
	if err != nil || created.ID != "new" || created.Title != title || !created.AllDay || !reflect.DeepEqual(created.Tags, tags) {
		t.Fatal(created, err)
	}
	b = fixture(t, []string{"task", "update", "new", "--project", "p", "--title", title, "--content", content, "--start", start, "--due", due, "--timezone", zone, "--not-all-day", "--priority", "3", "--tags", "开发,文档"}, `{"taskId":"new"}`)
	if err = b.UpdateTask(ctx, domain.UpdateTaskRequest{TaskID: "new", ProjectID: "p", Title: &title, Content: &content, StartDate: &start, DueDate: &due, TimeZone: zone, AllDay: &no, Priority: &p, Tags: tags, SetTags: true}); err != nil {
		t.Fatal(err)
	}
	b = fixture(t, []string{"task", "complete", "new", "--project", "p"}, `{}`)
	if err = b.CompleteTask(ctx, "new", "p"); err != nil {
		t.Fatal(err)
	}
	b = fixture(t, []string{"task", "delete", "new", "--project", "p", "--yes"}, `{}`)
	if err = b.DeleteTask(ctx, "new", "p"); err != nil {
		t.Fatal(err)
	}
	b = fixture(t, []string{"task", "move", "new", "--from", "p", "--to", "q"}, `{}`)
	if err = b.MoveTask(ctx, "new", "p", "q"); err != nil {
		t.Fatal(err)
	}
}

func TestOccurrenceEnvelope(t *testing.T) {
	for _, scope := range []domain.RescheduleScope{domain.ScopeSingleOccurrence, domain.ScopeWholeSeries} {
		for _, preview := range []bool{true, false} {
			name := string(scope)
			if preview {
				name += "/preview"
			}
			t.Run(name, func(t *testing.T) {
				allDay := false
				r := domain.RescheduleRequest{TaskID: "s", ProjectID: "p", Scope: scope, Occurrence: "original", NewStart: "start", NewDue: "due", TimeZone: "UTC", AllDay: &allDay, DryRun: preview}
				args := []string{"task", "update", "s", "--project", "p"}
				body := `{"taskId":"s","exceptionTaskId":"detached","seriesAction":"advance_series_head","nextSeriesStart":"next"}`
				if scope == domain.ScopeSingleOccurrence {
					args = append(args, "--occurrence", "original")
				}
				args = append(args, "--start", "start", "--due", "due", "--timezone", "UTC", "--not-all-day")
				if preview {
					args = append(args, "--dry-run")
					body = `{"dryRun":true,"payload":` + body + `}`
				}
				b := fixture(t, args, body)
				got, err := b.RescheduleTask(t.Context(), r)
				if err != nil || got.DryRun != preview || got.Scope != scope || got.SeriesTaskID != "s" {
					t.Fatal(got, err)
				}
				if scope == domain.ScopeSingleOccurrence && (got.ExceptionTaskID != "detached" || got.NextSeriesStart != "next" || got.SeriesAction != "advance_series_head") {
					t.Fatal(got)
				}
			})
		}
	}
}

func TestFailureDoesNotRetryOrExposeDiagnostics(t *testing.T) {
	secret := strings.Repeat("x", 20)
	msg := "operation failed: Bearer " + secret + " dp_" + secret + " t=" + secret
	for _, raw := range []string{`{"ok":false,"command":"task update","error":{"message":"` + msg + `"}}`, msg, `{"ok":true,"command":"task update","data":{"result":{"id2error":{"s":"` + msg + `"}}}}`, `{"ok":true,"command":"task update","data":{}}`} {
		calls := 0
		b := NewWithRunner("stub", func(_ context.Context, _ string, a ...string) ([]byte, error) {
			calls++
			if !slices.Contains(a, "--occurrence") {
				t.Fatal("lost single occurrence scope")
			}
			if raw == msg {
				return []byte(raw), errors.New(msg)
			}
			return []byte(raw), nil
		})
		_, err := b.RescheduleTask(t.Context(), domain.RescheduleRequest{Scope: domain.ScopeSingleOccurrence, Occurrence: "now", NewDue: "later"})
		if err == nil || strings.Contains(err.Error(), secret) || calls != 1 {
			t.Fatal(err, calls)
		}
	}
	b := NewWithRunner("stub", func(context.Context, string, ...string) ([]byte, error) {
		t.Fatal("invalid input reached CLI")
		return nil, nil
	})
	for _, r := range []domain.RescheduleRequest{{Scope: domain.ScopeSingleOccurrence, Occurrence: "now"}, {Scope: domain.ScopeSingleOccurrence, NewStart: "later"}, {Scope: "", NewDue: "later"}, {Scope: domain.ScopeSingleOccurrence, Occurrence: "--json", NewDue: "later"}} {
		if _, err := b.RescheduleTask(t.Context(), r); err == nil {
			t.Fatal("accepted invalid scope/occurrence")
		}
	}
}

func TestRejectsIncompleteSync(t *testing.T) {
	for _, data := range []string{`{}`, `{"tasks":[],"projects":null}`, `{"projects":[]}`} {
		b := fixture(t, []string{"sync", "all"}, data)
		if _, err := b.SyncAll(t.Context()); err == nil {
			t.Fatal("accepted incomplete sync")
		}
	}
}

func TestSyncWithoutInboxIDAndEmptyCreateGuard(t *testing.T) {
	// Missing inboxId with ordinary named project: keeps InboxID empty and Project.Inbox false.
	b := fixture(t, []string{"sync", "all"}, `{"projects":[{"id":"proj-work","name":"工作"}],"tasks":[{"id":"t1","projectId":"proj-work","title":"工作任务"}]}`)
	r, err := b.SyncAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if r.InboxID != "" || len(r.Projects) != 1 || r.Projects[0].Inbox || r.Tasks[0].ProjectName != "工作" {
		t.Fatalf("unexpected sync result without inboxId: %+v", r)
	}

	// Missing inboxId but explicit inbox:true on project -> reliably recovered.
	b2 := fixture(t, []string{"sync", "all"}, `{"projects":[{"id":"in-flagged","name":"收件箱","inbox":true},{"id":"proj-work","name":"工作"}],"tasks":[{"id":"t2","projectId":"in-flagged","title":"收件箱任务"}]}`)
	r2, err := b2.SyncAll(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if r2.InboxID != "in-flagged" || !r2.Projects[0].Inbox || r2.Projects[1].Inbox {
		t.Fatalf("expected flagged inbox recovered, got %+v", r2)
	}

	// CreateTask with empty ProjectID fails closed before spawning CLI.
	noCalls := NewWithRunner("stub", func(context.Context, string, ...string) ([]byte, error) {
		t.Fatal("CreateTask with empty ProjectID should not invoke CLI")
		return nil, nil
	})
	if _, err := noCalls.CreateTask(t.Context(), domain.CreateTaskRequest{ProjectID: "", Title: "blocked"}); err == nil {
		t.Fatal("expected CreateTask with empty ProjectID to fail closed")
	}
}

func TestExecutableSelection(t *testing.T) {
	t.Setenv("DIDA_BIN", "env-bin")
	if New("").bin != "env-bin" || New("override").bin != "override" {
		t.Fatal("incorrect executable precedence")
	}
	t.Setenv("DIDA_BIN", "")
	if New("").bin != "dida" {
		t.Fatal("missing PATH fallback")
	}
}

func TestChildProcessEnvironment(t *testing.T) {
	secretKeys := []string{"AWS_SECRET_ACCESS_KEY", "RANDOM_SECRET_TOKEN", "DIDA365_TOKEN", "DIDA365_OPENAPI_TOKEN", "GITHUB_TOKEN", "OPENAI_API_KEY", "ANTHROPIC_API_KEY"}
	if slices.Contains(os.Args, "--inspect-child-env") {
		for _, key := range secretKeys {
			if _, ok := os.LookupEnv(key); ok {
				t.Fatalf("unexpected environment key %s", key)
			}
		}
		if os.Getenv("DIDA_CONFIG_DIR") != os.Args[len(os.Args)-1] || os.Getenv("TZ") != "UTC" {
			t.Fatal("incorrect config directory or missing allowed environment variable")
		}
		return
	}
	for _, key := range secretKeys {
		t.Setenv(key, "synthetic")
	}
	t.Setenv("TZ", "UTC")
	inherited, override := t.TempDir(), t.TempDir()
	t.Setenv("DIDA_CONFIG_DIR", inherited)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for config, want := range map[string]string{"": inherited, override: override} {
		b := NewWithOptions(exe, config)
		if raw, err := b.run(t.Context(), b.bin, "-test.run=^TestChildProcessEnvironment$", "--", "--inspect-child-env", want); err != nil {
			t.Fatalf("child environment: %s, %v", raw, err)
		}
	}
}

func TestMissingBinaryDoctorGuidance(t *testing.T) {
	h, err := New(filepath.Join(t.TempDir(), "missing-dida")).Doctor(t.Context())
	if err == nil || h.Ready || !strings.Contains(h.Message, "--dida-bin") || !strings.Contains(h.Message, "npm i -g @delicious233/dida-cli") {
		t.Fatal(h, err)
	}
}
