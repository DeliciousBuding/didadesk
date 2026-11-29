// Package didacli adapts DidaCLI's stable JSON envelopes to the desktop model.
package didacli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/domain"
)

type Runner func(context.Context, string, ...string) ([]byte, error)
type Backend struct {
	bin string
	run Runner
}

var _ domain.Backend = (*Backend)(nil)

func New(bin string) *Backend { return NewWithRunner(bin, runCommand) }

func NewWithRunner(bin string, runner Runner) *Backend {
	if bin == "" {
		bin = os.Getenv("DIDA_BIN")
	}
	if bin == "" {
		bin = "dida"
	}
	return &Backend{bin, runner}
}

func (*Backend) Mode() string { return "dida-cli" }

func (*Backend) Label() string { return "DidaCLI" }

func runCommand(ctx context.Context, bin string, args ...string) ([]byte, error) {
	path, err := exec.LookPath(bin)
	if err != nil {
		return nil, errors.New("找不到 DidaCLI 可执行文件")
	}
	cmd, err := command(ctx, path, args)
	if err != nil {
		return nil, err
	}
	cmd.WaitDelay = time.Second
	return cmd.Output()
}

type envelope struct {
	OK      *bool
	Command string
	Meta    struct{ Checkpoint *int64 }
	Data    json.RawMessage
	Error   *struct{ Message string }
}

var credentials = regexp.MustCompile(`(?i)\b(?:cookie|authorization|(?:access[_-]?)?token|bearer|dp_|t=)`)

func safe(message string) error {
	message = domain.RedactSecrets(message)
	if credentials.MatchString(message) {
		message = "DidaCLI 调用失败（敏感诊断已隐藏）"
	}
	return errors.New(message)
}

func (b *Backend) call(ctx context.Context, args []string, dst any) (envelope, error) {
	var e envelope
	name := args[0]
	if name != "doctor" {
		name += " " + args[1]
	}
	// The upstream parser consumes JSON flags globally, even in a value position.
	for _, arg := range args {
		if arg == "--json" || arg == "-j" {
			return e, safe("参数值与 DidaCLI 全局选项冲突")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	raw, runErr := b.run(ctx, b.bin, append(args, "--json")...)
	if ctx.Err() != nil {
		return e, ctx.Err()
	}
	parseErr := json.Unmarshal(raw, &e)
	if parseErr == nil && e.OK != nil && !*e.OK && e.Error != nil && e.Error.Message != "" {
		return e, safe(e.Error.Message)
	}
	if runErr != nil {
		return e, safe(runErr.Error())
	}
	if parseErr != nil || e.OK == nil || !*e.OK || e.Command != name || e.Error != nil {
		return e, safe("DidaCLI 返回无效的 JSON 信封")
	}
	if len(e.Data) == 0 || e.Data[0] != '{' {
		return e, safe("DidaCLI 缺少结果对象")
	}
	if dst != nil && json.Unmarshal(e.Data, dst) != nil {
		return e, safe("DidaCLI 结果字段格式无效")
	}
	return e, nil
}

func (b *Backend) Doctor(ctx context.Context) (domain.BackendHealth, error) {
	var d struct {
		Version string
		Auth    struct {
			Cookie bool
			MCP    bool `json:"official_mcp"`
			OAuth  bool `json:"openapi_oauth"`
		} `json:"auth_sources"`
		Match *bool `json:"identity_match"`
	}
	h := domain.BackendHealth{Mode: b.Mode()}
	_, err := b.call(ctx, []string{"doctor"}, &d)
	if err != nil {
		h.Message = err.Error()
		return h, err
	}
	h.Version = domain.RedactSecrets(d.Version)
	h.CookiePresent = d.Auth.Cookie
	h.MCPPresent = d.Auth.MCP
	h.OpenAPIPresent = d.Auth.OAuth
	h.IdentityMatch = d.Match != nil && *d.Match
	h.Ready = d.Auth.Cookie
	if h.Ready {
		h.Message = "已配置 DidaCLI 同步凭据"
	} else {
		h.Message = "尚未配置 DidaCLI 同步凭据"
	}
	return h, nil
}

func (b *Backend) SyncAll(ctx context.Context) (domain.SyncResult, error) {
	var r domain.SyncResult
	e, err := b.call(ctx, []string{"sync", "all"}, &r)
	if err != nil {
		return domain.SyncResult{}, err
	}
	if e.Meta.Checkpoint == nil || r.Tasks == nil || r.Projects == nil {
		return domain.SyncResult{}, safe("DidaCLI 同步结果缺少项目、任务或 checkpoint")
	}
	r.Checkpoint = *e.Meta.Checkpoint
	r.SyncedAt = time.Now()
	names := make(map[string]string, len(r.Projects))
	for i, p := range r.Projects {
		names[p.ID] = p.Name
		r.Projects[i].Inbox = p.ID != "" && p.ID == r.InboxID
	}
	if _, ok := names[r.InboxID]; !ok && r.InboxID != "" {
		names[r.InboxID] = "收件箱"
		r.Projects = append(r.Projects, domain.Project{ID: r.InboxID, Name: "收件箱", Inbox: true})
	}
	for i := range r.Tasks {
		t := &r.Tasks[i]
		if t.ProjectName == "" {
			t.ProjectName = names[t.ProjectID]
		}
		fillUnix(t.StartDate, &t.StartUnix)
		fillUnix(t.DueDate, &t.DueUnix)
		fillUnix(t.CreatedTime, &t.CreatedUnix)
		fillUnix(t.ModifiedTime, &t.ModifiedUnix)
	}
	return r, nil
}

func fillUnix(value string, unix *int64) {
	if *unix == 0 {
		if ts, ok := domain.ParseTime(value); ok {
			*unix = ts.Unix()
		}
	}
}
