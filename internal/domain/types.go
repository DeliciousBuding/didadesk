package domain

import (
	"fmt"
	"strings"
	"time"
)

// Priority matches Dida365 / TickTick priority levels.
const (
	PriorityNone   = 0
	PriorityLow    = 1
	PriorityMedium = 3
	PriorityHigh   = 5
)

// TaskStatus matches Dida365 task status codes.
const (
	StatusActive    = 0
	StatusCompleted = 2
)

// NavView identifies built-in smart views in the left sidebar.
type NavView string

const (
	ViewToday    NavView = "today"
	ViewInbox    NavView = "inbox"
	ViewUpcoming NavView = "upcoming"
	ViewAll      NavView = "all"
	ViewProject  NavView = "project"
)

// RescheduleScope distinguishes single-cycle vs whole-series edits for recurring tasks.
type RescheduleScope string

const (
	// ScopeSingleOccurrence detaches/reschedules only the targeted cycle (fail-closed).
	ScopeSingleOccurrence RescheduleScope = "single_occurrence"
	// ScopeWholeSeries updates the recurring task definition itself.
	ScopeWholeSeries RescheduleScope = "whole_series"
)

// ChecklistItem represents a lightweight subtask/checklist item inside a task.
type ChecklistItem struct {
	ID     string `json:"id,omitempty"`
	Title  string `json:"title"`
	Status int    `json:"status"`
}

// Project represents a Dida365 task list/project.
type Project struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Color  string `json:"color,omitempty"`
	Closed bool   `json:"closed,omitempty"`
	Inbox  bool   `json:"inbox,omitempty"`
}

// Task is the normalized desktop task model shared across UI, App service and Backends.
type Task struct {
	ID           string          `json:"id"`
	ProjectID    string          `json:"projectId"`
	ProjectName  string          `json:"projectName,omitempty"`
	ParentID     string          `json:"parentId,omitempty"`
	Title        string          `json:"title"`
	Content      string          `json:"content,omitempty"`
	Desc         string          `json:"desc,omitempty"`
	AllDay       bool            `json:"allDay,omitempty"`
	StartDate    string          `json:"startDate,omitempty"`
	StartUnix    int64           `json:"startUnix,omitempty"`
	DueDate      string          `json:"dueDate,omitempty"`
	DueUnix      int64           `json:"dueUnix,omitempty"`
	CreatedTime  string          `json:"createdTime,omitempty"`
	CreatedUnix  int64           `json:"createdUnix,omitempty"`
	ModifiedTime string          `json:"modifiedTime,omitempty"`
	ModifiedUnix int64           `json:"modifiedUnix,omitempty"`
	Priority     int             `json:"priority"`
	Status       int             `json:"status"`
	Deleted      int             `json:"deleted"`
	Tags         []string        `json:"tags,omitempty"`
	Items        []ChecklistItem `json:"items,omitempty"`
	Repeat       string          `json:"repeat,omitempty"`
	RepeatFrom   string          `json:"repeatFrom,omitempty"`
	RepeatFlag   string          `json:"repeatFlag,omitempty"`
	RepeatTaskID string          `json:"repeatTaskId,omitempty"`
	ExDate       []string        `json:"exDate,omitempty"`
	TimeZone     string          `json:"timeZone,omitempty"`
	IsFloating   bool            `json:"isFloating,omitempty"`
	Overdue      bool            `json:"overdue,omitempty"`
}

// IsActive returns true when the task is neither completed nor deleted.
func (t Task) IsActive() bool {
	return t.Status == StatusActive && t.Deleted == 0
}

// IsRecurring returns true when the task carries a recurring rule.
func (t Task) IsRecurring() bool {
	return strings.TrimSpace(t.RepeatFlag) != ""
}

// SingleOccurrenceCapability describes whether a recurring task can safely be
// rescheduled for a single cycle ("only this cycle") via DidaCLI's fail-closed rules.
type SingleOccurrenceCapability struct {
	Supported bool
	Reason    string
}

// EvaluateSingleOccurrenceCapability mirrors DidaCLI's fail-closed recurrence guard
// so the UI can clearly explain when single-cycle reschedule is unavailable before
// attempting a write (and the backend enforces the same rule again).
func EvaluateSingleOccurrenceCapability(t Task) SingleOccurrenceCapability {
	flag := strings.TrimSpace(t.RepeatFlag)
	if flag == "" {
		return SingleOccurrenceCapability{Supported: false, Reason: "非重复任务，无需按周期拆分"}
	}
	if strings.TrimSpace(t.RepeatFrom) == "2" {
		return SingleOccurrenceCapability{Supported: false, Reason: "按完成时间重复（repeatFrom=2）不支持仅改此周期"}
	}
	if strings.TrimSpace(t.StartDate) == "" {
		return SingleOccurrenceCapability{Supported: false, Reason: "缺少开始时间（startDate），无法精确定位当前周期"}
	}
	upper := strings.ToUpper(flag)
	if strings.HasPrefix(upper, "ERULE:") {
		return SingleOccurrenceCapability{Supported: false, Reason: "艾宾浩斯遗忘曲线规则（ERULE）不支持仅改此周期"}
	}
	if !strings.HasPrefix(upper, "RRULE:") {
		return SingleOccurrenceCapability{Supported: false, Reason: "仅支持标准 RRULE 重复规则的单周期改期"}
	}
	body := strings.TrimSpace(flag[len("RRULE:"):])
	if body == "" {
		return SingleOccurrenceCapability{Supported: false, Reason: "重复规则内容为空"}
	}
	var freq string
	hasByDay, hasByMonthDay, hasByMonth := false, false, false
	for _, tok := range strings.Split(body, ";") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		k, v, ok := strings.Cut(tok, "=")
		if !ok {
			return SingleOccurrenceCapability{Supported: false, Reason: fmt.Sprintf("重复规则语法无法识别：%s", tok)}
		}
		key := strings.ToUpper(strings.TrimSpace(k))
		val := strings.ToUpper(strings.TrimSpace(v))
		switch key {
		case "FREQ":
			switch val {
			case "DAILY", "WEEKLY", "MONTHLY", "YEARLY":
				freq = val
			default:
				return SingleOccurrenceCapability{Supported: false, Reason: fmt.Sprintf("不支持的重复频率：%s", val)}
			}
		case "INTERVAL", "COUNT", "UNTIL", "WKST":
			// supported clauses
		case "BYDAY":
			hasByDay = true
			if freq == "WEEKLY" {
				for _, part := range strings.Split(val, ",") {
					part = strings.TrimSpace(part)
					if len(part) > 2 {
						return SingleOccurrenceCapability{Supported: false, Reason: "周重复中的序数 BYDAY 不支持仅改此周期"}
					}
				}
			}
		case "BYMONTHDAY":
			hasByMonthDay = true
		case "BYMONTH":
			hasByMonth = true
		default:
			return SingleOccurrenceCapability{Supported: false, Reason: fmt.Sprintf("专有或扩展重复子句 %s 不支持仅改此周期（已安全禁用）", key)}
		}
	}
	if freq == "" {
		return SingleOccurrenceCapability{Supported: false, Reason: "重复规则缺少 FREQ 字段"}
	}
	if freq == "DAILY" && (hasByDay || hasByMonthDay || hasByMonth) {
		return SingleOccurrenceCapability{Supported: false, Reason: "含扩展修饰符的每日重复不支持仅改此周期"}
	}
	if freq == "WEEKLY" && (hasByMonthDay || hasByMonth) {
		return SingleOccurrenceCapability{Supported: false, Reason: "含扩展修饰符的每周重复不支持仅改此周期"}
	}
	if (freq == "MONTHLY" || freq == "YEARLY") && hasByDay && hasByMonthDay {
		return SingleOccurrenceCapability{Supported: false, Reason: "同时包含 BYDAY 与 BYMONTHDAY 的规则不支持仅改此周期"}
	}
	if freq == "YEARLY" && !hasByMonth && (hasByDay || hasByMonthDay) {
		return SingleOccurrenceCapability{Supported: false, Reason: "缺少 BYMONTH 的年重复规则不支持仅改此周期"}
	}
	return SingleOccurrenceCapability{Supported: true}
}

// Snapshot is an immutable point-in-time read view of workspace data for the UI.
type Snapshot struct {
	BackendMode    string        `json:"backendMode"` // "dida-cli" or "mock"
	BackendLabel   string        `json:"backendLabel"`
	InboxID        string        `json:"inboxId"`
	Checkpoint     int64         `json:"checkpoint"`
	Projects       []Project     `json:"projects"`
	Tasks          []Task        `json:"tasks"`
	SyncedAt       time.Time     `json:"syncedAt"`
	Offline        bool          `json:"offline"`
	Syncing        bool          `json:"syncing"`
	CacheDisabled  bool          `json:"cacheDisabled,omitempty"`
	SessionNoCache bool          `json:"sessionNoCache,omitempty"`
	LastError      string        `json:"lastError,omitempty"`
	Health         BackendHealth `json:"health"`
	PendingWrites  int           `json:"pendingWrites"`
}

// BackendHealth describes credential/CLI connectivity without ever exposing secret values.
type BackendHealth struct {
	Ready          bool   `json:"ready"`
	Mode           string `json:"mode"`
	Version        string `json:"version,omitempty"`
	BinaryPath     string `json:"binaryPath,omitempty"`
	CookiePresent  bool   `json:"cookiePresent"`
	OpenAPIPresent bool   `json:"openAPIPresent"`
	MCPPresent     bool   `json:"mcpPresent"`
	IdentityMatch  bool   `json:"identityMatch"`
	Message        string `json:"message"`
	Hint           string `json:"hint,omitempty"`
}

// CreateTaskRequest creates a new task.
type CreateTaskRequest struct {
	ProjectID  string
	Title      string
	Content    string
	StartDate  string
	DueDate    string
	TimeZone   string
	AllDay     *bool
	Priority   int
	Tags       []string
	RepeatFlag string
}

// UpdateTaskRequest updates fields of a normal task or the entire recurring series.
type UpdateTaskRequest struct {
	TaskID    string
	ProjectID string
	Title     *string
	Content   *string
	StartDate *string
	DueDate   *string
	TimeZone  string
	AllDay    *bool
	Priority  *int
	Tags      []string
	SetTags   bool
}

// RescheduleRequest reschedules a task, explicitly requiring Scope for recurring tasks.
type RescheduleRequest struct {
	TaskID     string
	ProjectID  string
	Scope      RescheduleScope
	Occurrence string // Required when Scope == ScopeSingleOccurrence
	NewStart   string
	NewDue     string
	TimeZone   string
	AllDay     *bool
	DryRun     bool
}

// RescheduleResult captures the outcome or dry-run preview of a reschedule operation.
type RescheduleResult struct {
	DryRun          bool            `json:"dryRun"`
	Scope           RescheduleScope `json:"scope"`
	SeriesTaskID    string          `json:"seriesTaskId"`
	ExceptionTaskID string          `json:"exceptionTaskId,omitempty"`
	SeriesAction    string          `json:"seriesAction,omitempty"`
	NextSeriesStart string          `json:"nextSeriesStart,omitempty"`
	Summary         string          `json:"summary"`
}

// Settings stores persisted non-secret desktop preferences.
type Settings struct {
	Appearance       string  `json:"appearance"` // "system", "light", "dark"
	DefaultView      string  `json:"defaultView"`
	BackendMode      string  `json:"backendMode"` // "auto", "dida-cli", "mock"
	DidaBin          string  `json:"didaBin,omitempty"`
	DidaConfigDir    string  `json:"didaConfigDir,omitempty"`
	UpcomingDays     int     `json:"upcomingDays"`
	OfflineCache     bool    `json:"offlineCache"`
	QuickCaptureKeys string  `json:"quickCaptureKeys,omitempty"`
	SplitListWidth   float32 `json:"splitListWidth,omitempty"`
}

// DefaultSettings returns conservative defaults.
func DefaultSettings() Settings {
	return Settings{
		Appearance:       "system",
		DefaultView:      string(ViewToday),
		BackendMode:      "auto",
		UpcomingDays:     7,
		OfflineCache:     true,
		QuickCaptureKeys: "Alt+Shift+Space",
	}
}

// ValidAppearance validates appearance mode.
func ValidAppearance(mode string) bool {
	return mode == "system" || mode == "light" || mode == "dark"
}

// ParseTime parses Dida365 / RFC3339 / YYYY-MM-DD timestamps.
func ParseTime(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, false
	}
	layouts := []string{
		"2006-01-02T15:04:05.000-0700",
		"2006-01-02T15:04:05-0700",
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, value); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}
