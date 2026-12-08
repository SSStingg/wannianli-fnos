package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/proxy"
)

const maxRespBytes = 64 << 10 // 64KB

var (
	botTokenRe = regexp.MustCompile(`^[0-9]+:[A-Za-z0-9_-]+$`)
	sendKeyRe  = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

	httpClient = &http.Client{
		Timeout: 15 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
)

// Bark 内置铃声（官方文档 bark.day.app/#/tutorial）：不传 sound 用系统默认提示音。
var barkSounds = []string{
	"alarm", "anticipate", "bell", "birdsong", "bloom", "calypso", "chime", "choo",
	"descent", "electronic", "fanfare", "glass", "gotosleep", "healthnotification",
	"horn", "ladder", "mailsent", "minuet", "multiwayinvitation", "newmail", "newsflash",
	"noir", "paymentsuccess", "shake", "sherwoodforest", "silence", "spell", "suspense",
	"telegraph", "tiptoes", "typewriters", "update",
}

func validBarkSound(s string) bool {
	if s == "" {
		return true // 空 = 默认提示音
	}
	for _, v := range barkSounds {
		if v == s {
			return true
		}
	}
	return false
}

func validBotToken(tok string) bool {
	return botTokenRe.MatchString(tok)
}

func validWechatSendKey(key string) bool {
	return sendKeyRe.MatchString(key)
}

func validDingtalkWebhook(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Scheme, "https") &&
		strings.EqualFold(u.Hostname(), "oapi.dingtalk.com") &&
		u.Path == "/robot/send"
}

// Bark：服务器地址可自填（默认 https://api.day.app），须为 http(s) 地址；
// 设备 Key 为 Bark App 内显示的推送 Key（字母数字及 _-）。
// 用户常只填域名不写协议：normalizeBarkServer 在无协议时默认补 https://。
func normalizeBarkServer(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	return s
}

func validBarkServer(raw string) bool {
	u, err := url.Parse(normalizeBarkServer(raw))
	if err != nil {
		return false
	}
	return (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) &&
		u.Hostname() != ""
}

func validBarkKey(raw string) bool {
	keys := parseBarkKeys(raw)
	if len(keys) == 0 {
		return false
	}
	for _, k := range keys {
		if !sendKeyRe.MatchString(k) {
			return false
		}
	}
	return true
}

// parseBarkKeys：Bark 设备 Key 支持多个，逗号/空白/换行分隔；去重、保序。
// 一条提醒可同时推给多人，barkSend 用 device_keys 数组一次发完。
func parseBarkKeys(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t'
	})
	seen := map[string]bool{}
	var out []string
	for _, p := range parts {
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

// validBarkKeysSubmitted：表单提交的 Bark Key 串：每项须是掩码（表示保留已存的 Key）
// 或合法 Key；至少一项。掩码项由 mergeBarkKeys 按顺序对应回已存的 Key。
func validBarkKeysSubmitted(raw string) bool {
	items := parseBarkKeys(raw)
	if len(items) == 0 {
		return false
	}
	for _, it := range items {
		if isMaskedSecret(it) {
			continue
		}
		if !sendKeyRe.MatchString(it) {
			return false
		}
	}
	return true
}

// splitBarkKeysRaw：只切分不去重。掩码项是位置占位符，两个掩码表示保留两条
// 已存 Key，不能像普通 Key 那样去重（parseBarkKeys 会把它们并成一个）。
func splitBarkKeysRaw(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t'
	})
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// mergeBarkKeys：把表单提交的 Key 串合并进已存的 Key：掩码项按顺序保留已存的
// Key（删掉的行自然不出现），新 Key 追加；去重、保序。提交为空表示未改动。
func mergeBarkKeys(stored, submitted string) string {
	kept := parseBarkKeys(stored)
	items := splitBarkKeysRaw(submitted)
	if len(items) == 0 {
		return stored
	}
	seen := map[string]bool{}
	var out []string
	add := func(k string) {
		if k == "" || seen[k] {
			return
		}
		seen[k] = true
		out = append(out, k)
	}
	ki := 0
	for _, it := range items {
		if isMaskedSecret(it) {
			if ki < len(kept) {
				add(kept[ki])
				ki++
			}
			continue
		}
		add(it)
	}
	return strings.Join(out, ",")
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// proxyHTTPClient 按代理地址建一个 HTTP 客户端（Telegram 专用）。
// 返回的 cleanup 非空时调用方须 defer cleanup() 释放空闲连接。
func proxyHTTPClient(proxyURL string) (*http.Client, func(), string) {
	p := strings.TrimSpace(proxyURL)
	if p == "" {
		return httpClient, func() {}, ""
	}
	if !strings.Contains(p, "://") {
		p = "socks5://" + p
	}
	u, err := url.Parse(p)
	if err != nil || u.Host == "" {
		return nil, nil, "代理地址无效：" + proxyURL
	}
	noRedirect := func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}
	switch strings.ToLower(u.Scheme) {
	case "socks5", "socks5h":
		dialer, err := proxy.SOCKS5("tcp", u.Host, nil, proxy.Direct)
		if err != nil {
			return nil, nil, "代理地址无效：" + proxyURL
		}
		tr := &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				return dialer.Dial(network, addr)
			},
		}
		return &http.Client{Transport: tr, Timeout: 30 * time.Second, CheckRedirect: noRedirect}, tr.CloseIdleConnections, ""
	case "http", "https":
		tr := &http.Transport{Proxy: http.ProxyURL(u)}
		return &http.Client{Transport: tr, Timeout: 30 * time.Second, CheckRedirect: noRedirect}, tr.CloseIdleConnections, ""
	default:
		return nil, nil, "代理只支持 socks5:// 或 http(s)://：" + proxyURL
	}
}

func tgSend(botToken, chatID, text, proxyURL string) (bool, string) {
	if botToken == "" || chatID == "" {
		return false, "未配置 Telegram"
	}
	if !validBotToken(botToken) {
		return false, "机器人 Token 格式不对"
	}
	client, cleanup, proxyErr := proxyHTTPClient(proxyURL)
	if proxyErr != "" {
		return false, proxyErr
	}
	defer cleanup()

	u := "https://api.telegram.org/bot" + botToken + "/sendMessage"
	body, _ := json.Marshal(map[string]string{"chat_id": chatID, "text": text})
	req, err := http.NewRequest("POST", u, bytes.NewReader(body))
	if err != nil {
		return false, errText(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return false, errText(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes))
	var data struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	_ = json.Unmarshal(b, &data)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if data.Description != "" {
			return false, data.Description
		}
		return false, fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	if data.OK {
		return true, ""
	}
	if data.Description != "" {
		return false, data.Description
	}
	return false, "发送失败"
}

func dingtalkSend(webhook, secret, text string) (bool, string) {
	if webhook == "" {
		return false, "未配置钉钉"
	}
	if !validDingtalkWebhook(webhook) {
		return false, "钉钉 Webhook 地址不合法"
	}
	u := webhook
	if secret != "" {
		ts := fmt.Sprintf("%d", time.Now().UnixMilli())
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(ts + "\n" + secret))
		sign := base64.StdEncoding.EncodeToString(mac.Sum(nil))
		sep := "&"
		if !strings.Contains(u, "?") {
			sep = "?"
		}
		u = fmt.Sprintf("%s%stimestamp=%s&sign=%s", u, sep, ts, url.QueryEscape(sign))
	}
	body, _ := json.Marshal(map[string]interface{}{
		"msgtype": "text", "text": map[string]string{"content": text},
	})
	req, err := http.NewRequest("POST", u, bytes.NewReader(body))
	if err != nil {
		return false, errText(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return false, errText(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	var data struct {
		Errcode *int   `json:"errcode"`
		Errmsg  string `json:"errmsg"`
	}
	if err := json.Unmarshal(b, &data); err != nil || data.Errcode == nil {
		return false, "钉钉响应解析失败"
	}
	if *data.Errcode == 0 {
		return true, ""
	}
	if data.Errmsg != "" {
		return false, data.Errmsg
	}
	return false, fmt.Sprintf("错误码 %d", *data.Errcode)
}

func wechatSend(sendkey, text string) (bool, string) {
	if sendkey == "" {
		return false, "未配置微信"
	}
	if !validWechatSendKey(sendkey) {
		return false, "Server酱 SendKey 格式不对"
	}
	title := strings.SplitN(text, "\n", 2)[0]
	if len([]rune(title)) > 32 {
		title = string([]rune(title)[:32])
	}
	u := "https://sctapi.ftqq.com/" + sendkey + ".send"
	form := url.Values{"title": {title}, "desp": {text}}
	req, err := http.NewRequest("POST", u, strings.NewReader(form.Encode()))
	if err != nil {
		return false, errText(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := httpClient.Do(req)
	if err != nil {
		return false, errText(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	var data struct {
		Code    *int   `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(b, &data); err != nil || data.Code == nil {
		return false, "Server酱响应解析失败"
	}
	if *data.Code == 0 {
		return true, ""
	}
	if data.Message != "" {
		return false, data.Message
	}
	return false, fmt.Sprintf("错误码 %d", *data.Code)
}

// barkSend：Bark 推送（官方文档 bark.day.app/#/tutorial）。
// POST {server}/push，JSON {"device_key","title","body"}；成功返回 {"code":200,...}。
// 多个 Key 时用 {"device_keys":[...],"title","body"} 一次推给多人。
// 官方服务器单次请求最多 10 个设备（自建无限制），超过 10 个自动分批（每批 10 个）依次发。
// 正文开头的【万年历提醒】不再重复进 body，改放 title。
// sound 为空时不传该字段（系统默认提示音），否则按 Bark 内置铃声名发。
func barkSend(server, keys, text, sound string) (bool, string) {
	list := parseBarkKeys(keys)
	if len(list) == 0 {
		return false, "未配置 Bark"
	}
	for _, k := range list {
		if !sendKeyRe.MatchString(k) {
			return false, "Bark 设备 Key 格式不对"
		}
	}
	if !validBarkSound(sound) {
		return false, "Bark 铃声不对"
	}
	server = normalizeBarkServer(server)
	if server == "" {
		server = "https://api.day.app"
	}
	if !validBarkServer(server) {
		return false, "Bark 服务器地址不合法"
	}
	server = strings.TrimRight(server, "/")
	body := text
	if strings.HasPrefix(body, "【万年历提醒】\n") {
		body = strings.TrimPrefix(body, "【万年历提醒】\n")
	} else if strings.HasPrefix(body, "【万年历提醒】") {
		body = strings.TrimSpace(strings.TrimPrefix(body, "【万年历提醒】"))
	}
	var firstErr string
	for i := 0; i < len(list); i += 10 {
		end := i + 10
		if end > len(list) {
			end = len(list)
		}
		if ok, errMsg := barkSendBatch(server, list[i:end], body, sound); !ok && firstErr == "" {
			firstErr = errMsg
		}
	}
	if firstErr != "" {
		return false, firstErr
	}
	return true, ""
}

// barkSendBatch：一次 /push 请求（1 个 Key 用 device_key，多个用 device_keys）。
func barkSendBatch(server string, keys []string, body, sound string) (bool, string) {
	payloadMap := map[string]interface{}{
		"title": "万年历提醒", "body": body,
	}
	if sound != "" {
		payloadMap["sound"] = sound
	}
	if len(keys) == 1 {
		payloadMap["device_key"] = keys[0]
	} else {
		payloadMap["device_keys"] = keys
	}
	payload, _ := json.Marshal(payloadMap)
	req, err := http.NewRequest("POST", server+"/push", bytes.NewReader(payload))
	if err != nil {
		return false, errText(err)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := httpClient.Do(req)
	if err != nil {
		return false, errText(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes))
	var data struct {
		Code    *int   `json:"code"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(b, &data)
	// Bark 对非法 Key 返回 HTTP 400 + JSON message，先读 message 再判状态
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if data.Message != "" {
			return false, data.Message
		}
		return false, fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	if data.Code == nil {
		return false, "Bark 响应解析失败"
	}
	if *data.Code == 200 {
		return true, ""
	}
	if data.Message != "" {
		return false, data.Message
	}
	return false, fmt.Sprintf("错误码 %d", *data.Code)
}

func (s *Store) hasPushConfig() bool {
	channel := s.getSetting("push_channel")
	if channel == "" {
		channel = "telegram"
	}
	switch channel {
	case "dingtalk":
		return s.getSetting("dingtalk_webhook") != ""
	case "wechat":
		return s.getSetting("wechat_sendkey") != ""
	case "bark":
		return s.getSetting("bark_key") != ""
	default:
		return s.getSetting("telegram_bot_token") != "" && s.getSetting("telegram_chat_id") != ""
	}
}

type pushConfig struct {
	channel       string
	botToken      string
	chatID        string
	proxy         string
	dingWebhook   string
	dingSecret    string
	wechatSendkey string
	barkServer    string
	barkKey       string
	barkSound     string
}

func (s *Store) snapshotPushConfig() pushConfig {
	unlock := s.lock()
	defer unlock()
	ch := s.getSetting("push_channel")
	if ch == "" {
		ch = "telegram"
	}
	return pushConfig{
		channel:       ch,
		botToken:      s.getSetting("telegram_bot_token"),
		chatID:        s.getSetting("telegram_chat_id"),
		proxy:         s.getSetting("telegram_proxy"),
		dingWebhook:   s.getSetting("dingtalk_webhook"),
		dingSecret:    s.getSetting("dingtalk_secret"),
		wechatSendkey: s.getSetting("wechat_sendkey"),
		barkServer:    s.getSetting("bark_server"),
		barkKey:       s.getSetting("bark_key"),
		barkSound:     s.getSetting("bark_sound"),
	}
}

func sendPushWith(cfg pushConfig, text string) (bool, string) {
	switch cfg.channel {
	case "dingtalk":
		return dingtalkSend(cfg.dingWebhook, cfg.dingSecret, text)
	case "wechat":
		return wechatSend(cfg.wechatSendkey, text)
	case "bark":
		return barkSend(cfg.barkServer, cfg.barkKey, text, cfg.barkSound)
	default:
		return tgSend(cfg.botToken, cfg.chatID, text, cfg.proxy)
	}
}

func (s *Store) sendPush(text string) (bool, string) {
	return sendPushWith(s.snapshotPushConfig(), text)
}
