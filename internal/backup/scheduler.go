package backup

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// Scheduler 每 30 秒检查一次计划。真实触发时间由 Asia/Shanghai 的本地日期/时间计算。
type Scheduler struct {
	Manager *Manager
	Log     *slog.Logger
}

func NewScheduler(m *Manager, log *slog.Logger) *Scheduler {
	if log == nil {
		log = slog.Default()
	}
	return &Scheduler{Manager: m, Log: log}
}

func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		s.tick(ctx, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// tick 是调度器单次检查，测试可直接调用，不必等待 30 秒。
func (s *Scheduler) tick(ctx context.Context, now time.Time) {
	if s.Manager == nil {
		return
	}
	settings, err := s.Manager.Settings(ctx)
	if err != nil {
		s.Log.Warn("读取备份计划失败", slog.String("error", err.Error()))
		return
	}
	if !due(settings, now) {
		return
	}
	trigger := Trigger(settings.ScheduleMode)
	if settings.ScheduleMode == ModeManual {
		return
	}
	run, err := s.Manager.Start(ctx, trigger)
	if err != nil {
		if errors.Is(err, ErrBusy) {
			s.Log.Debug("已有备份执行中，跳过自动触发")
			return
		}
		s.Log.Warn("自动备份启动失败", slog.String("error", err.Error()))
		return
	}
	s.Log.Info("自动备份已触发", slog.String("id", run.ID), slog.String("trigger", string(trigger)))
}
