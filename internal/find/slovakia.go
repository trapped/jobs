package find

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// EURES Slovakia publishes cross-border vacancies on its own board. Its
// sitemap contains links, not vacancy data. Only visit the fixed job path.
const slovakBoardURL = "https://www.eures.sk/pracovne-ponuky/"
const slovakSitemap = "https://www.eures.sk/pracovne-ponuky-sitemap.xml"

var slovakLink = regexp.MustCompile(`^https://www\.eures\.sk/pracovne-ponuky/[a-z0-9][a-z0-9_-]{0,299}/$`)

func slovakIndex(raw []byte, page int) ([]euresRef, int, error) {
	var refs []euresRef
	seen := map[string]bool{}
	err := sitemap(raw, "urlset", func(link string) {
		if !slovakLink.MatchString(link) || seen[link] {
			link = "" // consume the source row and invalidate omission checks
		}
		seen[link] = true
		refs = append(refs, euresRef{link: link})
	})
	start := page * jobsPerPage
	if err != nil || len(refs) > 15000 || start < 0 || start >= len(refs) {
		return nil, 0, ErrFeed
	}
	return refs[start:min(start+jobsPerPage, len(refs))], len(refs), nil
}

// Include both language forms for literal location filters. Translate only
// an explicit country in the structured workplace field, never the title.
var slovakCountries = map[string]string{
	"Belgicko": "Belgium", "Bulharsko": "Bulgaria", "Česko": "Czechia", "Česká republika": "Czech Republic",
	"Dánsko": "Denmark", "Estónsko": "Estonia", "Fínsko": "Finland", "Francúzsko": "France", "Grécko": "Greece",
	"Holandsko": "Netherlands", "Chorvátsko": "Croatia", "Írsko": "Ireland", "Island": "Iceland", "Lichtenštajnsko": "Liechtenstein",
	"Litva": "Lithuania", "Lotyšsko": "Latvia", "Luxembursko": "Luxembourg", "Maďarsko": "Hungary", "Nemecko": "Germany",
	"Nórsko": "Norway", "Poľsko": "Poland", "Portugalsko": "Portugal", "Rakúsko": "Austria", "Rumunsko": "Romania",
	"Slovensko": "Slovakia", "Slovinsko": "Slovenia", "Španielsko": "Spain", "Švajčiarsko": "Switzerland", "Švédsko": "Sweden",
	"Taliansko": "Italy",
}

func slovakWorkplace(value string) string {
	name, where, hasPlace := strings.Cut(value, " | ")
	if english := slovakCountries[name]; english != "" {
		name += " (" + english + ")"
		if hasPlace {
			return name + " | " + where
		}
		return name
	}
	return value
}

// Only skip the decorative cell in a workplace row. An empty value in
// the description table must never fall through to the next label.
func adjacent(n *html.Node) string {
	for s := n.NextSibling; s != nil; s = s.NextSibling {
		if s.Type != html.ElementNode {
			continue
		}
		if s.Data == "span" && (attr(s, "aria-hidden") == "true" || class(s, "justify-center") && nodeText(s) == "") {
			continue
		}
		return nodeText(s)
	}
	return ""
}

func slovakOffer(raw []byte, link string) (core.Listing, string, error) {
	var job core.Listing
	doc, e := html.Parse(bytes.NewReader(raw))
	if e != nil || !slovakLink.MatchString(link) {
		return job, "", ErrFeed
	}
	var article *html.Node
	var id string
	for n := range doc.Descendants() {
		switch n.Data {
		case "link":
			switch attr(n, "rel") {
			case "canonical":
				if job.URL != "" || attr(n, "href") != link {
					return job, "", ErrFeed
				}
				job.URL = link
			case "shortlink":
				value, ok := strings.CutPrefix(attr(n, "href"), "https://www.eures.sk/?p=")
				if !ok || id != "" || !jobDaysID.MatchString(value) {
					return job, "", ErrFeed
				}
				id = value
			}
		case "meta":
			if attr(n, "property") == "article:published_time" {
				if stamp, err := time.Parse(time.RFC3339, attr(n, "content")); err == nil {
					job.Published = stamp.Format(time.DateOnly)
				}
			}
		case "article":
			if !class(n, "type-pracovne-ponuky") {
				continue
			}
			if article != nil {
				return job, "", ErrFeed
			}
			article = n
		}
	}
	if article == nil || job.URL == "" || id == "" || !class(article, "status-publish") || !class(article, "post-"+id) || job.Published == "" {
		return job, "", ErrFeed
	}
	positions := 0
	var body string
	var details []string
	for n := range article.Descendants() {
		if n.Data == "h1" && class(n, "entry-title") {
			if job.Title != "" {
				return job, "", ErrFeed
			}
			job.Title = nodeText(n)
			publisher, ok := strings.CutSuffix(adjacent(n), " ID:"+id)
			if ok {
				job.Company = publisher
			}
		}
		if n.Data != "span" {
			continue
		}
		k := nodeText(n)
		switch k {
		case "Miesto výkonu":
			job.Location = slovakWorkplace(adjacent(n))
		case "Druh pracovného pomeru":
			job.Contract = contract(adjacent(n))
		case "Ponúkaná mzda":
			if pay := adjacent(n); pay != "" {
				details = append(details, k+": "+pay)
			}
		case "Popis pracovnej ponuky:":
			body = adjacent(n.Parent)
		case "Dátum platnosti do:":
			stamp, err := time.Parse("02.01.2006", adjacent(n.Parent))
			if err != nil {
				return job, "", ErrFeed
			}
			job.Expires = stamp.Format(time.DateOnly)
		case "Voľné pracovné miesta:":
			positions, _ = strconv.Atoi(adjacent(n.Parent))
		case "Požiadavky:", "Požadované vzdelanie:", "Jazyk a úroveň ovládania:", "Zamestnávateľ ponúka:", "Trvanie pracovného pomeru:":
			if v := adjacent(n.Parent); v != "" {
				details = append(details, k+" "+v)
			}
		}
	}
	if job.Company == "" || job.Location == "" || positions < 1 || body == "" || job.Expires < job.Published {
		return job, "", ErrFeed
	}
	job.Description = strings.Join(append([]string{body}, details...), "\n\n")
	job, e = Validate(job)
	return job, id, e
}
