package msgservice

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"strings"
)

//go:embed prompts/*.md
var aiPromptFS embed.FS

var (
	aiSystemPrompt string
	aiPromptHash   string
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
	aiSystemPrompt = strings.Join(parts, "\n\n")
	sum := sha256.Sum256([]byte(aiSystemPrompt))
	aiPromptHash = hex.EncodeToString(sum[:])[:8]
}
