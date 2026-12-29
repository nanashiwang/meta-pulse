package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
	"net/url"
	"strings"

	"github.com/nanashiwang/meta-pulse/services/connect/internal/tool"
)

// Extras is registered separately from New. Only Intel and the anonymous forum
// are upstreams; site is for canonical source links, never a request target.
func Extras(forumURL, intelURL, siteURL string) []tool.Definition {
	c := &catalog{forum: origin(forumURL), intel: origin(intelURL), site: origin(siteURL), client: newClient()}
	return []tool.Definition{
		c.costDefinition(),
		c.def("list_creator_games", "查看指定用户公开玩家展台推荐的集市作品，不代表创作归属或游玩记录。", fields{
			"username": text("公开用户名，不含 @", 50, userName, true),
		}, c.creatorGames),
		c.def("search_game_guides", "按游戏检索论坛公开原帖，逐帖核对教程或求助分类。分页针对候选帖，不读取游戏进度。", fields{
			"game":      {kind: "string", desc: "farm 为 Token 农场，treasure 为 Token 夺宝", values: []string{"farm", "treasure"}, required: true},
			"kind":      optional("只看教程或求助，默认两类都看", "tutorial", "help"),
			"q":         text("可选公开关键词，在本页原帖标题和正文节选中筛选", 60, keywords, false),
			"page":      integer("论坛候选页，从 1 开始", 1000, 1),
			"page_size": integer("每页最多核对 5 篇候选帖", 5, 5),
		}, c.gameGuides),
	}
}

func (c *catalog) costDefinition() tool.Definition {
	const limit = 1_000_000_000
	d := c.def("estimate_model_cost", "按 Intel 模型榜的公开参考单价估算输入和输出费用（美元），非本站账单，不发起模型请求。", fields{
		"slug":          text("模型 slug，来自 list_models", 80, modelSlug, true),
		"input_tokens":  integer("输入 token 数，非负整数", limit, 0),
		"output_tokens": integer("输出 token 数，非负整数", limit, 0),
	}, c.estimateCost)

	// The catalog's integer fields are one-based (pagination). Require both
	// counts, routing only explicit numeric zero through the zero fallback.
	// All nonzero values still use the shared integer parser and upper bound.
	d.Schema["required"] = []string{"input_tokens", "output_tokens", "slug"}
	for _, key := range []string{"input_tokens", "output_tokens"} {
		prop := d.Schema["properties"].(data)[key].(data)
		prop["minimum"] = 0
		delete(prop, "default")
	}
	run := d.Run
	d.Run = func(ctx context.Context, _ string, in tool.Args) (any, error) {
		if len(in) != 3 || in["input_tokens"] == nil || in["output_tokens"] == nil {
			return nil, errInput
		}
		args := maps.Clone(in)
		for _, k := range []string{"input_tokens", "output_tokens"} {
			switch args[k] {
			case 0, int64(0), float64(0), json.Number("0"), json.Number("-0"):
				delete(args, k)
			}
		}
		return run(ctx, "", args)
	}
	return d
}

func (c *catalog) estimateCost(ctx context.Context, a params) (data, error) {
	m, err := c.modelDetail(ctx, a.str("slug"))
	if err != nil {
		return nil, err
	}
	// Only the two reference prices from the same board row are comparable.
	// Never mix offerings, substitute a blended price, or equate null to free.
	out := data{
		"source_url": m["url"], "slug": m["slug"], "name": m["name"], "sources": m["sources"],
		"currency":   "USD",
		"units":      "input_micro_usd、output_micro_usd 为每百万 token 的微美元单价；estimated_usd 为美元，保留 12 位小数。",
		"disclaimer": "仅按 Intel 模型榜公开参考价估算，非本站账单，不写账；不含缓存、折扣、阶梯价等差异。",
	}
	input, inOK := m["input_micro_usd"].(int64)
	output, outOK := m["output_micro_usd"].(int64)
	out["verified"] = inOK && outOK
	if !inOK || !outOK {
		out["reason"] = "未验证：缺少完整的输入与输出参考单价，不估算。"
		return out, nil
	}
	out["input_micro_usd"], out["output_micro_usd"] = input, output
	// micro-USD / 10^6 tokens gives pico-USD per token. Multiply and add
	// before inserting the decimal point: even a one-token cost is exact.
	inCost := new(big.Int).Mul(big.NewInt(input), big.NewInt(int64(a.number("input_tokens"))))
	outCost := new(big.Int).Mul(big.NewInt(output), big.NewInt(int64(a.number("output_tokens"))))
	digits := fmt.Sprintf("%013d", inCost.Add(inCost, outCost))
	out["estimated_usd"] = digits[:len(digits)-12] + "." + digits[len(digits)-12:]
	return out, nil
}

func (c *catalog) creatorGames(ctx context.Context, a params) (data, error) {
	user := a.str("username")
	query := url.Values{"creator": {user}}
	profile, err := c.answer(ctx, "/metar/spotlight/profile", query)
	if err != nil {
		return nil, err
	}
	rows, err := profile.rows("items", 3)
	name, ok := profile["username"].(string)
	// An empty username and empty list is the plugin's deliberate indistinct
	// response for an absent public selection. Do not infer account status.
	if err != nil || !ok || !profile.publicOnly() || profile["version"] != nil || profile["ids"] != nil ||
		(name == "" && len(rows) > 0) || (name != "" && !strings.EqualFold(name, user)) {
		return nil, errData
	}
	seen := map[string]bool{}
	games, err := projectRows(rows, func(r row) (data, error) {
		if !r.publicOnly() {
			return nil, nil
		}
		id, title := r.str("id"), plain(r.str("title"), 320)
		if !validNumberID(id) || seen[id] || title == "" {
			return nil, errData
		}
		seen[id] = true
		return data{"id": id, "title": title, "url": c.site + "/marketplace/item/" + id}, nil
	})
	if err != nil {
		return nil, err
	}
	return data{
		"source_url": link(c.site+"/latest", query), "items": games, "returned": len(games),
		"scope": "仅为当前可见的玩家展台推荐，链接到集市介绍；不能据此推断作品归属、游玩经历、进度或荣誉。",
	}, nil
}

func (c *catalog) gameGuides(ctx context.Context, a params) (data, error) {
	subject := "农场"
	if a.str("game") == "treasure" {
		subject = "夺宝"
	}
	// Search terms are ORed by Answer. A fixed game term keeps the candidate
	// page scoped; apply the optional phrase to the verified excerpt locally.
	search, err := c.search(ctx, params{
		"scope": "post", "order": "relevance", "q": subject,
		"page": a.number("page"), "page_size": a.number("page_size"),
	})
	if err != nil {
		return nil, err
	}
	kindFilter, phrase := a.str("kind"), strings.ToLower(a.str("q"))
	hits := search["items"].([]data)
	items := make([]data, 0, len(hits))
	seen := map[string]bool{}
	for _, hit := range hits {
		id := hit["question_id"].(string)
		key := answerAlias(id)
		if seen[key] {
			continue
		}
		seen[key] = true
		// The search DTO lacks metar_kind. Recheck the public parent and use
		// only its current text and classification, never a stale search hit.
		q, err := c.question(ctx, id)
		if err != nil {
			return nil, err
		}
		kind := q.str("metar_kind")
		if (kind != "tutorial" && kind != "help") || (kindFilter != "" && kindFilter != kind) {
			continue
		}
		item, err := c.questionItem(q, true)
		if err != nil {
			return nil, err
		}
		excerpt := item["content"].(string)
		if chars := []rune(excerpt); len(chars) > 400 {
			excerpt = string(chars[:400]) + "…"
		}
		title := item["title"].(string)
		text := strings.ToLower(title + "\n" + excerpt)
		if !strings.Contains(text, subject) || !strings.Contains(text, phrase) {
			continue
		}
		guide := data{
			"id": item["id"], "question_id": item["question_id"], "type": "question", "kind": kind,
			"url": item["url"], "title": title, "excerpt": excerpt,
		}
		for _, k := range []string{"created_at", "closed", "solved", "contains_ai_generated"} {
			if v, ok := item[k]; ok {
				guide[k] = v
			}
		}
		items = append(items, guide)
	}
	out := data{
		"source_url": search["source_url"], "page": search["page"], "page_size": search["page_size"],
		"items": items, "returned": len(items),
		"scope": "只筛选本页候选中的公开教程与求助，非全站总数。原帖内容不是游戏状态或个人进度证明。",
	}
	if more, ok := search["more"].(bool); ok {
		out["more_candidates"] = more
	}
	return out, nil
}
