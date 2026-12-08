package main

import (
	"fmt"
	"log"
	"strconv"
	"time"
)

const (
	maxPushAttempts = 11
	retryDelay      = 5 * time.Minute
	dueWindow       = 2 * time.Hour
)

type fireTime struct {
	when     time.Time
	daysLeft int
}

func fireDatetimes(eventDate time.Time, rtime, advance string) []fireTime {
	hh, _ := strconv.Atoi(rtime[0:2])
	mm, _ := strconv.Atoi(rtime[3:5])
	base := combine(eventDate, hh, mm)
	var offsets []int
	switch advance {
	case "1d":
		offsets = []int{1, 0}
	case "3d":
		offsets = []int{3, 0}
	case "cont2":
		offsets = []int{2, 1, 0}
	case "cont3":
		offsets = []int{3, 2, 1, 0}
	default: // none
		offsets = []int{0}
	}
	out := make([]fireTime, 0, len(offsets))
	for _, n := range offsets {
		out = append(out, fireTime{base.AddDate(0, 0, -n), n})
	}
	return out
}

func matches(r *Reminder, d time.Time) bool {
	switch r.Rtype {
	case "daily":
		return true
	case "weekly":
		// 与前端 JS Date.getDay() 对齐：0=周日, 1=周一 … 6=周六
		return r.Weekday != nil && int(d.Weekday()) == *r.Weekday
	case "monthly":
		if r.Day == nil {
			return false
		}
		if d.Day() == *r.Day {
			return true
		}
		dim := daysInMonth(d.Year(), int(d.Month()))
		return r.MonthEnd && *r.Day > dim && d.Day() == dim
	case "yearly":
		if r.Month == nil || r.Day == nil {
			return false
		}
		if r.Lunar {
			return lunarYearlyMatches(*r.Month, *r.Day, d)
		}
		return int(d.Month()) == *r.Month && d.Day() == *r.Day
	case "once":
		return r.Rdate != nil && dateStr(d) == *r.Rdate
	}
	return false
}

func (s *Store) findPushLog(fireKey string) *PushEntry {
	for i := range s.PushLog {
		if s.PushLog[i].FireKey == fireKey {
			return &s.PushLog[i]
		}
	}
	return nil
}

func (s *Store) hasSentLog(fireKey string) bool {
	for _, e := range s.SentLog {
		if e.FireKey == fireKey {
			return true
		}
	}
	return false
}

func (s *Store) pushLogRecord(reminderID int, fireKey, title, kind, text string, ok bool, errMsg string, now time.Time) {
	nowS := isoSec(now)
	if row := s.findPushLog(fireKey); row != nil {
		if row.Status == "sent" {
			return
		}
		row.Attempts++
		if ok {
			row.Status = "sent"
			row.NextTryAt = nil
			row.LastError = ""
		} else if row.Attempts >= maxPushAttempts {
			row.Status = "failed"
			row.NextTryAt = nil
			row.LastError = errMsg
		} else {
			row.Status = "retrying"
			nx := isoSec(now.Add(retryDelay))
			row.NextTryAt = &nx
			row.LastError = errMsg
		}
		row.UpdatedAt = nowS
		return
	}
	e := PushEntry{
		ID: s.NextPushLogID, ReminderID: reminderID, FireKey: fireKey,
		Title: title, Kind: kind, Text: text,
		Attempts: 1, CreatedAt: nowS, UpdatedAt: nowS,
	}
	s.NextPushLogID++
	if ok {
		e.Status = "sent"
	} else {
		e.Status = "retrying"
		e.LastError = errMsg
		nx := isoSec(now.Add(retryDelay))
		e.NextTryAt = &nx
	}
	s.PushLog = append(s.PushLog, e)
}

func (s *Store) reminderActiveLocked(id int) (exists bool, enabled bool) {
	for _, r := range s.Reminders {
		if r.ID == id {
			return true, r.Enabled
		}
	}
	return false, false
}

func (s *Store) attemptPush(reminderID int, fireKey, title, kind, text string, now time.Time) bool {
	unlock := s.lock()
	if row := s.findPushLog(fireKey); row != nil && row.Status == "sent" {
		unlock()
		return false
	}
	if !s.hasPushConfig() {
		unlock()
		return false
	}
	if kind == "reminder" && reminderID != 0 {
		exists, enabled := s.reminderActiveLocked(reminderID)
		if !exists || !enabled {
			unlock()
			return false
		}
	}
	unlock()

	ok, errMsg := s.sendPush(text)

	unlock = s.lock()
	defer unlock()
	if row := s.findPushLog(fireKey); row != nil && row.Status == "sent" {
		return false
	}
	s.pushLogRecord(reminderID, fireKey, title, kind, text, ok, errMsg, now)
	if ok {
		if !s.hasSentLog(fireKey) {
			s.SentLog = append(s.SentLog, SentEntry{ReminderID: reminderID, FireKey: fireKey, SentAt: isoSec(now)})
		}
		_ = s.save()
		return true
	}
	log.Printf("[push] %s 发送失败：%s（5 分钟后重试）", fireKey, errMsg)
	_ = s.save()
	return false
}

type dueFire struct {
	reminderID int
	fireKey    string
	title      string
	kind       string
	text       string
}

func (s *Store) processRetries(now time.Time) int {
	nowS := isoSec(now)
	unlock := s.lock()
	var cands []PushEntry
	for _, row := range s.PushLog {
		if row.Status != "retrying" || row.NextTryAt == nil {
			continue
		}
		if nt, ok := parseIsoSec(*row.NextTryAt); ok && !nt.After(now) {
			cands = append(cands, row)
		}
	}
	unlock()

	sent := 0
	for _, row := range cands {
		if row.Kind == "reminder" && row.ReminderID != 0 {
			unlock := s.lock()
			exists, enabled := s.reminderActiveLocked(row.ReminderID)
			if !exists || !enabled {
				reason := "提醒已删除"
				if exists && !enabled {
					reason = "提醒已关闭"
				}
				if p := s.findPushLog(row.FireKey); p != nil {
					p.Status = "failed"
					p.LastError = reason
					p.NextTryAt = nil
					p.UpdatedAt = nowS
				}
				_ = s.save()
			}
			unlock()
			if !exists || !enabled {
				continue
			}
		}
		unlock := s.lock()
		configured := s.hasPushConfig()
		if !configured {
			if p := s.findPushLog(row.FireKey); p != nil {
				p.Status = "failed"
				p.LastError = "未配置推送"
				p.NextTryAt = nil
				p.UpdatedAt = nowS
			}
			_ = s.save()
		}
		unlock()
		if !configured {
			continue
		}
		if s.attemptPush(row.ReminderID, row.FireKey, row.Title, row.Kind, row.Text, now) {
			sent++
		}
	}
	return sent
}

// parseHHMM：把 "HH:MM" 拆成时、分（调用方已用 timeRe 校验过格式）。
func parseHHMM(s string) (int, int) {
	hh, _ := strconv.Atoi(s[0:2])
	mm, _ := strconv.Atoi(s[3:5])
	return hh, mm
}

// festivalPushText：节日/节气推送文案。节气：今天是【二十四节气】中的【大雪】；
// 节日：今天是【节日】🎄圣诞节；之后是说明，末尾是习俗。eve 时“今天”换“明天”。
func festivalPushText(fe festival, when string) string {
	day := "今天是"
	if when == "eve" {
		day = "明天是"
	}
	var head, body string
	if fe.kind == "term" {
		head = fmt.Sprintf("%s【二十四节气】中的【%s】", day, fe.name)
		body = fe.emoji + " " + fe.intro
	} else {
		head = fmt.Sprintf("%s【节日】%s%s", day, fe.emoji, fe.name)
		body = fe.intro
	}
	text := head + "\n" + body
	if fe.custom != "" {
		text += "\n📌 习俗：" + fe.custom
	}
	return text
}

func (s *Store) checkDue() int {
	return s.checkDueWithNow(nowBj())
}

// checkDueWithNow：checkDue 的可注入时间版本（测试用 now 注入，生产用 nowBj）。
func (s *Store) checkDueWithNow(now time.Time) int {
	windowStart := now.Add(-dueWindow)
	sent := 0

	sent += s.processRetries(now)

	unlock := s.lock()
	todayMid := dateOnly(now)
	var fires []dueFire
	for _, r := range s.Reminders {
		if !r.Enabled {
			continue
		}
		rr := r
		for delta := -3; delta <= 3; delta++ {
			eventDate := addDays(todayMid, delta)
			if !matches(&rr, eventDate) {
				continue
			}
			for _, ft := range fireDatetimes(eventDate, rr.Rtime, rr.Advance) {
				if ft.when.Before(windowStart) || ft.when.After(now) {
					continue
				}
				ts := isoSec(ft.when)[:16]
				fireKey := fmt.Sprintf("%d|%s", rr.ID, ts[:10]+" "+ts[11:16])
				if s.hasSentLog(fireKey) || s.findPushLog(fireKey) != nil || !s.hasPushConfig() {
					continue
				}
				text := fmt.Sprintf("【万年历提醒】\n内容：%s\n时间：%s %s", rr.Title, eventDate.Format("2006/01/02"), rr.Rtime)
				if rr.Rtype == "yearly" && rr.Lunar && rr.Month != nil && rr.Day != nil {
					// 农历提醒在时间后附农历月日；当月无此日被提前时，标注实际触发的那一天
					if fd, ok := lunarYearlyFireDay(*rr.Month, *rr.Day, eventDate); ok {
						if lbl := lunarDateCN(*rr.Month, fd); lbl != "" {
							text = fmt.Sprintf("【万年历提醒】\n内容：%s\n时间：%s（%s） %s", rr.Title, eventDate.Format("2006/01/02"), lbl, rr.Rtime)
						}
					}
				}
				fires = append(fires, dueFire{rr.ID, fireKey, rr.Title, "reminder", text})
			}
		}
	}
	unlock()
	for _, f := range fires {
		if s.attemptPush(f.reminderID, f.fireKey, f.title, f.kind, f.text, now) {
			sent++
		}
	}

	today := todayMid
	// 节日/节气提醒时间：fixed=默认两次（前一天 eveTime + 当天 morningTime，
	// 默认 20:00 / 07:00，均可在设置里改）；once=只在当天 onceTime 提醒一次（默认 07:00）。
	mode := "fixed"
	onceTime := "07:00"
	eveTime := "20:00"
	morningTime := "07:00"
	unlock2 := s.lock()
	if m := s.getSetting("festival_term_time_mode"); m == "once" || m == "fixed" {
		mode = m
	}
	if t := s.getSetting("festival_term_time"); timeRe.MatchString(t) {
		onceTime = t
	}
	if t := s.getSetting("festival_term_eve_time"); timeRe.MatchString(t) {
		eveTime = t
	}
	if t := s.getSetting("festival_term_morning_time"); timeRe.MatchString(t) {
		morningTime = t
	}
	unlock2()
	type festFire struct {
		fdate time.Time
		when  string
	}
	var festFires []festFire
	if mode == "once" {
		festFires = []festFire{{today, "once"}}
	} else {
		festFires = []festFire{{today, "morning"}, {addDays(today, 1), "eve"}}
	}
	for _, ff := range festFires {
		for _, fe := range festivalsOn(ff.fdate) {
			var fireDt time.Time
			switch ff.when {
			case "morning":
				hh, mm := parseHHMM(morningTime)
				fireDt = combine(ff.fdate, hh, mm)
			case "eve":
				hh, mm := parseHHMM(eveTime)
				fireDt = combine(addDays(ff.fdate, -1), hh, mm)
			default: // once
				hh, mm := parseHHMM(onceTime)
				fireDt = combine(ff.fdate, hh, mm)
			}
			text := festivalPushText(fe, ff.when)
			if fireDt.Before(windowStart) || fireDt.After(now) {
				continue
			}
			unlock := s.lock()
			if fe.kind == "festival" && !s.getPref("pref_festival_reminder", true) {
				unlock()
				continue
			}
			if fe.kind == "term" && !s.getPref("pref_term_reminder", true) {
				unlock()
				continue
			}
			if !s.hasPushConfig() {
				unlock()
				continue
			}
			// 加入节日名，避免同日双节日（如中秋与国庆重合）互相覆盖
			fireKey := fmt.Sprintf("%s|%s|%s|%s", fe.kind, fe.name, dateStr(ff.fdate), ff.when)
			if s.hasSentLog(fireKey) || s.findPushLog(fireKey) != nil {
				unlock()
				continue
			}
			unlock()
			if s.attemptPush(0, fireKey, fe.name, fe.kind, text, now) {
				sent++
			}
		}
	}
	if sent > 0 {
		log.Printf("[due] 本次发送 %d 条", sent)
	}
	return sent
}
