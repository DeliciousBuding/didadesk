// Package didacli adapts DidaCLI's stable JSON envelopes to the desktop model.
package didacli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/DeliciousBuding/didadesk/internal/domain"
)

type Runner func(context.Context, string, ...string) ([]byte, error)
type Backend struct {
	bin       string
	configDir string
	run       Runner
}

var _ domain.Backend = (*Backend)(nil)

func New(bin string) *Backend { return NewWithOptions(bin, "") }

func NewWithOptions(bin, configDir string) *Backend {
	b := NewWithRunner(bin, func(ctx context.Context, bin string, args ...string) ([]byte, error) {
		return runCommand(ctx, bin, configDir, args...)
	})
	b.configDir = strings.TrimSpace(configDir)
	return b
}

func NewWithRunner(bin string, runner Runner) *Backend {
	if bin == "" {
		bin = os.Getenv("DIDA_BIN")
	}
	if bin == "" {
		bin = "dida"
	}
	return &Backend{bin: bin, run: runner}
}

func (*Backend) Mode() string { return "dida-cli" }

func (*Backend) Label() string { return "DidaCLI" }

// CacheKey partitions local offline cache by effective DIDA_CONFIG_DIR so
// switching --dida-config-dir never loads another account's cached tasks.
func (b *Backend) CacheKey() string {
	dir := strings.TrimSpace(b.configDir)
	if dir == "" {
		dir = strings.TrimSpace(os.Getenv("DIDA_CONFIG_DIR"))
	}
	if dir == "" {
		return b.Mode()
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	dir = filepath.Clean(dir)
	if runtime.GOOS == "windows" {
		dir = strings.ToLower(dir)
	}
	sum := sha256.Sum256([]byte(dir))
	return b.Mode() + ":" + hex.EncodeToString(sum[:8])
}

func childEnv(configDir string) []string {
	keys := []string{"PATH", "HOME", "TZ", "NO_PROXY", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "SSL_CERT_FILE", "SSL_CERT_DIR"}
	if runtime.GOOS == "windows" {
		keys = append(keys, "PATHEXT", "SystemRoot", "WINDIR", "ComSpec", "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "APPDATA", "LOCALAPPDATA", "TEMP", "TMP")
	} else {
		keys = append(keys, "USER", "LOGNAME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME", "TMPDIR", "LANG", "LC_ALL")
	}
	env := make([]string, 0, len(keys)+1) // An empty but non-nil Env also prevents inheritance.
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	if configDir == "" {
		configDir = os.Getenv("DIDA_CONFIG_DIR")
	}
	if configDir != "" {
		env = append(env, "DIDA_CONFIG_DIR="+configDir)
	}
	return env
}

func runCommand(ctx context.Context, bin, configDir string, args ...string) ([]byte, error) {
	path, err := exec.LookPath(bin)
	if err != nil {
		return nil, errors.New("找不到 DidaCLI 可执行文件，请运行 npm i -g @delicious233/dida-cli 或使用 --dida-bin 指定路径")
	}
	cmd, err := command(ctx, path, args)
	if err != nil {
		return nil, err
	}
	cmd.WaitDelay = time.Second
	cmd.Env = childEnv(configDir)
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
