package mock

import (
	"time"

	"github.com/DeliciousBuding/didadesk/internal/domain"
)

func (b *Backend) seed() {
	daysToMonday := (8 - int(b.now.Weekday())) % 7
	seeds := []struct {
		id, title                             string
		project, day, hour, minutes, priority int
	}{
		{"overdue", "补交上周的测试记录", 1, -1, 17, 30, 3},
		{"release", "确认桌面版发布清单", 1, 0, 11, 45, 5},
		{"market", "整理周末采购清单", 2, 0, 18, 20, 1},
		{"note", "速记：给书桌加一盏阅读灯", 0, 0, -1, 0, 0},
		{"idea", "记录一次访谈中的产品建议", 0, 0, -1, 0, 0},
		{"prototype", "走查新版搜索原型", 1, 2, 14, 60, 3},
		{"reading", "读完《设计心理学》第三章", 3, 4, 20, 45, 1},
		{"weekend", "规划周末骑行路线", 2, 6, 9, 30, 0},
		{"weekly", "每周产品同步例会", 1, daysToMonday, 10, 30, 3},
		{"daily", "每日晚间 15 分钟复盘", 3, 0, 21, 15, 1},
		{"vocab", "英语核心词艾宾浩斯复习", 3, 1, 8, 15, 1},
		{"filter", "更换净水器滤芯", 2, 5, 10, 30, 0},
	}
	for _, s := range seeds {
		p := b.projects[s.project]
		t := domain.Task{ID: "mock-" + s.id, ProjectID: p.ID, ProjectName: p.Name, Title: s.title, Priority: s.priority, TimeZone: zone, CreatedTime: wire(b.now), CreatedUnix: b.now.Unix()}
		if s.hour >= 0 {
			start := time.Date(b.now.Year(), b.now.Month(), b.now.Day()+s.day, s.hour, 0, 0, 0, b.now.Location())
			t.StartDate = wire(start)
			t.DueDate = wire(start.Add(time.Duration(s.minutes) * time.Minute))
		}
		switch s.id {
		case "weekly":
			t.RepeatFlag = "RRULE:FREQ=WEEKLY;INTERVAL=1;BYDAY=MO"
		case "daily":
			t.RepeatFlag = "RRULE:FREQ=DAILY;INTERVAL=1;COUNT=14"
		case "vocab":
			t.RepeatFlag = "ERULE:NAME=EBBINGHAUS;INTERVAL=1"
		case "filter":
			t.RepeatFlag = "RRULE:FREQ=MONTHLY;INTERVAL=3"
			t.RepeatFrom = "2"
		case "market":
			t.Items = []domain.ChecklistItem{{ID: "produce", Title: "确认新鲜蔬果", Status: 2}, {ID: "coffee", Title: "补充咖啡豆"}, {ID: "paper", Title: "补充厨房用纸"}}
		case "release":
			t.Content = "核对安装包、更新日志和回归结果。"
			t.Tags = []string{"发布", "桌面端"}
		}
		_ = b.normalize(&t)
		b.tasks = append(b.tasks, t)
	}
}
