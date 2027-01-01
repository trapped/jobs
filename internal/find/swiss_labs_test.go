package find

import (
	"net/http"
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

func TestTufaSeparatesOpenings(t *testing.T) {
	b := core.Board{Provider: "tech", Slug: "tufa"}
	home := BoardURL(b)
	doc := `<link rel="canonical" href="` + home + `"><main id="content"><div class="page-content"><p>Lab news</p>`
	role := `<h2>AI Researcher</h2><p>Full-time (100%), permanent<br>Location: Zurich, Switzerland</p><h3>The Role</h3><p>` + strings.Repeat(sampleDescription, 4) + `</p><h3>How to apply</h3><p>Send your CV.</p>`
	second := strings.NewReplacer("AI Researcher", "AI Research Engineer", "Zurich", "Geneva", "Send your CV", "Include research samples").Replace(role)
	data := doc + role + second
	c := indexFixture(t, func(r *http.Request) (int, string) {
		if r.URL.String() != home {
			t.Fatal(r.URL)
		}
		return 200, data
	})
	got, err := c.Board(t.Context(), b)
	if err != nil || !got.Complete || len(got.Ads) != 2 {
		t.Fatal(got, err)
	}
	a, z := got.Ads[0], got.Ads[1]
	akey, _ := a.CatalogIdentity()
	zkey, _ := z.CatalogIdentity()
	if akey == zkey || a.Native != "ai-researcher" || z.Native != "ai-research-engineer" || !strings.HasSuffix(z.Job.URL, "#:~:text=AI%20Research%20Engineer") || a.Job.Location != "Zurich, Switzerland" || z.Job.Location != "Geneva, Switzerland" || a.Job.Contract != "full-time" || strings.Contains(a.Job.Description, "research samples") || strings.Contains(z.Job.Description, "Send your CV") {
		t.Fatal(a, z)
	}
	for _, bad := range []string{doc, doc + role + role, doc + strings.Replace(role, "Location: ", "", 1), doc + strings.Replace(role, "How to apply", "Closed", 1), strings.Replace(doc, home, home+"old", 1) + role} {
		data = bad
		if got, err := c.Board(t.Context(), b); err == nil || got.Complete {
			t.Fatal(got, err)
		}
	}
}
