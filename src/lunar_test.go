package main

import (
	"fmt"
	"strings"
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

// 新增国际节日与推算节日必须在正确日期出现，且每个节日/节气都有说明、习俗与表情。
func TestComputedFestivals(t *testing.T) {
	want := map[string]string{
		"2026-04-05": "复活节",
		"2026-05-10": "母亲节",
		"2026-06-21": "父亲节",
		"2026-11-26": "感恩节",
		"2026-11-27": "黑色星期五",
		"2026-12-24": "平安夜",
		"2026-04-01": "愚人节",
		"2026-05-04": "青年节",
	}
	for date, name := range want {
		d, _ := time.Parse("2006-01-02", date)
		found := false
		for _, f := range festivalsOn(d) {
			if f.name == name {
				found = true
			}
		}
		if !found {
			t.Errorf("%s 应有 %s，实际 %v", date, name, festivalsOn(d))
		}
	}
	for name, kv := range festivalIntros {
		if kv.intro == "" || kv.custom == "" || kv.emoji == "" {
			t.Errorf("%s 的说明/习俗/表情不完整：%+v", name, kv)
		}
		if kv.kind != "festival" && kv.kind != "term" {
			t.Errorf("%s 的 kind 应为 festival 或 term，实际 %q", name, kv.kind)
		}
	}
	if len(festivalIntros) < 49 {
		t.Errorf("节日/节气内容应不少于 49 条（24 节气 + 25 节日），实际 %d", len(festivalIntros))
	}
}

// 推送文案：节气带【二十四节气】中的【名】，节日带【节日】+表情+名，末尾是习俗。
func TestFestivalPushText(t *testing.T) {
	term := festival{"大雪", "term", "❄️", "降雪增多，天气更冷。", "腌肉、喝羊肉汤；注意防寒保暖。"}
	got := festivalPushText(term, "morning")
	want := "今天是【二十四节气】中的【大雪】\n❄️ 降雪增多，天气更冷。\n📌 习俗：腌肉、喝羊肉汤；注意防寒保暖。"
	if got != want {
		t.Errorf("节气文案不符：\n实际 %q\n期望 %q", got, want)
	}
	if got := festivalPushText(term, "eve"); !strings.HasPrefix(got, "明天是【二十四节气】中的【大雪】") {
		t.Errorf("前一天文案应以“明天是”开头，实际 %q", got)
	}
	fest := festival{"圣诞节", "festival", "🎄", "12月25日，西方的节日。", "圣诞树、互赠礼物。"}
	got = festivalPushText(fest, "morning")
	want = "今天是【节日】🎄圣诞节\n12月25日，西方的节日。\n📌 习俗：圣诞树、互赠礼物。"
	if got != want {
		t.Errorf("节日文案不符：\n实际 %q\n期望 %q", got, want)
	}
}
