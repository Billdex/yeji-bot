package config

import (
	"github.com/pkg/errors"
	"gopkg.in/ini.v1"
)

type botConfig struct {
	AppID       uint64   `ini:"app_id"`       // 腾讯开放平台后台获取的机器人 app_id
	BotToken    string   `ini:"bot_token"`    // 已废弃：保留兼容，WebSocket 鉴权已统一使用 AppSecret 换取 AccessToken
	AppSecret   string   `ini:"app_secret"`   // 腾讯开放平台后台获取的 client_secret
	Sandbox     bool     `ini:"sandbox"`      // 是否是沙盒环境
	AdminGroups []string `ini:"admin_groups"` // 管理员可以处理管理功能的群组的 openid 列表
	AdminUsers  []string `ini:"admin_users"`  // 管理员的 openid 列表
}

type dbConfig struct {
	DSN string `ini:"dsn"`
}

type aiConfig struct {
	Enabled         bool   `ini:"enabled"`          // 是否启用自然语言 AI 指令转换
	BaseURL         string `ini:"base_url"`         // OpenAI 兼容接口地址
	APIKey          string `ini:"api_key"`          // 接口密钥
	Model           string `ini:"model"`            // 模型名称
	TimeoutSeconds  int    `ini:"timeout_seconds"`  // 请求超时时间（秒）
	DisableThinking bool   `ini:"disable_thinking"` // 是否请求 thinking.type=disabled（如 GLM-4.7 系列）
}

var AppConfig struct {
	Bot botConfig `ini:"bot"`
	DB  dbConfig  `ini:"db"`
	AI  aiConfig  `ini:"ai"`
}

func LoadConfig(path string) error {
	cfg, err := ini.Load(path)
	if err != nil {
		return errors.Wrap(err, "ini.Load fail")
	}
	err = cfg.MapTo(&AppConfig)
	if err != nil {
		return errors.Wrap(err, "cfg.MapTo fail")
	}
	return nil
}
