package backup

import (
	"fmt"
	"strings"
	"time"
)

const backupTimezone = "Asia/Shanghai"

// Loc 返回 LocalHub 备份计划使用的固定时区。容器 TZ 默认也是 Asia/Shanghai。
func Loc() *time.Location {
	loc, err := time.LoadLocation(backupTimezone)
	if err != nil {
		return time.FixedZone("CST", 8*60*60)
	}
	return loc
}

func parseScheduleTime(s string) (hour, minute int, err error) {
	if !timePattern.MatchString(strings.TrimSpace(s)) {
		return 0, 0, fmt.Errorf("计划时间必须是 HH:MM")
	}
	parts := strings.Split(strings.TrimSpace(s), ":")
	_, err = fmt.Sscanf(parts[0], "%d", &hour)
	if err != nil {
		return 0, 0, err
	}
	_, err = fmt.Sscanf(parts[1], "%d", &minute)
	return hour, minute, err
}

func dayAt(day time.Time, hour, minute int) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), hour, minute, 0, 0, day.Location())
}

func lastAuto(settings Settings) time.Time {
	return parseTS(settings.LastAutoAt)
}

// due 判断当前时间是否应触发自动备份。last_auto_at 防止同一时间槽在重启后重复触发。
func due(settings Settings, now time.Time) bool {
	loc := Loc()
	local := now.In(loc)
	last := lastAuto(settings)
	switch settings.ScheduleMode {
	case ModeDaily:
		h, m, err := parseScheduleTime(settings.ScheduleTime)
		if err != nil {
			return false
		}
		slot := dayAt(local, h, m)
		return !local.Before(slot) && (last.IsZero() || last.Before(slot))
	case ModeWeekly:
		h, m, err := parseScheduleTime(settings.ScheduleTime)
		if err != nil {
			return false
		}
		target := time.Weekday(settings.ScheduleWeekday % 7) // 1=Monday..7=Sunday; Sunday=0
		delta := (int(local.Weekday()) - int(target) + 7) % 7
		slot := dayAt(local.AddDate(0, 0, -delta), h, m)
		return !local.Before(slot) && (last.IsZero() || last.Before(slot))
	case ModeInterval:
		if settings.IntervalMinutes <= 0 {
			return false
		}
		if last.IsZero() {
			return true
		}
		return now.Sub(last) >= time.Duration(settings.IntervalMinutes)*time.Minute
	default:
		return false
	}
}

// NextRun 返回下一次计划时间，用于界面展示。manual 返回零值。
func NextRun(settings Settings, now time.Time) time.Time {
	loc := Loc()
	local := now.In(loc)
	switch settings.ScheduleMode {
	case ModeDaily:
		h, m, err := parseScheduleTime(settings.ScheduleTime)
		if err != nil {
			return time.Time{}
		}
		next := dayAt(local, h, m)
		if !next.After(local) {
			next = next.AddDate(0, 0, 1)
		}
		return next
	case ModeWeekly:
		h, m, err := parseScheduleTime(settings.ScheduleTime)
		if err != nil {
			return time.Time{}
		}
		target := time.Weekday(settings.ScheduleWeekday % 7)
		delta := (int(target) - int(local.Weekday()) + 7) % 7
		next := dayAt(local.AddDate(0, 0, delta), h, m)
		if !next.After(local) {
			next = next.AddDate(0, 0, 7)
		}
		return next
	case ModeInterval:
		if settings.IntervalMinutes <= 0 {
			return time.Time{}
		}
		last := lastAuto(settings)
		if last.IsZero() {
			return local.Add(time.Duration(settings.IntervalMinutes) * time.Minute)
		}
		next := last.Add(time.Duration(settings.IntervalMinutes) * time.Minute)
		if next.Before(local) {
			return local
		}
		return next
	default:
		return time.Time{}
	}
}

func formatSchedule(settings Settings) string {
	switch settings.ScheduleMode {
	case ModeDaily:
		return "每日 " + settings.ScheduleTime
	case ModeWeekly:
		names := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}
		idx := settings.ScheduleWeekday % 7
		return names[idx] + " " + settings.ScheduleTime
	case ModeInterval:
		return fmt.Sprintf("每 %d 分钟", settings.IntervalMinutes)
	default:
		return "仅手动"
	}
}
