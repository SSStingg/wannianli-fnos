package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ---------- Bark：用本地假服务器验请求形态与响应解析 ----------

func TestBarkSend(t *testing.T) {
	var gotBody map[string]string
	var gotPath, gotCT string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotCT = r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"code":200,"message":"success","timestamp":1796120931}`)
	}))
	defer srv.Close()

	ok, errMsg := barkSend(srv.URL, "testkey123", "【万年历提醒】\n内容：妈妈生日\n时间：2026/02/17 09:00", "")
	if !ok {
		t.Fatalf("barkSend 应成功，实际失败：%s", errMsg)
	}
	if gotPath != "/push" {
		t.Errorf("请求路径应为 /push，实际 %s", gotPath)
	}
	if !strings.HasPrefix(gotCT, "application/json") {
		t.Errorf("Content-Type 应为 application/json，实际 %s", gotCT)
	}
	if gotBody["device_key"] != "testkey123" {
		t.Errorf("device_key 应为 testkey123，实际 %q", gotBody["device_key"])
	}
	if gotBody["title"] != "万年历提醒" {
		t.Errorf("title 应为 万年历提醒，实际 %q", gotBody["title"])
	}
	// 正文开头的【万年历提醒】应被剥掉，不与 title 重复
	if gotBody["body"] != "内容：妈妈生日\n时间：2026/02/17 09:00" {
		t.Errorf("body 不应含【万年历提醒】前缀，实际 %q", gotBody["body"])
	}

	// 失败响应：真实 Bark 对非法 Key 返回 HTTP 400 + JSON message，必须透出 message 而非笼统 HTTP 400
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"code":400,"message":"failed to get device token","timestamp":1}`)
	}))
	defer srv2.Close()
	ok, errMsg = barkSend(srv2.URL, "badkey", "测试", "")
	if ok {
		t.Errorf("code=400 时 barkSend 应失败")
	}
	if !strings.Contains(errMsg, "failed to get device token") {
		t.Errorf("错误信息应带服务端 message，实际 %q", errMsg)
	}

	// 未配 key、非法 key、非法服务器
	if ok, _ := barkSend("", "", "x", ""); ok {
		t.Errorf("空 key 应失败")
	}
	if ok, _ := barkSend("", "bad key!", "x", ""); ok {
		t.Errorf("含空格的 key 应失败")
	}
	if ok, _ := barkSend("ftp://example.com", "goodkey", "x", ""); ok {
		t.Errorf("ftp 服务器应失败")
	}
	// 默认服务器：空 server 应走 https://api.day.app（用假 key 验不到 200，但不应报地址错）
	_, errMsg = barkSend("", "invalid-key-for-test", "x", "")
	if strings.Contains(errMsg, "服务器地址") {
		t.Errorf("空 server 应默认官方地址，不应报地址错：%s", errMsg)
	}
}

// ---------- 农历提醒：validateReminder ----------

func TestValidateReminderLunar(t *testing.T) {
	// 农历 12 月 30 日合法
	r, msg := validateReminder(map[string]interface{}{"title": "生日", "type": "yearly", "time": "09:00", "month": float64(12), "day": float64(30), "lunar": true})
	if r == nil {
		t.Fatalf("农历 12 月 30 日应合法：%s", msg)
	}
	if !r.Lunar {
		t.Errorf("r.Lunar 应为 true")
	}
	// 农历没有 31 号
	if r, msg := validateReminder(map[string]interface{}{"title": "生日", "type": "yearly", "time": "09:00", "month": float64(1), "day": float64(31), "lunar": true}); r != nil {
		t.Errorf("农历 1 月 31 日应被拒，实际通过")
	} else if !strings.Contains(msg, "30") {
		t.Errorf("拒因应提 30 天，实际 %q", msg)
	}
	// 公历 2 月 30 日仍被拒（非农历路径）
	if r, _ := validateReminder(map[string]interface{}{"title": "x", "type": "yearly", "time": "09:00", "month": float64(2), "day": float64(30)}); r != nil {
		t.Errorf("公历 2 月 30 日应被拒")
	}
	// 公历 2 月 29 日仍合法（闰年）
	if r, msg := validateReminder(map[string]interface{}{"title": "x", "type": "yearly", "time": "09:00", "month": float64(2), "day": float64(29)}); r == nil {
		t.Errorf("公历 2 月 29 日应合法：%s", msg)
	}
	// lunar 字段缺失时默认为公历
	r, _ = validateReminder(map[string]interface{}{"title": "x", "type": "yearly", "time": "09:00", "month": float64(3), "day": float64(15)})
	if r.Lunar {
		t.Errorf("未传 lunar 时应默认为公历")
	}
}

// ---------- 农历提醒：matches + 推送文本 ----------

func TestMatchesLunarReminder(t *testing.T) {
	mk := func(lunar bool, month, day int) *Reminder {
		return &Reminder{Title: "生日", Rtype: "yearly", Rtime: "09:00", Month: &month, Day: &day, Lunar: lunar, Enabled: true}
	}
	// 农历八月十五 2026-09-25
	r := mk(true, 8, 15)
	if !matches(r, dstr(2026, 9, 25)) {
		t.Errorf("农历八月十五 应在 2026-09-25 匹配")
	}
	if matches(r, dstr(2026, 9, 24)) || matches(r, dstr(2026, 9, 26)) {
		t.Errorf("农历八月十五 不应在前后一天匹配")
	}
	// 同月日、公历模式：2026-09-25 是公历 9 月 25 日，也会匹配公历提醒（两者独立）
	rg := mk(false, 9, 25)
	if !matches(rg, dstr(2026, 9, 25)) {
		t.Errorf("公历 9 月 25 日应在 2026-09-25 匹配")
	}
	// 农历正月初一 2027-02-06，不在 2026 年触发
	if matches(mk(true, 1, 1), dstr(2026, 2, 6)) {
		t.Errorf("农历正月初一 不应在 2026-02-06 匹配")
	}
	if !matches(mk(true, 1, 1), dstr(2027, 2, 6)) {
		t.Errorf("农历正月初一 应在 2027-02-06 匹配")
	}
}

// ---------- 农历提醒：端到端 checkDue（写盘 + 推送记录） ----------

func TestCheckDueLunarEndToEnd(t *testing.T) {
	dir := t.TempDir()
	// 假 Bark 服务器：收一次推就记下来
	var pushed []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]string
		_ = json.NewDecoder(r.Body).Decode(&b)
		pushed = append(pushed, b["body"])
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"code":200,"message":"success","timestamp":1}`)
	}))
	defer srv.Close()

	s := newStore(dir)
	s.Settings["push_channel"] = "bark"
	s.Settings["bark_server"] = srv.URL
	s.Settings["bark_key"] = "testkey"
	m, d := 8, 15
	s.Reminders = append(s.Reminders, Reminder{ID: 1, Title: "中秋聚餐", Rtype: "yearly", Rtime: "09:00", Month: &m, Day: &d, Lunar: true, Enabled: true})
	_ = s.save()

	// 2026-09-25 09:00（中秋当天）：应推 2 条——农历提醒 09:00 + 节日提醒 07:00（2 小时窗口内）
	now := time.Date(2026, 9, 25, 9, 0, 0, 0, time.UTC)
	sent := s.checkDueAt(now)
	if sent != 2 {
		t.Fatalf("中秋当天应推 2 条（提醒+节日），实际 %d 条", sent)
	}
	if len(pushed) != 2 {
		t.Fatalf("Bark 应收到 2 条，实际 %d 条", len(pushed))
	}
	var remText string
	for _, b := range pushed {
		if strings.Contains(b, "中秋聚餐") {
			remText = b
		}
	}
	if remText == "" {
		t.Fatalf("Bark 收到的 2 条里应有农历提醒，实际 %q", pushed)
	}
	if !strings.Contains(remText, "2026/09/25") || !strings.Contains(remText, "农历八月十五") {
		t.Errorf("提醒文本应含公历日期/农历八月十五，实际 %q", remText)
	}
	// 同一天再跑一次：不应重复推
	if sent := s.checkDueAt(now); sent != 0 {
		t.Errorf("同一天重复跑应推 0 条，实际 %d", sent)
	}
	// 前一天 09:00：不应推
	if sent := s.checkDueAt(time.Date(2026, 9, 24, 9, 0, 0, 0, time.UTC)); sent != 0 {
		t.Errorf("前一天应推 0 条，实际 %d", sent)
	}
	// 数据落盘：提醒与推送记录都在
	b, _ := os.ReadFile(filepath.Join(dir, "data.json"))
	if !strings.Contains(string(b), "中秋聚餐") || !strings.Contains(string(b), `"lunar": true`) {
		t.Errorf("data.json 应含农历提醒，实际缺失")
	}
}

// checkDueAt：测试用 now 注入，调生产同一条 checkDueWithNow。
func (s *Store) checkDueAt(now time.Time) int { return s.checkDueWithNow(now) }
func TestNormalizeBarkServer(t *testing.T) {
	cases := []struct {
		in, want string
		valid    bool
	}{
		{"api.day.app", "https://api.day.app", true},
		{"https://api.day.app", "https://api.day.app", true},
		{"http://192.168.1.10:8080", "http://192.168.1.10:8080", true},
		{"192.168.1.10:8080", "https://192.168.1.10:8080", true},
		{"  api.day.app/  ", "https://api.day.app/", true},
		{"", "", false},
		{"://bad", "://bad", false},
		{"https://", "https://", false},
	}
	for _, c := range cases {
		if got := normalizeBarkServer(c.in); got != c.want {
			t.Errorf("normalizeBarkServer(%q) = %q, want %q", c.in, got, c.want)
		}
		if got := validBarkServer(c.in); got != c.valid {
			t.Errorf("validBarkServer(%q) = %v, want %v", c.in, got, c.valid)
		}
	}
	// 裸域名真实走 barkSend：应打到 https://api.day.app，假 Key 返回服务端原报错
	ok, msg := barkSend("api.day.app", "test-invalid-key-12345", "hello", "")
	if ok || !strings.Contains(msg, "failed to get device token") {
		t.Errorf("barkSend bare domain: ok=%v msg=%q", ok, msg)
	}
}
func TestParseBarkKeys(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"key1", []string{"key1"}},
		{"key1,key2,key3", []string{"key1", "key2", "key3"}},
		{"key1, key2 ,key3", []string{"key1", "key2", "key3"}},
		{"key1\nkey2\nkey3", []string{"key1", "key2", "key3"}},
		{"key1 key2", []string{"key1", "key2"}},
		{"key1,key1,key2", []string{"key1", "key2"}},
		{"", nil},
		{" , , ", nil},
	}
	for _, c := range cases {
		got := parseBarkKeys(c.in)
		if len(got) != len(c.want) {
			t.Errorf("parseBarkKeys(%q) = %v, want %v", c.in, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("parseBarkKeys(%q) = %v, want %v", c.in, got, c.want)
			}
		}
	}
	// 多个 Key 只要其中一个格式不对就整体拒绝
	if validBarkKey("goodkey1,bad key!") {
		t.Errorf("validBarkKey 应拒绝含非法字符的 Key")
	}
	if !validBarkKey("goodkey1,goodkey2") {
		t.Errorf("validBarkKey 应接受多个合法 Key")
	}
}

// 多个 Key 时请求体须用 device_keys 数组；单个 Key 仍用 device_key（已测过的形态不变）
func TestBarkSendMultiKey(t *testing.T) {
	var gotBody map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"code":200,"message":"success","timestamp":1}`)
	}))
	defer srv.Close()

	ok, errMsg := barkSend(srv.URL, "keyA,keyB,keyC", "【万年历提醒】\n内容：测试", "")
	if !ok {
		t.Fatalf("barkSend 多 Key 应成功，实际失败：%s", errMsg)
	}
	if _, hasSingle := gotBody["device_key"]; hasSingle {
		t.Errorf("多 Key 时不应出现 device_key，实际 %v", gotBody)
	}
	arr, ok := gotBody["device_keys"].([]interface{})
	if !ok || len(arr) != 3 || arr[0] != "keyA" || arr[1] != "keyB" || arr[2] != "keyC" {
		t.Errorf("device_keys 应为 [keyA keyB keyC]，实际 %v", gotBody["device_keys"])
	}

	// 重复 Key 去重后只发一次
	gotBody = nil
	ok, errMsg = barkSend(srv.URL, "keyA,keyA", "测试", "")
	if !ok {
		t.Fatalf("barkSend 去重后应成功，实际失败：%s", errMsg)
	}
	if _, hasSingle := gotBody["device_key"]; !hasSingle || gotBody["device_key"] != "keyA" {
		t.Errorf("去重后剩 1 个 Key 应走 device_key=keyA，实际 %v", gotBody)
	}
}

// 多行表单合并：掩码项按顺序保留已存 Key，删掉的行自然不出现，新 Key 追加
func TestMergeBarkKeys(t *testing.T) {
	mask := "***********"
	cases := []struct {
		stored, submitted, want string
	}{
		{"k1,k2", mask + "," + mask, "k1,k2"},               // 未改动
		{"k1,k2", mask + ",k3", "k1,k3"},                    // 删第 2 行，加 1 个
		{"k1,k2", mask, "k1"},                               // 只删第 2 行
		{"k1,k2", "k3", "k3"},                               // 全部换掉
		{"k1,k2", "", "k1,k2"},                              // 未提交
		{"", "k1,k2", "k1,k2"},                              // 首次填写
		{"k1,k2", mask + "," + mask + ",k3,k3", "k1,k2,k3"}, // 去重
		{"k1", mask + "," + mask, "k1"},                     // 掩码比已存多，多的忽略
	}
	for _, c := range cases {
		if got := mergeBarkKeys(c.stored, c.submitted); got != c.want {
			t.Errorf("mergeBarkKeys(%q,%q) = %q, want %q", c.stored, c.submitted, got, c.want)
		}
	}
	if validBarkKeysSubmitted("k1,bad key!") {
		t.Errorf("validBarkKeysSubmitted 应拒绝含非法字符的 Key")
	}
	if !validBarkKeysSubmitted(mask + ",k1") {
		t.Errorf("validBarkKeysSubmitted 应接受掩码+新 Key")
	}
	if validBarkKeysSubmitted("") || validBarkKeysSubmitted(" , ") {
		t.Errorf("validBarkKeysSubmitted 应拒绝空串")
	}
}

// 超过 10 个 Key 时官方服务器单次请求只接 10 个：12 个 Key 应分 2 次发（10+2）
func TestBarkSendBatching(t *testing.T) {
	var bodies []map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]interface{}
		_ = json.NewDecoder(r.Body).Decode(&b)
		bodies = append(bodies, b)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"code":200,"message":"success","timestamp":1}`)
	}))
	defer srv.Close()

	keys := make([]string, 12)
	for i := range keys {
		keys[i] = fmt.Sprintf("key%02d", i+1)
	}
	ok, errMsg := barkSend(srv.URL, strings.Join(keys, ","), "测试", "")
	if !ok {
		t.Fatalf("barkSend 12 个 Key 应成功，实际失败：%s", errMsg)
	}
	if len(bodies) != 2 {
		t.Fatalf("12 个 Key 应发 2 次请求，实际 %d 次", len(bodies))
	}
	if arr, _ := bodies[0]["device_keys"].([]interface{}); len(arr) != 10 {
		t.Errorf("第 1 批应为 10 个 Key，实际 %d 个", len(arr))
	}
	if arr, _ := bodies[1]["device_keys"].([]interface{}); len(arr) != 2 || arr[0] != "key11" || arr[1] != "key12" {
		t.Errorf("第 2 批应为 [key11 key12]，实际 %v", bodies[1]["device_keys"])
	}
}

// Bark 铃声：指定时 payload 带 sound，不指定时不带；非法铃声直接拒绝
func TestBarkSound(t *testing.T) {
	var gotBody map[string]interface{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"code":200,"message":"success","timestamp":1}`)
	}))
	defer srv.Close()

	if ok, errMsg := barkSend(srv.URL, "key1", "测试", "alarm"); !ok {
		t.Fatalf("barkSend 带铃声应成功：%s", errMsg)
	}
	if gotBody["sound"] != "alarm" {
		t.Errorf("sound 应为 alarm，实际 %v", gotBody["sound"])
	}
	gotBody = nil
	if ok, errMsg := barkSend(srv.URL, "key1", "测试", ""); !ok {
		t.Fatalf("barkSend 不带铃声应成功：%s", errMsg)
	}
	if _, has := gotBody["sound"]; has {
		t.Errorf("不指定铃声时不应发 sound 字段，实际 %v", gotBody)
	}
	if ok, _ := barkSend(srv.URL, "key1", "测试", "not-a-sound"); ok {
		t.Errorf("非法铃声应失败")
	}
	if !validBarkSound("") || !validBarkSound("calypso") || validBarkSound("xxx") {
		t.Errorf("validBarkSound 判断不对")
	}
}

// 提醒分类：默认四类、新建/改名/删除、删分类时提醒回默认、旧数据无分类字段
func TestReminderCategories(t *testing.T) {
	dir := t.TempDir()
	s := newStore(dir)

	cats := s.getCategories()
	if len(cats) != 4 || cats[0].ID != "default" || cats[1].Name != "生日/纪念日" {
		t.Fatalf("默认分类应为 4 类，实际 %+v", cats)
	}
	if !s.categoryExists("birthday") || !s.categoryExists("") || s.categoryExists("nope") {
		t.Errorf("categoryExists 判断不对")
	}
	if got := s.normalizeCategory("nope"); got != "" {
		t.Errorf("不存在的分类应归默认，实际 %q", got)
	}

	// 新建自定义分类并给提醒挂上
	cats = append(cats, Category{ID: "c1", Name: "工作"})
	s.saveCategories(cats)
	s.Reminders = append(s.Reminders, Reminder{ID: 1, Title: "交报告", Category: "c1", Rtype: "daily", Rtime: "09:00", Enabled: true})
	s.Reminders = append(s.Reminders, Reminder{ID: 2, Title: "旧提醒", Rtype: "daily", Rtime: "09:00", Enabled: true})
	if err := s.save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	// 重读：分类与提醒都在，旧提醒（无分类）仍是默认
	s2 := newStore(dir)
	if len(s2.getCategories()) != 5 {
		t.Fatalf("重读后分类应为 5 个，实际 %d", len(s2.getCategories()))
	}
	if s2.Reminders[0].Category != "c1" || s2.Reminders[1].Category != "" {
		t.Errorf("重读后提醒分类不对：%+v", s2.Reminders)
	}
	// 删分类：该分类下的提醒回默认
	cats = s2.getCategories()
	cats = cats[:len(cats)-1]
	s2.saveCategories(cats)
	for i := range s2.Reminders {
		if s2.Reminders[i].Category == "c1" {
			s2.Reminders[i].Category = ""
		}
	}
	if err := s2.save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	s3 := newStore(dir)
	if len(s3.getCategories()) != 4 {
		t.Errorf("删分类后应剩 4 类，实际 %d", len(s3.getCategories()))
	}
	if s3.Reminders[0].Category != "" {
		t.Errorf("删分类后提醒应回未分类，实际 %q", s3.Reminders[0].Category)
	}
	// 默认分类也能删：挂在默认分类下的提醒回到未分类，默认分类不再出现
	s3.Reminders = append(s3.Reminders, Reminder{ID: 3, Title: "默认分类里的", Category: "default", Rtype: "daily", Rtime: "09:00", Enabled: true})
	if msg := s3.deleteCategoryLocked("default"); msg != "" {
		t.Fatalf("删默认分类应成功：%s", msg)
	}
	if err := s3.save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	s4 := newStore(dir)
	for _, c := range s4.getCategories() {
		if c.ID == "default" {
			t.Errorf("默认分类删掉后不应再出现")
		}
	}
	if s4.Reminders[2].Category != "" {
		t.Errorf("删默认分类后提醒应回未分类，实际 %q", s4.Reminders[2].Category)
	}
	// 分类全删光：列表保持空，不再补默认分类，未分类提醒只在“全部”里
	for _, c := range append([]Category{}, s4.getCategories()...) {
		if msg := s4.deleteCategoryLocked(c.ID); msg != "" {
			t.Fatalf("删分类 %s 应成功：%s", c.ID, msg)
		}
	}
	if err := s4.save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	s5 := newStore(dir)
	if len(s5.getCategories()) != 0 {
		t.Errorf("分类全删后应剩 0 类，实际 %+v", s5.getCategories())
	}
}

// 节日/节气提醒时间模式：once 只在当天指定时间推一次；fixed 默认两次（前一天 20:00 + 当天 07:00）。
func TestFestivalTermOnceMode(t *testing.T) {
	newBarkStore := func(dir string, pushed *[]string) *Store {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var b map[string]string
			_ = json.NewDecoder(r.Body).Decode(&b)
			*pushed = append(*pushed, b["body"])
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"code":200,"message":"success","timestamp":1}`)
		}))
		t.Cleanup(srv.Close)
		s := newStore(dir)
		s.Settings["push_channel"] = "bark"
		s.Settings["bark_server"] = srv.URL
		s.Settings["bark_key"] = "testkey"
		_ = s.save()
		return s
	}

	// once 模式：大雪当天（2026-12-07）09:30 应推 1 条，文案是新格式
	var pushed []string
	s := newBarkStore(t.TempDir(), &pushed)
	s.Settings["festival_term_time_mode"] = "once"
	s.Settings["festival_term_time"] = "09:00"
	_ = s.save()
	if sent := s.checkDueAt(time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)); sent != 1 {
		t.Fatalf("once 模式大雪当天 09:30 应推 1 条，实际 %d 条", sent)
	}
	if len(pushed) != 1 || !strings.Contains(pushed[0], "今天是【二十四节气】中的【大雪】") || !strings.Contains(pushed[0], "📌 习俗：") {
		t.Fatalf("推送文案应为大雪节气新格式，实际 %q", pushed)
	}
	// 同一天再跑一次：不应重复推
	if sent := s.checkDueAt(time.Date(2026, 12, 7, 9, 30, 0, 0, time.UTC)); sent != 0 {
		t.Errorf("同一天重复跑应推 0 条，实际 %d", sent)
	}
	// once 模式 07:30：没有早上 07:00 那一次，应推 0 条
	s2 := newBarkStore(t.TempDir(), &[]string{})
	s2.Settings["festival_term_time_mode"] = "once"
	s2.Settings["festival_term_time"] = "09:00"
	_ = s2.save()
	if sent := s2.checkDueAt(time.Date(2026, 12, 7, 7, 30, 0, 0, time.UTC)); sent != 0 {
		t.Errorf("once 模式大雪当天 07:30 应推 0 条，实际 %d", sent)
	}
	// fixed 模式（默认）：大雪当天 07:30 应推早上那 1 条
	s3 := newBarkStore(t.TempDir(), &[]string{})
	if sent := s3.checkDueAt(time.Date(2026, 12, 7, 7, 30, 0, 0, time.UTC)); sent != 1 {
		t.Errorf("fixed 模式大雪当天 07:30 应推 1 条，实际 %d", sent)
	}
	// fixed 模式：前一天 20:30 应推前一天晚上那 1 条（明天是……）
	s4 := newBarkStore(t.TempDir(), &[]string{})
	if sent := s4.checkDueAt(time.Date(2026, 12, 6, 20, 30, 0, 0, time.UTC)); sent != 1 {
		t.Errorf("fixed 模式大雪前一天 20:30 应推 1 条，实际 %d", sent)
	}
}

// 两次提醒的两个时间都能改：前一天 19:00、当天 08:00 时，
// 前一天 19:30 推前一天那条，当天 08:30 推当天那条，当天 07:30 不推。
func TestFestivalTermCustomTimes(t *testing.T) {
	var pushed []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]string
		_ = json.NewDecoder(r.Body).Decode(&b)
		pushed = append(pushed, b["body"])
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"code":200,"message":"success","timestamp":1}`)
	}))
	defer srv.Close()

	s := newStore(t.TempDir())
	s.Settings["push_channel"] = "bark"
	s.Settings["bark_server"] = srv.URL
	s.Settings["bark_key"] = "testkey"
	s.Settings["festival_term_eve_time"] = "19:00"
	s.Settings["festival_term_morning_time"] = "08:00"
	_ = s.save()

	if sent := s.checkDueAt(time.Date(2026, 12, 6, 19, 30, 0, 0, time.UTC)); sent != 1 {
		t.Fatalf("前一天 19:30 应推前一天那 1 条，实际 %d 条", sent)
	}
	if !strings.Contains(pushed[0], "明天是【二十四节气】中的【大雪】") {
		t.Fatalf("前一天文案应为“明天是……大雪”，实际 %q", pushed[0])
	}
	if sent := s.checkDueAt(time.Date(2026, 12, 7, 8, 30, 0, 0, time.UTC)); sent != 1 {
		t.Fatalf("当天 08:30 应推当天那 1 条，实际 %d 条", sent)
	}
	// 当天 07:30：早上那次改到 08:00 了，应推 0 条
	s2 := newStore(t.TempDir())
	s2.Settings["push_channel"] = "bark"
	s2.Settings["bark_server"] = srv.URL
	s2.Settings["bark_key"] = "testkey"
	s2.Settings["festival_term_eve_time"] = "19:00"
	s2.Settings["festival_term_morning_time"] = "08:00"
	_ = s2.save()
	if sent := s2.checkDueAt(time.Date(2026, 12, 7, 7, 30, 0, 0, time.UTC)); sent != 0 {
		t.Errorf("当天 07:30 应推 0 条（早上已改到 08:00），实际 %d", sent)
	}
}
