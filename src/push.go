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
	}
}

func sendPushWith(cfg pushConfig, text string) (bool, string) {
	switch cfg.channel {
	case "dingtalk":
		return dingtalkSend(cfg.dingWebhook, cfg.dingSecret, text)
	case "wechat":
		return wechatSend(cfg.wechatSendkey, text)
	default:
		return tgSend(cfg.botToken, cfg.chatID, text, cfg.proxy)
	}
}

func (s *Store) sendPush(text string) (bool, string) {
	return sendPushWith(s.snapshotPushConfig(), text)
}
