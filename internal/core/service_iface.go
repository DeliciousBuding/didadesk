package core

import (
	"context"

	"github.com/DeliciousBuding/didadesk/internal/domain"
)

// AppService is the narrow application facade consumed by internal/ui.
// UI code must only depend on this interface (never directly on Backend or I/O).
type AppService interface {
	Snapshot() domain.Snapshot
	Settings() domain.Settings
	DataDir() string
	SaveSettings(ctx context.Context, next domain.Settings) error
	SaveSplitWidth(ctx context.Context, width float32) error
	ClearCache(ctx context.Context) error
	Refresh(ctx context.Context) (domain.Snapshot, error)
	CheckHealth(ctx context.Context) (domain.BackendHealth, error)
	CreateTask(ctx context.Context, req domain.CreateTaskRequest) (domain.Task, error)
	UpdateTask(ctx context.Context, req domain.UpdateTaskRequest) error
	RescheduleTask(ctx context.Context, req domain.RescheduleRequest) (domain.RescheduleResult, error)
	CompleteTask(ctx context.Context, taskID, projectID string) error
	DeleteTask(ctx context.Context, taskID, projectID string) error
	MoveTask(ctx context.Context, taskID, fromProjectID, toProjectID string) error
}
