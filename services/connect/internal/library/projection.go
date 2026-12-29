package library

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/nanashiwang/meta-pulse/services/connect/internal/tool"
)

// This snapshot lives for one invocation. Catalog returns maps and []map[string]any
// directly, not JSON or the forum plugin's wire types.
type directory struct {
	source, site, author string
	items                []tool.Args
	more                 bool
}

func call(ctx context.Context, d tool.Definition, args tool.Args) (tool.Args, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := d.Run(ctx, "", args)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	out, ok := raw.(tool.Args)
	if err != nil || !ok || out == nil {
		return nil, errUnverified
	}
	return out, nil
}

func (l library) directory(ctx context.Context, page int) (directory, error) {
	args := tool.Args{"column_id": l.value}
	if l.kind == "creator" {
		args = tool.Args{"username": l.value, "page": page}
	}
	result, err := call(ctx, l.list, args)
	if err != nil {
		return directory{}, err
	}
	rows, ok := result["items"].([]tool.Args)
	if !ok || rows == nil {
		return directory{}, errUnverified
	}
	var p directory
	meta, _ := result[l.kind].(tool.Args)
	if l.kind == "creator" {
		p.author, _ = meta["username"].(string)
		p.more, ok = result["more"].(bool)
		if !ok || p.author != l.value || result["page"] != page || result["page_size"] != pageSize || len(rows) > pageSize {
			return directory{}, errUnverified
		}
	} else {
		// list_creator(column_id) returns all current chapters, never a page.
		author, _ := meta["author"].(tool.Args)
		p.author, _ = author["username"].(string)
		if meta["id"] != l.value || strings.TrimSpace(p.author) == "" || len(rows) > 60 {
			return directory{}, errUnverified
		}
	}
	// Anchor links to the catalog's scoped source, not an arbitrary path,
	// related answer, query parameter or a second origin in row metadata.
	p.source, _ = result["source_url"].(string)
	u, err := url.Parse(p.source)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return directory{}, errUnverified
	}
	p.site = u.Scheme + "://" + u.Host
	if p.source != p.site+"/latest?"+l.kind+"="+l.value || meta["url"] != p.source {
		return directory{}, errUnverified
	}
	for _, row := range rows {
		if item := p.question(row); item != nil {
			p.items = append(p.items, item)
		}
	}
	return p, nil
}

// An answer in creator activity has its parent's id AND question_id. Neither
// ID proves authorship. Accept only question references, not featured posts,
// columns, or fields embedded in answers. Never return a catalog map verbatim.
func (p directory) question(row tool.Args) tool.Args {
	_, answer := row["answer_id"]
	id, _ := row["id"].(string)
	title, _ := row["title"].(string)
	link := p.site + "/questions/" + id
	if row["type"] != "question" || answer || !validID(id) || row["question_id"] != id || row["url"] != link || strings.TrimSpace(title) == "" {
		return nil
	}
	// References currently inherit identity from the scoped list; if an
	// explicit byline is present it must agree. Details require author too.
	for _, field := range []string{"username", "author"} {
		if name, exists := row[field]; exists && name != p.author {
			return nil
		}
	}
	return tool.Args{"id": id, "title": title, "url": link}
}

// Creator references use database IDs, but get_thread can return Answer's
// short form. Match only that exact case-sensitive encoding (catalog.answerAlias),
// never an alias supplied by the caller or inferred from response metadata.
func matchesID(listed, detail string) bool {
	if listed == detail {
		return true
	}
	if len(listed) != 17 || listed[0] != '1' {
		return false
	}
	const digits = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	var short strings.Builder
	for _, part := range []string{listed[1:4], listed[4:]} {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return false
		}
		for n += 100; n > 0; n /= 62 {
			short.WriteByte(digits[n%62])
		}
	}
	return short.String() == detail
}
