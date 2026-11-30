package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Settings is the public part of a site's model connection.
type Settings struct {
	Enabled        bool   `json:"enabled"`
	BaseURL        string `json:"baseUrl"`
	Model          string `json:"model"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

type ConnectionInfo struct {
	Settings
	HasAPIKey bool `json:"hasApiKey"`
}

type savedConnection struct {
	Settings
	APIKey string `json:"apiKey,omitempty"`
}

// Config is the effective server-side model connection.
type Config struct {
	BaseURL, APIKey, Model string
	Timeout                time.Duration
}

var connectionMu sync.Mutex

func connectionPath() string {
	if path := os.Getenv("XYGO_AI_CONFIG_FILE"); path != "" {
		return path
	}
	return filepath.Join("manifest", "config", "ai-connection.json")
}

func readConnection() (savedConnection, error) {
	var stored savedConnection
	data, err := os.ReadFile(connectionPath())
	if errors.Is(err, os.ErrNotExist) {
		return savedConnection{Settings: Settings{TimeoutSeconds: 60}}, nil
	}
	if err != nil {
		return stored, errors.New("无法读取 AI 连接配置")
	}
	if err := json.Unmarshal(data, &stored); err != nil {
		return stored, errors.New("AI 连接配置格式错误")
	}
	return stored, nil
}

func Connection() (ConnectionInfo, error) {
	stored, err := readConnection()
	return ConnectionInfo{Settings: stored.Settings, HasAPIKey: stored.APIKey != ""}, err
}

func validateSettings(s Settings) error {
	if s.TimeoutSeconds < 1 || s.TimeoutSeconds > 180 {
		return errors.New("超时时间应为 1 到 180 秒")
	}
	if s.Enabled && (s.Model == "" || s.BaseURL == "") {
		return errors.New("启用 AI 时须填写模型名称和接口地址")
	}
	if len(s.Model) > 256 || len(s.BaseURL) > 2048 {
		return errors.New("模型名称或接口地址过长")
	}
	if s.BaseURL == "" {
		return nil
	}
	u, err := url.Parse(s.BaseURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return errors.New("请输入不含凭据、查询参数和片段的模型接口地址")
	}
	local := strings.EqualFold(u.Hostname(), "localhost") || net.ParseIP(u.Hostname()).IsLoopback()
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return errors.New("模型接口须使用 HTTPS，本机回环地址也支持 HTTP")
	}
	return nil
}

// SaveConnection preserves an omitted key only for the same destination.
func SaveConnection(s Settings, apiKey string, clearKey bool) error {
	s.BaseURL = strings.TrimRight(strings.TrimSpace(s.BaseURL), "/")
	s.Model = strings.TrimSpace(s.Model)
	apiKey = strings.TrimSpace(apiKey)
	if err := validateSettings(s); err != nil {
		return err
	}
	if len(apiKey) > 8192 || strings.ContainsAny(apiKey, "\r\n") || (clearKey && apiKey != "") {
		return errors.New("API Key 设置无效")
	}
	connectionMu.Lock()
	defer connectionMu.Unlock()
	old, err := readConnection()
	if err != nil {
		return err
	}
	if apiKey == "" && !clearKey && old.APIKey != "" {
		if s.BaseURL != old.BaseURL {
			return errors.New("更换接口地址时请重新输入或清除 API Key")
		}
		apiKey = old.APIKey
	}
	path := connectionPath()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return errors.New("无法创建 AI 配置目录")
	}
	f, err := os.CreateTemp(dir, ".xygo-ai-*")
	if err != nil {
		return errors.New("无法写入 AI 配置目录")
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(savedConnection{Settings: s, APIKey: apiKey})
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		return errors.New("写入 AI 连接配置失败")
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return errors.New("保存 AI 连接配置失败")
	}
	return nil
}

func loadConfig(_ context.Context) (Config, error) {
	c, err := readConnection()
	if err != nil {
		return Config{}, err
	}
	if !c.Enabled {
		return Config{}, errors.New("本站尚未启用 AI 模型连接")
	}
	if err := validateSettings(c.Settings); err != nil {
		return Config{}, err
	}
	return Config{Model: c.Model, BaseURL: c.BaseURL, APIKey: c.APIKey, Timeout: time.Duration(c.TimeoutSeconds) * time.Second}, nil
}
