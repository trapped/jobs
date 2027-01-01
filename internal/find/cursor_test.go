package find

import (
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

func TestCursorInventory(t *testing.T) {
	const head = `<link rel="canonical" href="https://cursor.com/careers"><h2 id="open">Open roles</h2>`
	const none = `<p>No open positions at this time.</p>`
	const active = `<a href="/careers/staff-engineer">Staff Engineer</a>`
	empty := segmentScript(`"jobs":[]`)
	live := segmentScript(`"jobs":[{"slug":"staff-engineer","title":"Staff Engineer"}]`)
	b := core.Board{Provider: "tech", Slug: "cursor"}
	batch := readPages(t, b, map[string]string{cursorHome: head + empty + none})
	if !batch.Complete || len(batch.Ads) > 0 {
		t.Fatal(batch)
	}
	for _, broken := range []string{head + empty, head + live + none, head + empty + none + active, head + live, head + live + strings.Replace(active, "/careers/", "https://elsewhere.test/careers/", 1), head + live + live + active, head + active, none + empty} {
		if _, e := cursorLinks([]byte(broken)); e == nil {
			t.Fatal(broken)
		}
	}
	const url = cursorHome + "/staff-engineer"
	const heading = "<h1>Staff Engineer</h1>"
	const button = "<button>Apply</button>"
	job := jobDocument(url, "Cursor", "Staff Engineer")
	read := func(body string) Batch {
		return readPages(t, b, map[string]string{cursorHome: head + live + active, url: body})
	}
	if out := read(job + heading + button); !out.Complete || len(out.Ads) != 1 || out.Ads[0].Native != "staff-engineer" {
		t.Fatal(out)
	}
	for _, broken := range []string{job + heading, job + heading + "<button disabled>Apply</button>", job + button, job + heading + `<a href="mailto:test@example.com">Apply</a>`, jobDocument(url, "Other", "Staff Engineer") + heading + button, jobDocument(url, "Cursor", "Platform Engineer") + heading + button} {
		if out := read(broken); out.Complete || len(out.Ads) != 0 {
			t.Fatal(out)
		}
	}
}
