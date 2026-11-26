package main

import (
	"fmt"
	"testing"
	"time"
)

// 打印 2026 年每一天的节日/节气 + 24 节气日期，供与 JS Worker 版逐行比对。
func TestPrintCalendar2026(t *testing.T) {
	for n := 0; n < 24; n++ {
		d := solarTermDate(2026, n)
		fmt.Printf("TERM %s %s\n", solarTerms[n], dateStr(d))
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 365; i++ {
		d := start.AddDate(0, 0, i)
		for _, f := range festivalsOn(d) {
			fmt.Printf("FEST %s %s %s\n", dateStr(d), f.name, f.kind)
		}
	}
}
