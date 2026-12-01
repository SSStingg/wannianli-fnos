package main

import (
	"testing"
	"time"
)

func dstr(y, m, d int) time.Time {
	return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
}

// 已知公历节日锚点（公开事实）：2026 春节 02-17、元宵 03-03、端午 06-19、中秋 09-25。
func TestLunarYearlyKnownFestivals(t *testing.T) {
	cases := []struct {
		lm, ld int
		y, m, d int
	}{
		{1, 1, 2026, 2, 17},  // 正月初一
		{1, 15, 2026, 3, 3},  // 正月十五
		{5, 5, 2026, 6, 19},  // 五月初五
		{8, 15, 2026, 9, 25}, // 八月十五
	}
	for _, c := range cases {
		if !lunarYearlyMatches(c.lm, c.ld, dstr(c.y, c.m, c.d)) {
			t.Errorf("农历 %d月%d日 应在 %04d-%02d-%02d 触发，未触发", c.lm, c.ld, c.y, c.m, c.d)
		}
		// 前后一天都不应触发（无窜日）
		if lunarYearlyMatches(c.lm, c.ld, dstr(c.y, c.m, c.d).AddDate(0, 0, -1)) {
			t.Errorf("农历 %d月%d日 不应在 %04d-%02d-%02d 前一天触发", c.lm, c.ld, c.y, c.m, c.d)
		}
		if lunarYearlyMatches(c.lm, c.ld, dstr(c.y, c.m, c.d).AddDate(0, 0, 1)) {
			t.Errorf("农历 %d月%d日 不应在 %04d-%02d-%02d 后一天触发", c.lm, c.ld, c.y, c.m, c.d)
		}
	}
}

// 每年恰好触发一次（2026-2030，每个农历月日各验一次）。
func TestLunarYearlyOncePerYear(t *testing.T) {
	for _, lmld := range [][2]int{{1, 1}, {2, 2}, {3, 3}, {5, 5}, {7, 7}, {8, 15}, {9, 9}, {12, 8}, {12, 30}, {6, 15}} {
		lm, ld := lmld[0], lmld[1]
		for y := 2026; y <= 2030; y++ {
			count := 0
			for i := 0; i < 365; i++ {
				d := dstr(y, 1, 1).AddDate(0, 0, i)
				if lunarYearlyMatches(lm, ld, d) {
					count++
				}
			}
			if count != 1 {
				t.Errorf("农历 %d月%d日 在 %d 年触发 %d 次，应为 1 次", lm, ld, y, count)
			}
		}
	}
}

// 闰月不触发：2025 年闰六月（2026/2027 均无闰月），农历六月初一（正月）与闰六月初一须区分。
// 2025 正六月初一=06-25、闰六月初一=07-25、七月初一=08-23。
func TestLunarYearlyLeapMonth(t *testing.T) {
	regular := lunarToSolar(2025, 6, 1, false)
	leap := lunarToSolar(2025, 6, 1, true)
	t.Logf("2025 正六月初一=%s 闰六月初一=%s", dateStr(regular), dateStr(leap))
	if dateStr(regular) != "2025-06-25" || dateStr(leap) != "2025-07-25" {
		t.Fatalf("闰六月日期与已知事实不符：正=%s 闰=%s", dateStr(regular), dateStr(leap))
	}
	if regular.Equal(leap) {
		t.Fatalf("正六月与闰六月同一天，表有问题")
	}
	if !lunarYearlyMatches(6, 1, regular) {
		t.Errorf("农历六月初一 应在正六月初一 %s 触发", dateStr(regular))
	}
	if lunarYearlyMatches(6, 1, leap) {
		t.Errorf("农历六月初一 不应在闰六月初一 %s 触发", dateStr(leap))
	}
}

// 缺日提前：农历三十日在当月只有 29 天的年份，提前到 29 日触发，不顺延下月初一。
func TestLunarYearlyMissingDayClamp(t *testing.T) {
	for y := 2026; y <= 2030; y++ {
		// 找一个当年只有 29 天的农历月
		found := false
		for m := 1; m <= 12; m++ {
			if monthDays(y, m) == 29 {
				day, ok := lunarYearlyFireDay(m, 30, dstr(y, 1, 1))
				_ = day
				_ = ok
				// 该月 30 日的触发日应为该月 29 日的公历日
				want := lunarToSolar(y, m, 29, false)
				if !lunarYearlyMatches(m, 30, want) {
					t.Errorf("%d 年农历 %d月30日 应在 %d月29日(%s) 触发", y, m, m, dateStr(want))
				}
				if fd, ok := lunarYearlyFireDay(m, 30, want); !ok || fd != 29 {
					t.Errorf("%d 年农历 %d月30日 触发日应为 29，实际 %d（ok=%v）", y, m, fd, ok)
				}
				// 下月初一不应触发（不顺延）
				next := lunarToSolar(y, m, 29, false).AddDate(0, 0, 1)
				if lunarYearlyMatches(m, 30, next) {
					t.Errorf("%d 年农历 %d月30日 不应顺延到下月初一 %s", y, m, dateStr(next))
				}
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%d 年没找到 29 天的农历月", y)
		}
	}
}

// 跨年：农历十二月的日期落在下一年公历。
func TestLunarYearlyCrossYear(t *testing.T) {
	// 2026 农历腊月初八（腊八）= 2027-01-15（腊月初一 2027-01-08，+7 天）
	if !lunarYearlyMatches(12, 8, dstr(2027, 1, 15)) {
		t.Errorf("农历腊月初八 应在 2027-01-15 触发")
	}
	if lunarYearlyMatches(12, 8, dstr(2026, 1, 15)) {
		t.Errorf("农历腊月初八 不应在 2026-01-15 触发")
	}
	// 2026 腊月只有 29 天：腊月三十应提前到腊月廿九 2027-02-05，不顺延到正月初一 2027-02-06
	if !lunarYearlyMatches(12, 30, dstr(2027, 2, 5)) {
		t.Errorf("农历腊月三十 应在腊月廿九 2027-02-05 触发")
	}
	if lunarYearlyMatches(12, 30, dstr(2027, 2, 6)) {
		t.Errorf("农历腊月三十 不应顺延到正月初一 2027-02-06")
	}
}

// lunarDateCN 写法。
func TestLunarDateCN(t *testing.T) {
	if lunarDateCN(12, 30) != "农历腊月三十" {
		t.Errorf("lunarDateCN(12,30)=%q", lunarDateCN(12, 30))
	}
	if lunarDateCN(1, 1) != "农历正月初一" {
		t.Errorf("lunarDateCN(1,1)=%q", lunarDateCN(1, 1))
	}
	if lunarDateCN(8, 15) != "农历八月十五" {
		t.Errorf("lunarDateCN(8,15)=%q", lunarDateCN(8, 15))
	}
}
