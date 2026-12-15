package dao

import (
	"context"
	"sort"
	"strings"
	"sync/atomic"
)

// GameKnowledge 汇总用于 AI 提示词的动态游戏数据，随缓存加载构建，后续直接读取
type GameKnowledge struct {
	GuestNames   []string
	AntiqueNames []string
	OriginNames  []string
}

var cacheGameKnowledge atomic.Pointer[GameKnowledge]

// ReloadGameKnowledge 从当前缓存汇总贵客、符文礼物与来源信息，并去重排序
func ReloadGameKnowledge(ctx context.Context) error {
	recipes, err := ListAllRecipes(ctx)
	if err != nil {
		return err
	}
	chefs, err := ListAllChefs(ctx)
	if err != nil {
		return err
	}
	equips, err := ListAllEquips(ctx)
	if err != nil {
		return err
	}

	guests := make([]string, 0)
	antiques := make([]string, 0)
	origins := make([]string, 0)
	for _, recipe := range recipes {
		for _, gift := range recipe.GuestGifts {
			guests = append(guests, gift.GuestName)
			antiques = append(antiques, gift.Antique)
		}
		origins = append(origins, recipe.Origins...)
	}
	for _, chef := range chefs {
		origins = append(origins, chef.Origins...)
	}
	for _, equip := range equips {
		origins = append(origins, equip.Origins...)
	}

	cacheGameKnowledge.Store(&GameKnowledge{
		GuestNames:   uniqueSortedStrings(guests),
		AntiqueNames: uniqueSortedStrings(antiques),
		OriginNames:  uniqueSortedStrings(origins),
	})
	return nil
}

// GetGameKnowledge 获取动态游戏知识，尚未加载时懒加载
func GetGameKnowledge(ctx context.Context) (*GameKnowledge, error) {
	if knowledge := cacheGameKnowledge.Load(); knowledge != nil {
		return knowledge, nil
	}
	if err := ReloadGameKnowledge(ctx); err != nil {
		return nil, err
	}
	return cacheGameKnowledge.Load(), nil
}

func uniqueSortedStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}
