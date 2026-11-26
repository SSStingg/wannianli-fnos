package main

import (
	"fmt"
	"time"
)

// 全部按北京时间（UTC+8）墙钟时间处理，与 Cloudflare Worker 版一致：
// nowBj() 返回的 time 其字段即北京时间墙钟字段，之后一律直接读
// Year/Month/Day/Hour/Minute，并用 UTC 做日期算术。
func nowBj() time.Time { return time.Now().UTC().Add(8 * time.Hour) }

func isoSec(t time.Time) string { return t.Format("2006-01-02T15:04:05") }

func dateStr(t time.Time) string { return t.Format("2006-01-02") }

func dateOnly(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func addDays(t time.Time, n int) time.Time { return t.AddDate(0, 0, n) }

func combine(d time.Time, hh, mm int) time.Time {
	return time.Date(d.Year(), d.Month(), d.Day(), hh, mm, 0, 0, time.UTC)
}

func daysInMonth(y, m int) int {
	// m=1..12；用下月 1 号减 1 天
	return time.Date(y, time.Month(m+1), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, -1).Day()
}

func weekdayMon0(t time.Time) int { return (int(t.Weekday()) + 6) % 7 } // 周一=0 … 周日=6

func fmtYMD(t time.Time) string {
	return fmt.Sprintf("%d年%02d月%02d日", t.Year(), int(t.Month()), t.Day())
}

func parseIsoSec(s string) (time.Time, bool) {
	t, err := time.ParseInLocation("2006-01-02T15:04:05", s, time.UTC)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}
