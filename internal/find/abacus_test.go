package find

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/trapped/jobs/internal/core"
)

func TestAbacusTranslations(t *testing.T) {
	const id = "e3fe3fe3-1122-45ab-9999-000000000001"
	const pub = "e3fe3fe3-1122-45ab-9999-000000000002"
	for slug, p := range abacusPortals {
		b := core.Board{Provider: "tech", Slug: slug}
		link := "https://" + p.host + p.prefix() + pub + "?jp=ABACUS"
		en := fmt.Sprintf(`{"AbacusJobPortalId":%q,"JobId":%q,"PublicationId":%q,"PublicationLanguage":"en","PublicationUrlAbacusJobPortal":%q,"CompanyName":%q,"JobTitle":" Software Engineer","PlaceOfWorkCity":"Wittenbach","PlaceOfWorkCountry":"CH","PublicationStartDate":"2025-01-02","Tasks":"&lt;p&gt;%s&lt;/p&gt;","Requirements":"Testing"}`, p.id, id, pub, link, " "+p.company, sampleDescription)
		de := strings.NewReplacer(pub, "e3fe3fe3-1122-45ab-9999-000000000003", `"en"`, `"de"`, "Software Engineer", "Entwickler").Replace(en)
		data := "[" + de + "," + en + "]"
		c := indexFixture(t, func(r *http.Request) (int, string) {
			if r.URL.String() != "https://api.jobportal.abaservices.ch/api/publication/publications?job-portal-id="+p.id {
				t.Fatal(r.URL)
			}
			return 200, data
		})
		got, e := c.Board(t.Context(), b)
		if e != nil || !got.Complete || len(got.Ads) != 1 {
			t.Fatal(got, e)
		}
		a := got.Ads[0]
		if a.Native != id || a.Job.Title != "Software Engineer" || a.Job.Location != "Wittenbach, CH" || a.Job.URL != link || a.Job.Description != sampleDescription+"\nTesting" {
			t.Fatal(a)
		}
		if board, ok := discoveredBoard(link); !ok || board != b {
			t.Fatal(board, ok)
		}
		for _, bad := range []string{"", en + "," + en, strings.Replace(en, p.host, p.host+".invalid", 1), strings.Replace(en, p.id, id, 1), strings.Replace(en, p.company, "Other", 1), strings.Replace(en, pub, id, 1), strings.Replace(en, "2025-", "invalid-", 1), de + "," + strings.Replace(en, "Wittenbach", "Unknown", 1)} {
			data = "[" + bad + "]"
			if got, e := c.Board(t.Context(), b); e == nil || got.Complete || len(got.Ads) != 0 {
				t.Fatal(data, got, e)
			}
		}
	}
}
