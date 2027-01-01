package find

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/trapped/jobs/internal/core"
)

func TestFeishuOrigins(t *testing.T) {
	for slug, site := range feishuSites {
		b := core.Board{Provider: "feishu", Slug: slug}
		if !ValidBoard(b) || BoardURL(b) != site.home() || BoardName(b) != site.name {
			t.Fatal(b)
		}
		for _, link := range []string{site.home(), site.home() + "/7333333333333333333/detail"} {
			got, ok := discoveredBoard(link)
			if !ok || got != b {
				t.Fatal(link, got)
			}
		}
	}
	for _, raw := range []string{"https://vrfi1sk8a0.jobs.feishu.cn.example/index/position", "https://vrfi1sk8a0.jobs.feishu.cn/referral/position", "https://01ai.jobs.feishu.cn/other/position", "https://01ai.jobs.feishu.cn/index/position/123/detail", "https://01ai.jobs.feishu.cn/index/position/7333333333333333333/apply", "https://unlisted.jobs.feishu.cn/index/position"} {
		if _, ok := discoveredBoard(raw); ok {
			t.Fatal(raw)
		}
	}
	if FeishuHome(core.Board{Provider: "feishu", Slug: "01ai.jobs.feishu.cn"}) != "" || FeishuHome(core.Board{Provider: "tech", Slug: "cider"}) != ciderBoard {
		t.Fatal("unapproved origin or lost original board")
	}
}

func TestFeishuInventory(t *testing.T) {
	b := core.Board{Provider: "feishu", Slug: "minimax"}
	site := feishuSites[b.Slug]
	screen := func(start, count int) FeishuPage {
		p := FeishuPage{Website: site.website, Path: site.path, Tenant: site.tenant, More: start+10 < count}
		rows := []string{}
		for i := start; i < min(start+10, count); i++ {
			id := fmt.Sprintf("70000000000000000%02d", i)
			rows = append(rows, fmt.Sprintf(`{"id":%q,"title":"AI Engineer","publish_time":1735689600000,"job_post_info":{"address_list":[{"city":{"en_name":"Beijing"},"country":{"en_name":"Chinese Mainland"}},{"city":{"en_name":"Paris"},"country":{"en_name":"France"}}]},"recruit_type":{"en_name":"Full-time"},"description":%q}`, id, sampleDescription))
			p.Links = append(p.Links, FeishuLink{site.home() + "/" + id + "/detail", "AI Engineer"})
		}
		p.Feed = []byte(fmt.Sprintf(`{"code":0,"data":{"count":%d,"job_post_list":[%s]}}`, count, strings.Join(rows, ",")))
		return p
	}
	c := New("")
	if _, err := c.Board(t.Context(), b); err == nil {
		t.Fatal("missing renderer accepted")
	}
	run := func(pages ...FeishuPage) (Batch, error) {
		c.Feishu = func(_ context.Context, board core.Board, read func(FeishuPage) error) error {
			if board != b {
				t.Fatal(board)
			}
			for _, p := range pages {
				if e := read(p); e != nil {
					return e
				}
			}
			return nil
		}
		return c.Board(t.Context(), b)
	}
	out, e := run(screen(0, 11), screen(10, 11))
	if e != nil || !out.Complete || len(out.Ads) != 11 || out.Page.Total != 11 {
		t.Fatal(e, out)
	}
	ad := out.Ads[0]
	if ad.Quality != 3 || ad.Native != "7000000000000000000" || ad.Source != "feishu:minimax" || ad.Job.Published != "2025-01-01" || ad.Job.Company != "MiniMax" || ad.Job.Location != "Beijing, China · Paris, France" || ad.Job.Contract != "full-time" {
		t.Fatal(ad)
	}
	for _, pages := range [][]FeishuPage{nil, {screen(0, 0)}, {screen(0, 11)}, {screen(0, 20), screen(0, 20)}, {screen(0, 12), screen(10, 11)}} {
		if out, e = run(pages...); e == nil || out.Complete || out.Page != nil {
			t.Fatal("unsafe incomplete inventory", out)
		}
	}
	for _, mutate := range []func(p *FeishuPage){
		func(p *FeishuPage) { p.Tenant = "Another company" },
		func(p *FeishuPage) { p.Website = feishuSites["minimax-campus"].website },
		func(p *FeishuPage) { p.Path = "referral" },
		func(p *FeishuPage) { p.More = true },
		func(p *FeishuPage) { p.Links[0].URL += "?other" },
		func(p *FeishuPage) { p.Links[0].Title = "Other" },
		func(p *FeishuPage) { p.Feed = []byte(strings.Replace(string(p.Feed), `"code":0`, `"code":3`, 1)) },
		func(p *FeishuPage) {
			p.Feed = []byte(strings.Replace(string(p.Feed), `"title":`, `"channel_online_status":0,"title":`, 1))
		},
	} {
		p := screen(0, 1)
		mutate(&p)
		if out, e = run(p); e == nil || len(out.Ads) != 0 || out.Complete {
			t.Fatal("unverified listing", out)
		}
	}
	p := screen(0, 2)
	p.Feed = []byte(strings.Replace(string(p.Feed), "1735689600000", "0", 1))
	if out, e = run(p); e != nil || out.Complete || len(out.Ads) != 1 || !out.Page.Partial {
		t.Fatal("incomplete record", out, e)
	}
	var pause Batch
	pause.Failed(BrowserStatus(429, "9000"))
	if time.Until(pause.RetryAfter) < 2*time.Hour {
		t.Fatal("ignored retry", pause)
	}
}
