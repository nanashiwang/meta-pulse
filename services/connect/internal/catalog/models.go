package catalog

import (
	"context"
	"slices"
	"time"
)

const modelUnits = "榜单 *_bps 除以 100；*_micro_usd 为每百万 token 的微美元，不是实际账单；速率除以 1000 得每秒输出 token 数。评测 percent 除以 100，points 除以 1000。缺失不表示零。"

func (c *catalog) models(ctx context.Context, a params) (data, error) {
	q := a.query("page", "window", "sort", "order")
	if a["open"] == true {
		q.Set("open", "1")
	}
	board, err := c.get(ctx, c.intel, intelAPI+"/leaderboard", q)
	if err != nil {
		return nil, err
	}
	if !validSlug(board.str("method_version")) {
		return nil, errData
	}
	// Query is the service.Query echo (Go field names), not a public output.
	if _, present := board["query"]; present {
		echo := board.obj("query")
		page, ok := echo.number("Page")
		if !ok || int64(a.number("page")) != page || echo["OpenOnly"] != a["open"] || echo["Window"] != a["window"] || echo["Sort"] != a["sort"] || echo["Asc"] != (a["order"] == "asc") {
			return nil, errData
		}
	}
	out, err := pageResult(board, "rows", "total", a.number("page"), 15, link(c.site+"/models", q), func(r row) (data, error) {
		if r["status"] != "available" && r["status"] != "unreleased" {
			return nil, nil
		}
		if a["open"] == true && r["open_weights"] != true {
			return nil, nil
		}
		item, err := c.modelIdentity(r, r.str("model"))
		if err != nil {
			return nil, err
		}
		if err := metrics(r, item); err != nil {
			return nil, err
		}
		return item, nil
	})
	if err != nil {
		return nil, err
	}
	if err := timestamp(board, out, "computed_at", true); err != nil {
		return nil, err
	}
	if err := sources(board, out); err != nil {
		return nil, err
	}
	out["method_version"], out["units"] = board.str("method_version"), modelUnits
	return out, nil
}

func (c *catalog) model(ctx context.Context, a params) (data, error) {
	item, err := c.modelDetail(ctx, a.str("slug"))
	if err != nil {
		return nil, err
	}
	return data{"source_url": item["url"], "item": item, "units": modelUnits,
		"freshness": "读取时间不是榜单计算时间；详情不提供快照时点，报价和评测请分别核对生效、发布时间。"}, nil
}

func (c *catalog) compare(ctx context.Context, a params) (data, error) {
	// Bounded and ordered. Fail the comparison if any requested identity could
	// not be verified; don't silently compare only those that succeeded.
	items := []data{}
	for _, slug := range a["slugs"].([]string) {
		item, err := c.modelDetail(ctx, slug)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return data{"source_url": c.site + "/models", "items": items, "returned": len(items), "units": modelUnits,
		"freshness": "各模型独立读取；详情不提供榜单快照时点，不保证来自同一快照。"}, nil
}

func (c *catalog) modelIdentity(r row, slug string) (data, error) {
	name, provider := plain(r.str("name"), 160), r.str("provider")
	open, ok := r["open_weights"].(bool)
	if !r.visible() || !ok || name == "" || !validSlug(provider) || !validSlug(slug) {
		return nil, errData
	}
	status := r.str("status")
	if status != "available" && status != "unreleased" && status != "deprecated" {
		return nil, errData
	}
	item := data{"slug": slug, "name": name, "provider": provider, "status": status, "open_weights": open, "url": c.site + "/model/" + slug}
	for _, k := range []string{"provider_name", "license", "family"} {
		if v := plain(r.str(k), 120); v != "" {
			item[k] = v
		}
	}
	if err := timestamp(r, item, "release_date", false); err != nil {
		return nil, err
	}
	if err := fixed(r, item, "context_tokens", "max_output_tokens"); err != nil {
		return nil, err
	}
	return item, nil
}

func (c *catalog) modelDetail(ctx context.Context, slug string) (data, error) {
	d, err := c.get(ctx, c.intel, intelAPI+"/models/"+slug, nil)
	if err != nil {
		return nil, err
	}
	if d.str("slug") != slug {
		return nil, errData
	}
	item, err := c.modelIdentity(d, slug)
	if err != nil {
		return nil, err
	}
	if v := d.str("modality"); v != "" {
		if !slices.Contains([]string{"llm", "image", "video", "tts", "stt", "embedding"}, v) {
			return nil, errData
		}
		item["modality"] = v
	}
	if d["board"] != nil {
		b := d.obj("board")
		if !b.visible() || b.str("model") != slug || b["provider"] != d["provider"] || (b["status"] != "available" && b["status"] != "unreleased") {
			return nil, errData
		}
		if err := metrics(b, item); err != nil {
			return nil, err
		}
	}
	if err := sources(d, item); err != nil {
		return nil, err
	}
	if err := samples(d, item, "offerings", 8, offer); err != nil {
		return nil, err
	}
	if err := samples(d, item, "benchmark_results", 12, benchmark); err != nil {
		return nil, err
	}
	return item, nil
}

// Preserve source integers; omit missing observations. Never compute rankings, infer missing
// measures, or round prices to floating point.
func fixed(r row, out data, keys ...string) error {
	for _, key := range keys {
		if r[key] == nil {
			continue
		}
		n, ok := r.number(key)
		if !ok || n < 0 || (key == "rank" && n == 0) {
			return errData
		}
		// Intel stores zero for unknown token limits, but a zero price is real.
		if n == 0 && (key == "context_tokens" || key == "max_output_tokens") {
			continue
		}
		out[key] = n
	}
	return nil
}

func metrics(r row, out data) error {
	return fixed(r, out, "rank", "composite_bps", "reasoning_bps", "coding_bps", "agent_bps", "input_micro_usd", "output_micro_usd", "blended_micro_usd", "output_tokens_per_sec_milli")
}

func timestamp(r row, out data, key string, required bool) error {
	if !required && r[key] == nil {
		return nil
	}
	t, err := time.Parse(time.RFC3339, r.str(key))
	if err != nil || t.IsZero() {
		return errData
	}
	out[key] = t.UTC().Format(time.RFC3339Nano)
	return nil
}

func sources(r row, out data) error {
	values, ok := r["sources"].([]any)
	if !ok || len(values) > 64 {
		return errData
	}
	names := []string{}
	for _, v := range values {
		name, ok := v.(string)
		if !ok || !validSlug(name) {
			return errData
		}
		names = append(names, name)
	}
	out["sources"] = names
	return nil
}

func samples(d row, item data, key string, limit int, project projector) error {
	rows, err := d.rows(key, 2000)
	if err != nil {
		return err
	}
	values, err := projectRows(rows[:min(limit, len(rows))], project)
	if err != nil {
		return err
	}
	item[key] = values
	if len(rows) > len(values) {
		item[key+"_limited"] = true
	}
	return nil
}

func offer(r row) (data, error) {
	if !r.publicOnly() {
		return nil, nil
	}
	if !validSlug(r.str("offering")) || !validSlug(r.str("provider")) || !validSlug(r.str("tier")) {
		return nil, errData
	}
	item := data{"offering": r.str("offering"), "provider": r.str("provider"), "tier": r.str("tier")}
	if err := fixed(r, item, "input_micro_usd", "output_micro_usd", "cache_read_micro_usd"); err != nil {
		return nil, err
	}
	if err := timestamp(r, item, "effective_at", false); err != nil {
		return nil, err
	}
	return item, nil
}

func benchmark(r row) (data, error) {
	if !r.publicOnly() {
		return nil, nil
	}
	key, unit, dimension := r.str("benchmark"), r.str("unit"), r.str("dimension")
	higher, ok := r["higher_is_better"].(bool)
	value, valid := r.number("value")
	if !ok || !valid || !validSlug(key) || (unit != "percent" && unit != "points") ||
		!slices.Contains([]string{"reasoning", "coding", "agent", "other"}, dimension) {
		return nil, errData
	}
	item := data{"benchmark": key, "name": plain(r.str("name"), 160), "unit": unit, "dimension": dimension, "value": value, "higher_is_better": higher}
	if err := timestamp(r, item, "published_at", true); err != nil {
		return nil, err
	}
	if v, ok := r["self_run"].(bool); ok {
		item["self_run"] = v
	}
	return item, nil
}
