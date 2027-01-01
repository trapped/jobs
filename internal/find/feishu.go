package find

import (
	"context"
	"encoding/json/v2"
	"net/url"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// Only these employer-published sites can open a disposable browser.
// Some companies have separate campus and experienced-hire inventories.
type feishuSite struct {
	name, domain, tenant, host, path, website string
}

var feishuSites = map[string]feishuSite{
	"minimax":         {"MiniMax", "minimax.io", "MiniMax", "vrfi1sk8a0", "index", "7009629032762640676"},
	"minimax-campus":  {"MiniMax", "minimax.io", "MiniMax", "vrfi1sk8a0", "379481", "7009629032762689828"},
	"01ai":            {"01.AI", "01.ai", "零一万物", "01ai", "index", "7256966681745017145"},
	"baichuan":        {"Baichuan Intelligence", "baichuan-ai.com", "百川智能", "cq6qe6bvfr6", "baichuanzhaopin", "7226254519821338937"},
	"baichuan-campus": {"Baichuan Intelligence", "baichuan-ai.com", "百川智能", "cq6qe6bvfr6", "646926", "7226254519821388089"},
	"taichu":          {"Wuhan Institute of Artificial Intelligence", "wair.ac.cn", "紫东太初-武汉人工智能研究院", "taichuai", "index", "7510175512486119731"},
}

// Preserve existing Cider source IDs, shortlists and application history.
var ciderSite = feishuSite{"Cider", "shopcider.com", "Cider", "ciderglobal", "index", "6978818043641006343"}

func (s feishuSite) home() string {
	if s.host == "" {
		return ""
	}
	return "https://" + s.host + ".jobs.feishu.cn/" + s.path + "/position"
}

func feishuID(id string) bool { return len(id) == 19 && postingNumber.MatchString(id) }

func feishuBoard(u *url.URL) (core.Board, bool) {
	if u.Scheme != "https" || u.RawPath != "" || u.User != nil {
		return core.Board{}, false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if (len(parts) != 2 && (len(parts) != 4 || parts[3] != "detail" || !feishuID(parts[2]))) || parts[1] != "position" {
		return core.Board{}, false
	}
	for key, s := range feishuSites {
		if u.Host == s.host+".jobs.feishu.cn" && parts[0] == s.path {
			return core.Board{Provider: "feishu", Slug: key}, true
		}
	}
	return core.Board{}, false
}

// FeishuHome never accepts a URL or domain from search input.
func FeishuHome(b core.Board) string {
	if b.Provider == "tech" && b.Slug == "cider" {
		return ciderSite.home()
	}
	if b.Provider == "feishu" {
		return feishuSites[b.Slug].home()
	}
	return ""
}

type FeishuLink struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

// The list is the public feed returned to the site's own search UI.
// Independently verify its visible links, titles and tenant on every page.
type FeishuPage struct {
	Tenant  string       `json:"tenant"`
	Website string       `json:"website"`
	Path    string       `json:"path"`
	Links   []FeishuLink `json:"links"`
	More    bool         `json:"more"`
	Feed    []byte       `json:"-"`
}

type FeishuReader func(context.Context, core.Board, func(FeishuPage) error) error

type feishuPost struct {
	bytePosting
	Published int64 `json:"publish_time"`
}

func (row feishuPost) posting(name, link string) core.Listing {
	j := row.listing(name, link)
	j.Published = publicEpoch(row.Published)
	if j.Published == "" || len(strings.TrimSpace(j.Description)) < 30 {
		return core.Listing{}
	}
	if end := row.Info.Expiry; end != nil && *end > 0 {
		j.Expires = publicEpoch(*end)
		if j.Expires == "" {
			return core.Listing{}
		}
	}
	// The same city is often listed in both the city index and its
	// more specific address entry. Retain any unmatched cities as well.
	places := make(map[string]bool)
	base := j.Location
	j.Location = ""
	for _, p := range row.Info.Addresses {
		loc := p.City.String()
		if loc == "" {
			loc = p.State.String()
		}
		country := p.Country.String()
		if country == "Chinese Mainland" {
			country = "China"
		}
		places[loc] = true
		if country != "" && country != loc && !strings.HasPrefix(country, strings.TrimSuffix(loc, " (China)")+", ") {
			if loc != "" {
				loc += ", "
			}
			loc += country
		}
		j.Location = addArea(j.Location, loc)
	}
	for city := range strings.SplitSeq(base, " · ") {
		if !places[city] {
			j.Location = addArea(j.Location, city)
		}
	}
	return j
}

func (row feishuPost) matches(link FeishuLink, canonical string) bool {
	if !feishuID(row.ID) || link.URL != canonical || row.Online != nil && *row.Online != 1 {
		return false
	}
	title := strings.Join(strings.Fields(row.Title), " ")
	return title != "" && strings.Join(strings.Fields(link.Title), " ") == title
}

func (c *Client) feishu(ctx context.Context, b core.Board) (Batch, error) {
	home := FeishuHome(b)
	if c.Feishu == nil || home == "" {
		return Batch{}, ErrFeed
	}
	site := feishuSites[b.Slug]
	if b.Provider == "tech" {
		site = ciderSite
	}
	p := &Page{}
	v := visit{board: b, batch: Batch{Page: p}}
	seen := map[string]bool{}
	done := false
	// Browser startup plus a paced, bounded number of Next operations.
	ctx, cancel := context.WithTimeout(ctx, 210*time.Second)
	defer cancel()
	err := c.Feishu(ctx, b, func(page FeishuPage) error {
		if done || page.Tenant != site.tenant || page.Website != site.website || page.Path != site.path || len(page.Feed) > 2<<20 {
			return ErrFeed
		}
		var data struct {
			Code *int `json:"code"`
			Data struct {
				Count *int         `json:"count"`
				Posts []feishuPost `json:"job_post_list"`
			} `json:"data"`
		}
		if json.Unmarshal(page.Feed, &data) != nil || data.Code == nil || *data.Code != 0 || data.Data.Count == nil {
			return ErrFeed
		}
		count, posts := *data.Data.Count, data.Data.Posts
		if count < 1 || count > 400 || (p.Total != 0 && count != p.Total) ||
			len(posts) != min(10, count-len(seen)) || len(posts) != len(page.Links) ||
			page.More != (len(seen)+len(posts) < count) {
			return ErrFeed
		}
		p.Total = count
		for i, row := range posts {
			link := home + "/" + row.ID + "/detail"
			if seen[row.ID] || !row.matches(page.Links[i], link) {
				return ErrFeed
			}
			seen[row.ID] = true
			job := row.posting(site.name, link)
			if job.URL == "" {
				p.Partial = true
			}
			v.record(row.ID, job)
		}
		done = !page.More
		return nil
	})
	if err == nil && (!done || len(seen) != p.Total) {
		err = ErrFeed
	}
	if err != nil {
		return Batch{Ads: v.batch.Ads}, err
	}
	v.batch.Complete = !p.Partial
	return v.batch, nil
}
