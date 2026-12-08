package main

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const maxBodyBytes = 1 << 20 // 1MB

var (
	timeRe  = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
	dateRe  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	intRe   = regexp.MustCompile(`^[+-]?[0-9](?:_?[0-9])*$`)
	rtValid = map[string]bool{"daily": true, "weekly": true, "monthly": true, "yearly": true, "once": true}
	adValid = map[string]bool{"none": true, "1d": true, "3d": true, "cont2": true, "cont3": true}
)

func jsonResp(w http.ResponseWriter, status int, obj interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(obj)
}

func okResp(w http.ResponseWriter, obj map[string]interface{}) {
	if obj == nil {
		obj = map[string]interface{}{}
	}
	obj["ok"] = true
	jsonResp(w, 200, obj)
}

func errResp(w http.ResponseWriter, status int, msg string) {
	jsonResp(w, status, map[string]interface{}{"ok": false, "error": msg})
}

func parseBody(w http.ResponseWriter, r *http.Request) (map[string]interface{}, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	b, err := io.ReadAll(r.Body)
	if err != nil {
		errResp(w, http.StatusRequestEntityTooLarge, "请求体过大或读取失败")
		return nil, false
	}
	if len(b) == 0 {
		return map[string]interface{}{}, true
	}
	var v map[string]interface{}
	if err := json.Unmarshal(b, &v); err != nil || v == nil {
		errResp(w, http.StatusBadRequest, "请求体 JSON 格式不正确")
		return nil, false
	}
	return v, true
}

// checkCSRF 防止跨站请求伪造（CSRF）：
// POST / PUT（除 logout 外）要求 Content-Type 为 application/json，阻止简单表单 CSRF。
// 注：不检查 Origin，因为飞牛网关可能改写 Host 头，Origin 检查会误杀合法请求。
func checkCSRF(w http.ResponseWriter, r *http.Request) bool {
	if (r.Method == http.MethodPost || r.Method == http.MethodPut) && r.URL.Path != "/api/auth/logout" {
		ct := strings.ToLower(r.Header.Get("Content-Type"))
		if !strings.HasPrefix(ct, "application/json") {
			errResp(w, http.StatusUnsupportedMediaType, "仅支持 application/json 请求")
			return false
		}
	}
	return true
}

func asInt(v interface{}) (int, bool) {
	switch t := v.(type) {
	case bool:
		return 0, false
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) || t != math.Trunc(t) {
			return 0, false
		}
		return int(t), true
	case string:
		s := strings.TrimSpace(t)
		if !intRe.MatchString(s) {
			return 0, false
		}
		n, err := strconv.Atoi(strings.ReplaceAll(s, "_", ""))
		if err != nil {
			return 0, false
		}
		return n, true
	default:
		return 0, false
	}
}

// asBool 兼容 bool、数字 0/1 及字符串 "1"/"true"
func asBool(v interface{}) (bool, bool) {
	switch t := v.(type) {
	case bool:
		return t, true
	case float64:
		if t == 1 {
			return true, true
		}
		if t == 0 {
			return false, true
		}
		return false, false
	case string:
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "1", "true":
			return true, true
		case "0", "false":
			return false, true
		}
		return false, false
	default:
		return false, false
	}
}

func validIsoDate(s string) bool {
	parts := strings.Split(s, "-")
	if len(parts) != 3 {
		return false
	}
	y, _ := strconv.Atoi(parts[0])
	m, _ := strconv.Atoi(parts[1])
	d, _ := strconv.Atoi(parts[2])
	if m < 1 || m > 12 {
		return false
	}
	return d >= 1 && d <= daysInMonth(y, m)
}

// categoryFromBody：读表单里的分类 id（空 = 默认分类）。
func categoryFromBody(body map[string]interface{}) string {
	c, _ := body["category"].(string)
	return strings.TrimSpace(c)
}

// validCategoryName：分类名 1–20 字，返回 "" 表示合法，否则返回错误信息。
func validCategoryName(name string) string {
	if name == "" {
		return "分类名称不能为空"
	}
	if len([]rune(name)) > 20 {
		return "分类名称最多 20 字"
	}
	return ""
}

// validateReminder 校验提醒表单。返回 (提醒, "") 或 (nil, 错误信息)。
func validateReminder(body map[string]interface{}) (*Reminder, string) {
	title, _ := body["title"].(string)
	title = strings.TrimSpace(title)
	if title == "" || len([]rune(title)) > 100 {
		return nil, "提醒内容不能为空（最多 100 字）"
	}
	rtype, _ := body["type"].(string)
	if !rtValid[rtype] {
		return nil, "重复方式不对"
	}
	rtime, _ := body["time"].(string)
	if !timeRe.MatchString(rtime) {
		return nil, "时间格式不对（HH:MM）"
	}
	advance, _ := body["advance"].(string)
	if advance == "" {
		advance = "none"
	}
	if !adValid[advance] {
		return nil, "提前提醒不对"
	}
	weekday, weekdayOK := asInt(body["weekday"])
	day, dayOK := asInt(body["day"])
	month, monthOK := asInt(body["month"])
	rdate, _ := body["date"].(string)
	r := &Reminder{Title: title, Rtype: rtype, Rtime: rtime, Advance: advance, Enabled: true}
	if rtype == "weekly" {
		if !weekdayOK || weekday < 0 || weekday > 6 {
			return nil, "星期几不对（0=周日 … 6=周六）"
		}
		r.Weekday = &weekday
	}
	if rtype == "monthly" {
		if !dayOK || day < 1 || day > 31 {
			return nil, "几号不对（1-31）"
		}
		r.Day = &day
	}
	if rtype == "yearly" {
		if !monthOK || month < 1 || month > 12 {
			return nil, "月份不对"
		}
		if !dayOK || day < 1 || day > 31 {
			return nil, "几号不对（1-31）"
		}
		if lb, ok := asBool(body["lunar"]); ok && lb {
			// 农历每月最多 30 天，没有 31 号
			if day > 30 {
				return nil, "农历每月最多 30 天，没有 31 号"
			}
			r.Lunar = true
		} else if day > daysInMonth(2024, month) {
			return nil, "这个月没有这一天"
		}
		r.Month = &month
		r.Day = &day
	}
	if rtype == "once" {
		if rdate == "" || !dateRe.MatchString(rdate) || !validIsoDate(rdate) {
			return nil, "日期不对"
		}
		r.Rdate = &rdate
	}
	if me, ok := asBool(body["month_end"]); ok && me {
		r.MonthEnd = true
	}
	if en, ok := body["enabled"]; ok {
		if b, ok2 := asBool(en); ok2 {
			r.Enabled = b
		}
	}
	return r, ""
}

// ---------- handlers ----------

func (s *Store) handleAPI(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	switch r.Method {
	case http.MethodGet:
		s.handleGet(w, r, p)
	case http.MethodPost:
		if !checkCSRF(w, r) {
			return
		}
		s.handlePost(w, r, p)
	case http.MethodPut:
		if !checkCSRF(w, r) {
			return
		}
		s.handlePut(w, r, p)
	case http.MethodDelete:
		if !checkCSRF(w, r) {
			return
		}
		s.handleDelete(w, r, p)
	default:
		errResp(w, http.StatusMethodNotAllowed, "不支持的方法")
	}
}

func (s *Store) handleGet(w http.ResponseWriter, r *http.Request, p string) {
	unlock := s.lock()
	defer unlock()
	switch p {
	case "/api/auth/me":
		okResp(w, map[string]interface{}{"logged_in": true, "username": "本地用户"})
	case "/api/reminders":
		list := make([]interface{}, 0, len(s.Reminders))
		for i := len(s.Reminders) - 1; i >= 0; i-- {
			list = append(list, s.Reminders[i].toJSON())
		}
		okResp(w, map[string]interface{}{"reminders": list})
	case "/api/reminder-categories":
		// 分类列表 + 每类提醒数（只按提醒存的分类 id 计；未分类的提醒不属于任何一类，只在“全部”里）。
		cats := s.getCategories()
		counts := map[string]int{}
		for _, r := range s.Reminders {
			counts[r.Category]++
		}
		list := make([]interface{}, 0, len(cats))
		for _, c := range cats {
			list = append(list, map[string]interface{}{"id": c.ID, "name": c.Name, "count": counts[c.ID]})
		}
		okResp(w, map[string]interface{}{"categories": list})
	case "/api/push-log":
		records := make([]interface{}, 0)
		for i := len(s.PushLog) - 1; i >= 0 && len(records) < 500; i-- {
			e := s.PushLog[i]
			records = append(records, map[string]interface{}{
				"id": e.ID, "title": e.Title, "kind": e.Kind, "fire_key": e.FireKey,
				"status": e.Status, "attempts": e.Attempts, "error": e.LastError,
				"attempted_at": e.UpdatedAt,
			})
		}
		okResp(w, map[string]interface{}{"records": records})
	case "/api/settings/telegram":
		okResp(w, map[string]interface{}{
			"bot_token_set": s.getSetting("telegram_bot_token") != "",
			"chat_id":       s.getSetting("telegram_chat_id"),
		})
	case "/api/settings/preferences":
		mode := s.getSetting("festival_term_time_mode")
		if mode != "once" && mode != "fixed" {
			mode = "fixed"
		}
		onceTime := s.getSetting("festival_term_time")
		if !timeRe.MatchString(onceTime) {
			onceTime = "07:00"
		}
		eveTime := s.getSetting("festival_term_eve_time")
		if !timeRe.MatchString(eveTime) {
			eveTime = "20:00"
		}
		morningTime := s.getSetting("festival_term_morning_time")
		if !timeRe.MatchString(morningTime) {
			morningTime = "07:00"
		}
		okResp(w, map[string]interface{}{
			"festival_reminder":          s.getPref("pref_festival_reminder", true),
			"term_reminder":              s.getPref("pref_term_reminder", true),
			"festival_term_time_mode":    mode,
			"festival_term_time":         onceTime,
			"festival_term_eve_time":     eveTime,
			"festival_term_morning_time": morningTime,
		})
	case "/api/settings/push":
		okResp(w, map[string]interface{}{
			"channel": func() string {
				if c := s.getSetting("push_channel"); c != "" {
					return c
				}
				return "telegram"
			}(),
			"telegram": map[string]interface{}{
				"bot_token_set": s.getSetting("telegram_bot_token") != "",
				"chat_id":       s.getSetting("telegram_chat_id"),
				"proxy":         s.getSetting("telegram_proxy"),
			},
			"dingtalk": map[string]interface{}{
				"webhook_set": s.getSetting("dingtalk_webhook") != "",
				"secret_set":  s.getSetting("dingtalk_secret") != "",
			},
			"wechat": map[string]interface{}{
				"sendkey_set": s.getSetting("wechat_sendkey") != "",
			},
			"bark": map[string]interface{}{
				"server": func() string {
					if v := s.getSetting("bark_server"); v != "" {
						return v
					}
					return "https://api.day.app"
				}(),
				"sound":   s.getSetting("bark_sound"),
				"key_set": s.getSetting("bark_key") != "",
				// 多 Key 管理：数量与每条 Key 的尾号（供前端区分各行，真实 Key 永不回显）
				"key_count": len(parseBarkKeys(s.getSetting("bark_key"))),
				"key_hints": func() []string {
					var hints []string
					for _, k := range parseBarkKeys(s.getSetting("bark_key")) {
						if len(k) > 4 {
							hints = append(hints, k[len(k)-4:])
						} else {
							hints = append(hints, k)
						}
					}
					return hints
				}(),
			},
		})
	default:
		errResp(w, 404, "不存在")
	}
}

func isMaskedSecret(v string) bool {
	return v == "***********"
}

func (s *Store) handlePost(w http.ResponseWriter, r *http.Request, p string) {
	switch p {
	case "/api/auth/logout":
		okResp(w, nil)
		return
	case "/api/auth/captcha", "/api/auth/register", "/api/auth/login":
		errResp(w, 400, "飞牛版无需登录")
		return
	}
	body, ok := parseBody(w, r)
	if !ok {
		return
	}
	if p == "/api/settings/telegram/test" || p == "/api/settings/push/test" {
		cfg := s.snapshotPushConfig()
		if ch, ok := body["channel"].(string); ok && (ch == "telegram" || ch == "dingtalk" || ch == "wechat" || ch == "bark") {
			cfg.channel = ch
		}
		if p == "/api/settings/telegram/test" {
			cfg.channel = "telegram"
		}
		if tg, ok := body["telegram"].(map[string]interface{}); ok {
			if v, ok := tg["bot_token"].(string); ok && v != "" && !isMaskedSecret(v) {
				cfg.botToken = strings.TrimSpace(v)
			}
			if v, ok := tg["chat_id"].(string); ok && v != "" {
				cfg.chatID = strings.TrimSpace(v)
			}
			if v, ok := tg["proxy"].(string); ok {
				cfg.proxy = strings.TrimSpace(v)
			}
		}
		if v, ok := body["proxy"].(string); ok {
			cfg.proxy = strings.TrimSpace(v)
		}
		if dt, ok := body["dingtalk"].(map[string]interface{}); ok {
			if v, ok := dt["webhook"].(string); ok && v != "" && !isMaskedSecret(v) {
				cfg.dingWebhook = strings.TrimSpace(v)
			}
			if v, ok := dt["secret"].(string); ok && v != "" && !isMaskedSecret(v) {
				cfg.dingSecret = strings.TrimSpace(v)
			}
		}
		if wc, ok := body["wechat"].(map[string]interface{}); ok {
			if v, ok := wc["sendkey"].(string); ok && v != "" && !isMaskedSecret(v) {
				cfg.wechatSendkey = strings.TrimSpace(v)
			}
		}
		if bk, ok := body["bark"].(map[string]interface{}); ok {
			if v, ok := bk["server"].(string); ok && v != "" {
				cfg.barkServer = normalizeBarkServer(v)
			}
			if v, ok := bk["sound"].(string); ok {
				// 测试推送也按界面选的铃声发：非法值直接忽略，用已保存的铃声
				if v = strings.TrimSpace(v); validBarkSound(v) {
					cfg.barkSound = v
				}
			}
			if v, ok := bk["key"].(string); ok && v != "" {
				// 多行表单：掩码项按顺序保留已存 Key，与保存路径同一套合并逻辑，
				// 测试推送才与界面上的行数一致（单个掩码 + 存了 3 条 = 只测第 1 条）
				if !validBarkKeysSubmitted(v) {
					jsonResp(w, 200, map[string]interface{}{"ok": false, "error": "Bark 设备 Key 格式不对"})
					return
				}
				cfg.barkKey = mergeBarkKeys(s.getSetting("bark_key"), v)
			}
		}
		sentOK, errMsg := sendPushWith(cfg, "【万年历提醒】测试推送：如果收到这条消息，说明推送已配好。")
		jsonResp(w, 200, map[string]interface{}{"ok": sentOK, "error": map[bool]string{true: "", false: errMsg}[sentOK]})
		return
	}

	unlock := s.lock()
	defer unlock()
	switch p {
	case "/api/reminders":
		v, errMsg := validateReminder(body)
		if v == nil {
			errResp(w, 400, errMsg)
			return
		}
		// 不在分类列表里的 id 归到默认分类（空串），旧版/外来数据也一样处理
		v.Category = s.normalizeCategory(categoryFromBody(body))
		v.ID = s.NextReminderID
		s.NextReminderID++
		v.CreatedAt = isoSec(nowBj())
		s.Reminders = append(s.Reminders, *v)
		if err := s.save(); err != nil {
			errResp(w, 500, "保存数据失败")
			return
		}
		okResp(w, map[string]interface{}{"reminder": v.toJSON()})
	case "/api/reminder-categories":
		// 新建分类：id 用毫秒时间戳，几乎不可能撞，撞了就补一位
		name, _ := body["name"].(string)
		name = strings.TrimSpace(name)
		if msg := validCategoryName(name); msg != "" {
			errResp(w, 400, msg)
			return
		}
		cats := s.getCategories()
		for _, c := range cats {
			if c.Name == name {
				errResp(w, 400, "已有同名分类")
				return
			}
		}
		id := "c" + strconv.FormatInt(time.Now().UnixMilli(), 10)
		for s.categoryExists(id) {
			id += "x"
		}
		cats = append(cats, Category{ID: id, Name: name})
		s.saveCategories(cats)
		if err := s.save(); err != nil {
			errResp(w, 500, "保存数据失败")
			return
		}
		okResp(w, map[string]interface{}{"category": map[string]interface{}{"id": id, "name": name, "count": 0}})
	case "/api/settings/telegram":
		if _, ok := body["bot_token"]; ok {
			t, _ := body["bot_token"].(string)
			t = strings.TrimSpace(t)
			if !isMaskedSecret(t) {
				if t != "" && !validBotToken(t) {
					errResp(w, 400, "机器人 Token 格式不对")
					return
				}
				s.setSetting("telegram_bot_token", t)
			}
		}
		if _, ok := body["chat_id"]; ok {
			c, _ := body["chat_id"].(string)
			s.setSetting("telegram_chat_id", strings.TrimSpace(c))
		}
		if err := s.save(); err != nil {
			errResp(w, 500, "保存数据失败")
			return
		}
		okResp(w, nil)
	case "/api/settings/preferences":
		if _, ok := body["festival_reminder"]; ok {
			b, _ := asBool(body["festival_reminder"])
			s.setSetting("pref_festival_reminder", map[bool]string{true: "1", false: "0"}[b])
		}
		if _, ok := body["term_reminder"]; ok {
			b, _ := asBool(body["term_reminder"])
			s.setSetting("pref_term_reminder", map[bool]string{true: "1", false: "0"}[b])
		}
		// 提醒时间模式：fixed=默认两次（前一天 20:00 + 当天 07:00），once=只在当天指定时间提醒一次
		if v, ok := body["festival_term_time_mode"].(string); ok {
			if v == "once" || v == "fixed" {
				s.setSetting("festival_term_time_mode", v)
			}
		}
		if v, ok := body["festival_term_time"].(string); ok {
			if timeRe.MatchString(v) {
				s.setSetting("festival_term_time", v)
			}
		}
		// 两次提醒的两个时间：前一天（默认 20:00）与当天（默认 07:00）
		if v, ok := body["festival_term_eve_time"].(string); ok {
			if timeRe.MatchString(v) {
				s.setSetting("festival_term_eve_time", v)
			}
		}
		if v, ok := body["festival_term_morning_time"].(string); ok {
			if timeRe.MatchString(v) {
				s.setSetting("festival_term_morning_time", v)
			}
		}
		if err := s.save(); err != nil {
			errResp(w, 500, "保存数据失败")
			return
		}
		okResp(w, nil)
	case "/api/settings/push":
		if ch, ok := body["channel"].(string); ok {
			if ch == "telegram" || ch == "dingtalk" || ch == "wechat" || ch == "bark" {
				s.setSetting("push_channel", ch)
			}
		}
		if tg, ok := body["telegram"].(map[string]interface{}); ok {
			if _, ok := tg["bot_token"]; ok {
				t, _ := tg["bot_token"].(string)
				t = strings.TrimSpace(t)
				if !isMaskedSecret(t) {
					if t != "" && !validBotToken(t) {
						errResp(w, 400, "机器人 Token 格式不对")
						return
					}
					s.setSetting("telegram_bot_token", t)
				}
			}
			if _, ok := tg["chat_id"]; ok {
				c, _ := tg["chat_id"].(string)
				s.setSetting("telegram_chat_id", strings.TrimSpace(c))
			}
			if _, ok := tg["proxy"]; ok {
				v, _ := tg["proxy"].(string)
				s.setSetting("telegram_proxy", strings.TrimSpace(v))
			}
		}
		if dt, ok := body["dingtalk"].(map[string]interface{}); ok {
			if _, ok := dt["webhook"]; ok {
				v, _ := dt["webhook"].(string)
				v = strings.TrimSpace(v)
				if !isMaskedSecret(v) {
					if v != "" && !validDingtalkWebhook(v) {
						errResp(w, 400, "钉钉 Webhook 必须是 https://oapi.dingtalk.com/robot/send 开头")
						return
					}
					s.setSetting("dingtalk_webhook", v)
				}
			}
			if _, ok := dt["secret"]; ok {
				v, _ := dt["secret"].(string)
				v = strings.TrimSpace(v)
				if !isMaskedSecret(v) {
					s.setSetting("dingtalk_secret", v)
				}
			}
		}
		if wc, ok := body["wechat"].(map[string]interface{}); ok {
			if _, ok := wc["sendkey"]; ok {
				v, _ := wc["sendkey"].(string)
				v = strings.TrimSpace(v)
				if !isMaskedSecret(v) {
					if v != "" && !validWechatSendKey(v) {
						errResp(w, 400, "Server酱 SendKey 格式不对")
						return
					}
					s.setSetting("wechat_sendkey", v)
				}
			}
		}
		if bk, ok := body["bark"].(map[string]interface{}); ok {
			if _, ok := bk["server"]; ok {
				v, _ := bk["server"].(string)
				v = normalizeBarkServer(v)
				if v != "" && !validBarkServer(v) {
					errResp(w, 400, "Bark 服务器地址不合法")
					return
				}
				s.setSetting("bark_server", v)
			}
			if _, ok := bk["sound"]; ok {
				v, _ := bk["sound"].(string)
				v = strings.TrimSpace(v)
				if !validBarkSound(v) {
					errResp(w, 400, "Bark 铃声不对")
					return
				}
				s.setSetting("bark_sound", v)
			}
			if _, ok := bk["key"]; ok {
				v, _ := bk["key"].(string)
				v = strings.TrimSpace(v)
				if v == "" {
					// 行全删了 = 清空
					s.setSetting("bark_key", "")
				} else {
					// 多行表单：掩码项按顺序保留已存 Key（删掉的行自然不出现），新 Key 追加。
					// 注意不能把单个掩码当“未改动”：存了 3 条、只剩 1 行掩码就是删了 2 条。
					if !validBarkKeysSubmitted(v) {
						errResp(w, 400, "Bark 设备 Key 格式不对")
						return
					}
					s.setSetting("bark_key", mergeBarkKeys(s.getSetting("bark_key"), v))
				}
			}
		}
		if err := s.save(); err != nil {
			errResp(w, 500, "保存数据失败")
			return
		}
		okResp(w, nil)
	default:
		errResp(w, 404, "不存在")
	}
}

func (s *Store) handlePut(w http.ResponseWriter, r *http.Request, p string) {
	// 改分类名：默认分类也能改名（id 不变，提醒不受影响）
	if strings.HasPrefix(p, "/api/reminder-categories/") {
		id := strings.TrimPrefix(p, "/api/reminder-categories/")
		body, ok := parseBody(w, r)
		if !ok {
			return
		}
		name, _ := body["name"].(string)
		name = strings.TrimSpace(name)
		if msg := validCategoryName(name); msg != "" {
			errResp(w, 400, msg)
			return
		}
		unlock := s.lock()
		defer unlock()
		cats := s.getCategories()
		idx := -1
		for i := range cats {
			if cats[i].ID == id {
				idx = i
				break
			}
		}
		if idx < 0 {
			errResp(w, 404, "分类不存在")
			return
		}
		for _, c := range cats {
			if c.ID != id && c.Name == name {
				errResp(w, 400, "已有同名分类")
				return
			}
		}
		cats[idx].Name = name
		s.saveCategories(cats)
		if err := s.save(); err != nil {
			errResp(w, 500, "保存数据失败")
			return
		}
		okResp(w, map[string]interface{}{"category": map[string]interface{}{"id": cats[idx].ID, "name": cats[idx].Name}})
		return
	}
	if !strings.HasPrefix(p, "/api/reminders/") {
		errResp(w, 404, "不存在")
		return
	}
	id, err := strconv.Atoi(strings.TrimPrefix(p, "/api/reminders/"))
	if err != nil {
		errResp(w, 404, "不存在")
		return
	}
	body, ok := parseBody(w, r)
	if !ok {
		return
	}
	unlock := s.lock()
	defer unlock()
	idx := -1
	for i := range s.Reminders {
		if s.Reminders[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		errResp(w, 404, "提醒不存在")
		return
	}
	if len(body) == 1 {
		if en, ok := body["enabled"]; ok {
			if b, ok2 := asBool(en); ok2 {
				s.Reminders[idx].Enabled = b
				if !b {
					s.cancelRetriesLocked(id, "提醒已关闭")
				}
				if err := s.save(); err != nil {
					errResp(w, 500, "保存数据失败")
					return
				}
				okResp(w, map[string]interface{}{"reminder": s.Reminders[idx].toJSON()})
				return
			}
		}
	}
	v, errMsg := validateReminder(body)
	if v == nil {
		errResp(w, 400, errMsg)
		return
	}
	v.ID = id
	v.Category = s.normalizeCategory(categoryFromBody(body))
	v.CreatedAt = s.Reminders[idx].CreatedAt
	s.Reminders[idx] = *v
	if !v.Enabled {
		s.cancelRetriesLocked(id, "提醒已关闭")
	}
	if err := s.save(); err != nil {
		errResp(w, 500, "保存数据失败")
		return
	}
	okResp(w, map[string]interface{}{"reminder": v.toJSON()})
}

func (s *Store) handleDelete(w http.ResponseWriter, r *http.Request, p string) {
	// 删分类：默认分类也能删；该分类下的提醒回到未分类（只在“全部”里显示），提醒本身不删
	if strings.HasPrefix(p, "/api/reminder-categories/") {
		id := strings.TrimPrefix(p, "/api/reminder-categories/")
		if id == "" {
			errResp(w, 400, "分类不存在")
			return
		}
		unlock := s.lock()
		defer unlock()
		if msg := s.deleteCategoryLocked(id); msg != "" {
			errResp(w, 404, msg)
			return
		}
		if err := s.save(); err != nil {
			errResp(w, 500, "保存数据失败")
			return
		}
		okResp(w, nil)
		return
	}
	if !strings.HasPrefix(p, "/api/reminders/") {
		errResp(w, 404, "不存在")
		return
	}
	id, err := strconv.Atoi(strings.TrimPrefix(p, "/api/reminders/"))
	if err != nil {
		errResp(w, 404, "不存在")
		return
	}
	unlock := s.lock()
	defer unlock()
	idx := -1
	for i := range s.Reminders {
		if s.Reminders[i].ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		errResp(w, 404, "提醒不存在")
		return
	}
	s.Reminders = append(s.Reminders[:idx], s.Reminders[idx+1:]...)
	s.cancelRetriesLocked(id, "提醒已删除")
	var kept []SentEntry
	for _, e := range s.SentLog {
		if e.ReminderID != id {
			kept = append(kept, e)
		}
	}
	s.SentLog = kept
	if err := s.save(); err != nil {
		errResp(w, 500, "保存数据失败")
		return
	}
	okResp(w, nil)
}

func (s *Store) cancelRetriesLocked(reminderID int, reason string) {
	nowS := isoSec(nowBj())
	for i := range s.PushLog {
		if s.PushLog[i].ReminderID == reminderID && s.PushLog[i].Status == "retrying" {
			s.PushLog[i].Status = "failed"
			s.PushLog[i].LastError = reason
			s.PushLog[i].NextTryAt = nil
			s.PushLog[i].UpdatedAt = nowS
		}
	}
}
