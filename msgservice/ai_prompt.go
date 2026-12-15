package msgservice

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"

	"github.com/sirupsen/logrus"
	"yeji-bot/dao"
)

//go:embed prompts/*.md
var aiPromptFS embed.FS

var (
	aiStaticPrompt string

	aiPromptMu        sync.Mutex
	aiPromptKnowledge *dao.GameKnowledge
	aiPromptReady     bool
	aiSystemPrompt    string
	aiPromptHash      string
)

func init() {
	promptFiles := []string{
		"prompts/system.md",
		"prompts/commands.md",
		"prompts/knowledge.md",
		"prompts/examples.md",
	}
	parts := make([]string, 0, len(promptFiles))
	for _, name := range promptFiles {
		content, err := aiPromptFS.ReadFile(name)
		if err != nil {
			panic(fmt.Sprintf("读取提示词文件 %s 失败: %v", name, err))
		}
		parts = append(parts, strings.TrimSpace(string(content)))
	}
	aiStaticPrompt = strings.Join(parts, "\n\n")
}

func getAISystemPrompt(ctx context.Context) (string, string) {
	knowledge, err := dao.GetGameKnowledge(ctx)
	if err != nil {
		logrus.WithContext(ctx).Errorf("加载 AI 提示词动态游戏知识失败. err: %v", err)
		knowledge = nil
	}

	aiPromptMu.Lock()
	defer aiPromptMu.Unlock()
	if aiPromptReady && aiPromptKnowledge == knowledge {
		return aiSystemPrompt, aiPromptHash
	}
	aiPromptKnowledge = knowledge
	aiSystemPrompt = buildAISystemPrompt(knowledge)
	sum := sha256.Sum256([]byte(aiSystemPrompt))
	aiPromptHash = hex.EncodeToString(sum[:])[:8]
	aiPromptReady = true
	return aiSystemPrompt, aiPromptHash
}

func buildAISystemPrompt(knowledge *dao.GameKnowledge) string {
	dynamic := formatGameKnowledge(knowledge)
	if dynamic == "" {
		return aiStaticPrompt
	}
	return aiStaticPrompt + "\n\n" + dynamic
}

func formatGameKnowledge(knowledge *dao.GameKnowledge) string {
	if knowledge == nil {
		return ""
	}
	sections := make([]string, 0, 3)
	if len(knowledge.GuestNames) > 0 {
		sections = append(sections, "## 贵客\n"+strings.Join(knowledge.GuestNames, "、"))
	}
	if len(knowledge.AntiqueNames) > 0 {
		sections = append(sections, "## 符文\n"+strings.Join(knowledge.AntiqueNames, "、"))
	}
	if len(knowledge.OriginNames) > 0 {
		sections = append(sections, "## 来源\n"+strings.Join(knowledge.OriginNames, "、"))
	}
	if len(sections) == 0 {
		return ""
	}
	return "# 当前游戏数据\n\n" +
		"以下名称来自当前游戏版本，可直接作为贵客、符文、来源类参数的取值。\n\n" +
		strings.Join(sections, "\n\n")
}
