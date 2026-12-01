package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
)

type Reminder struct {
	ID        int     `json:"id"`
	Title     string  `json:"title"`
	Rtype     string  `json:"type"`
	Rtime     string  `json:"time"`
	Weekday   *int    `json:"weekday"`
	Day       *int    `json:"day"`
	Month     *int    `json:"month"`
	Rdate     *string `json:"date"`
	Advance   string  `json:"advance"`
	MonthEnd  bool    `json:"month_end"`
	Lunar     bool    `json:"lunar"` // 每年提醒时：true=Month/Day 为农历月日，false=公历月日
	Enabled   bool    `json:"enabled"`
	CreatedAt string  `json:"created_at"`
}

func (r *Reminder) toJSON() map[string]interface{} {
	return map[string]interface{}{
		"id": r.ID, "title": r.Title, "type": r.Rtype, "time": r.Rtime,
		"weekday": r.Weekday, "day": r.Day, "month": r.Month,
		"date": r.Rdate, "advance": r.Advance,
		"month_end": r.MonthEnd, "lunar": r.Lunar, "enabled": r.Enabled,
		"created_at": r.CreatedAt,
	}
}

type SentEntry struct {
	ReminderID int    `json:"reminder_id"`
	FireKey    string `json:"fire_key"`
	SentAt     string `json:"sent_at"`
}

type PushEntry struct {
	ID         int     `json:"id"`
	ReminderID int     `json:"reminder_id"`
	FireKey    string  `json:"fire_key"`
	Title      string  `json:"title"`
	Kind       string  `json:"kind"`
	Text       string  `json:"text"`
	Status     string  `json:"status"` // sent | retrying | failed
	Attempts   int     `json:"attempts"`
	LastError  string  `json:"last_error"`
	NextTryAt  *string `json:"next_try_at"`
	CreatedAt  string  `json:"created_at"`
	UpdatedAt  string  `json:"updated_at"`
}

type Store struct {
	Reminders      []Reminder        `json:"reminders"`
	Settings       map[string]string `json:"settings"`
	SentLog        []SentEntry       `json:"sent_log"`
	PushLog        []PushEntry       `json:"push_log"`
	NextReminderID int               `json:"next_reminder_id"`
	NextPushLogID  int               `json:"next_push_log_id"`

	mu       sync.Mutex
	dataDir  string
	filePath string
	bakPath  string
}

const (
	maxSentLog = 2000
	maxPushLog = 1000
)

func newStore(dataDir string) *Store {
	s := &Store{
		Settings:       map[string]string{},
		filePath:       filepath.Join(dataDir, "data.json"),
		bakPath:        filepath.Join(dataDir, "data.json.bak"),
		dataDir:        dataDir,
		NextReminderID: 1,
		NextPushLogID:  1,
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		log.Fatalf("[store] mkdir %s: %v", dataDir, err)
	}
	s.load()
	return s
}

func (s *Store) load() {
	b, err := os.ReadFile(s.filePath)
	if err != nil {
		if os.IsNotExist(err) {
			// 全新安装，无数据文件，从空开始
			if bb, err2 := os.ReadFile(s.bakPath); err2 == nil {
				if err := json.Unmarshal(bb, s); err == nil {
					log.Printf("[store] 已从备份 %s 恢复", s.bakPath)
					s.ensureDefaults()
					return
				}
				log.Printf("[store] 备份也损坏，从空开始")
			}
			return
		}
		// 主文件存在但读不了（多半是权限/归属问题），先试备份
		log.Printf("[store] read %s: %v，尝试备份", s.filePath, err)
		if bb, err2 := os.ReadFile(s.bakPath); err2 == nil {
			if err := json.Unmarshal(bb, s); err == nil {
				log.Printf("[store] 已从备份 %s 恢复", s.bakPath)
				s.ensureDefaults()
				return
			}
			log.Printf("[store] 备份也损坏")
		}
		// 主文件与备份都存在但都读不了，拒绝空启动，避免静默丢数据
		log.Fatalf("[store] 数据文件存在但无法读取（主：%v），请检查文件归属与权限，拒绝空启动", err)
	}
	if err := json.Unmarshal(b, s); err != nil {
		log.Printf("[store] %s 解析失败（%v），尝试备份", s.filePath, err)
		if bb, err2 := os.ReadFile(s.bakPath); err2 == nil {
			if err := json.Unmarshal(bb, s); err == nil {
				log.Printf("[store] 已从备份 %s 恢复", s.bakPath)
				s.ensureDefaults()
				return
			}
		}
		log.Printf("[store] 备份也损坏，从空开始")
		*s = *newStoreEmpty(s.dataDir)
		return
	}
	s.ensureDefaults()
}

func (s *Store) ensureDefaults() {
	if s.Settings == nil {
		s.Settings = map[string]string{}
	}
	if s.NextReminderID < 1 {
		s.NextReminderID = 1
	}
	if s.NextPushLogID < 1 {
		s.NextPushLogID = 1
	}
}

func newStoreEmpty(dataDir string) *Store {
	return &Store{
		Settings:       map[string]string{},
		filePath:       filepath.Join(dataDir, "data.json"),
		bakPath:        filepath.Join(dataDir, "data.json.bak"),
		dataDir:        dataDir,
		NextReminderID: 1,
		NextPushLogID:  1,
	}
}

// save 原子写盘（0600 权限，保护明文密钥）。调用方须持有 s.mu。
func (s *Store) save() error {
	if len(s.SentLog) > maxSentLog {
		s.SentLog = s.SentLog[len(s.SentLog)-maxSentLog:]
	}
	if len(s.PushLog) > maxPushLog {
		s.PushLog = s.PushLog[len(s.PushLog)-maxPushLog:]
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		log.Printf("[store] marshal: %v", err)
		return err
	}
	tmp := s.filePath + ".tmp"
	if err := os.WriteFile(tmp, b, 0600); err != nil {
		log.Printf("[store] 写临时文件: %v", err)
		return err
	}
	if f, err := os.Open(tmp); err == nil {
		_ = f.Sync()
		f.Close()
	}
	// 先把旧主文件拷贝成备份，再原子 rename 覆盖主文件，避免中途崩溃丢失主文件
	if old, err := os.ReadFile(s.filePath); err == nil {
		_ = os.WriteFile(s.bakPath, old, 0600)
	}
	if err := os.Rename(tmp, s.filePath); err != nil {
		log.Printf("[store] 改名: %v", err)
		return err
	}
	if d, err := os.Open(s.dataDir); err == nil {
		_ = d.Sync()
		d.Close()
	}
	return nil
}

func (s *Store) lock() func() { s.mu.Lock(); return func() { s.mu.Unlock() } }

func (s *Store) getSetting(key string) string {
	if v, ok := s.Settings[key]; ok {
		return v
	}
	return ""
}

func (s *Store) setSetting(key, value string) {
	s.Settings[key] = value
}

func (s *Store) getPref(key string, def bool) bool {
	v, ok := s.Settings[key]
	if !ok || v == "" {
		return def
	}
	return v == "1"
}
