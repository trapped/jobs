package find

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// Each integration has a fixed public origin. A search query, company profile
// or job application link cannot change the target of an inventory request.
type techSite struct {
	slug, name, url string
}

var techSites = append([]techSite{
	{"google", "Google", "https://www.google.com/about/careers/applications/jobs/results/"},
	{"apple", "Apple", "https://jobs.apple.com/en-us/search?search="},
	{"amazon", "Amazon", "https://www.amazon.jobs/en/search"},
	{"meta", "Meta", "https://www.metacareers.com/jobsearch/"},
	{"netflix", "Netflix", "https://explore.jobs.netflix.net/careers"},
	{"microsoft", "Microsoft", "https://apply.careers.microsoft.com/careers"},
	{"nvidia", "NVIDIA", "https://nvidia.eightfold.ai/careers"},
	{"eightfold", "Eightfold", "https://app.eightfold.ai/careers"},
	{"bostonscientific", "Boston Scientific", "https://bostonscientific.eightfold.ai/careers"},
	{"dsm", "dsm-firmenich", "https://jobs.dsm-firmenich.com/careers"},
	{"on-ch", "On", "https://jobs.on.com/careers"},
	{"galaxus", "Digitec Galaxus", "https://www.galaxus.ch/en/joboffer"},
	{"migros-online", "Migros Online", "https://jobs.migros.ch/de/unsere-unternehmen/migros-online/offene-stellen"},
	{"migros", "Migros-Genossenschafts-Bund", "https://jobs.migros.ch/de/unsere-unternehmen/migros-genossenschafts-bund/offene-stellen"},
	{"infomaniak", "Infomaniak", "https://www.infomaniak.com/en/about/career"},
	{"jobcloud", "JobCloud", "https://careers.jobcloud.ch/en/vacancies/"},
	{"ethz", "ETH Zurich", "https://jobs.ethz.ch/"},
	{"abacus", "Abacus Research", "https://join.abacus.ch/job-overview/abacusjobs/en"},
	{"deepcloud", "DeepCloud", "https://careers.deepcloud.swiss/job-overview/en"},
	{"adcubum", "Adcubum", "https://www.adcubum.com/de/job/list"},
	{"saphenia", "Saphenia", "https://saphenia.com/careers"},
	{"tufa", "Tufa Labs", "https://tufalabs.ai/join/"},
	{"dream-machines", "Dream Machines", "https://dream-machines.eu/careers"},
	{"rivero", "Rivero", "https://rivero.careers-page.com/"},
	{"singularity", "Singularity IO", "https://www.singularityio.ch/career/jobs"},
	{"eclectie", "ECLECTIE", "https://eclectie.ch/en/careers"},
	{"adesso-ch", "adesso Schweiz", adessoCH + "stellenangebote.html"},
	{"logicstar", "LogicStar", "https://logicstar.ai/careers"},
	{"aldine", "Aldine", "https://aldine.ai/careers"},
	{"scait", "Scait", "https://www.scait.ch/karriere"},
	{"copebit", "copebit", "https://copebit.ch/jobs/"},
	{"cudos", "Cudos", "https://cudos.ch/de/jobs/"},
	{"mesoneer", "mesoneer", "https://www.mesoneer.io/de/ueber-uns/jobs"},
	{"ipt", "Innovation Process Technology", "https://karriere.ipt.ch/jobs"},
	{"cembra", "Cembra Money Bank", "https://careers.cembra.ch/de"},
	{"epam-ch", "EPAM Systems", epamSwitzerland},
	{"ringier", "Ringier", "https://www.ringier.com/careers/"},
	{"panter", "Panter", "https://www.panter.ch/ueber-uns/karriere/"},
	{"scs", "Supercomputing Systems", "https://www.scs.ch/jobs-2/"},
	{"deskbird", "deskbird", deskbirdHome},
	{"swisslog-ch", "Swisslog", "https://www.swisslog.com/en-us/careers/openings"},
	{"digt-it", "Digt", "https://digt.ch/jobs/"},
	{"srgssr", "SRG SSR", "https://jobs.srgssr.ch/"},
	{"onedoc", "OneDoc", "https://career.onedoc.ch/jobs"},
	{"css-ch", "CSS", "https://jobs.css.ch/"},
	{"generali-ch", "Generali Switzerland", "https://jobs.generali.ch/"},
	{"swica", "SWICA", "https://jobs.swica.ch/"},
	{"maptiler", "MapTiler", "https://www.maptiler.com/jobs/"},
	{"sensirion-ch", "Sensirion", "https://sensirion.com/career"},
	{"disney-research", "Disney Research Studios", "https://studios.disneyresearch.com/open-positions/"},
	{"amgen", "Amgen", "https://careers.amgen.com/en/search-jobs"},
	{"paypal", "PayPal", "https://paypal.eightfold.ai/careers"},
	{"autodesk", "Autodesk", "https://jobs.autodesk.com/careers"},
	{"globalfoundries", "GlobalFoundries", "https://careers.gf.com/careers"},
	{"micron", "Micron Technology", "https://careers.micron.com/careers"},
	{"hp", "HP", "https://apply.hp.com/careers"},
	{"qualcomm", "Qualcomm", "https://careers.qualcomm.com/careers"},
	{"ibm", "IBM", "https://www.ibm.com/careers/search"},
	{"paloaltonetworks", "Palo Alto Networks", "https://jobs.paloaltonetworks.com/en/search-jobs"},
	{"rakuten", "Rakuten", "https://japan-job-en.rakuten.careers/search-jobs"},
	{"sonypictures", "Sony Pictures Entertainment", "https://www.sonypicturesjobs.com/search-jobs"},
	{"intuit", "Intuit", "https://jobs.intuit.com/search-jobs"},
	{"zalando", "Zalando", "https://jobs.zalando.com/en/jobs"},
	{"zoom", "Zoom", "https://www.careers.zoom.us/"},
	{"arm", "Arm", "https://careers.arm.com/search-jobs"},
	{"cursor", "Cursor", cursorHome},
	{"snap", "Snap", "https://careers.snap.com/jobs"},
	{"shopify", "Shopify", "https://www.shopify.com/careers"},
	{"bytedance", "ByteDance", "https://joinbytedance.com/search"},
	{"tiktok", "TikTok", "https://lifeattiktok.com/search"},
	{"tencent", "Tencent", tencentCareers},
	{"lgai", "LG AI Research", lgCareers},
	{"kakao", "Kakao", kakaoCareers},
	{"sk", "SK Group", skCareers},
	{"foodology", "Foodology", "https://trabajos.foodology.com.co/"},
	{"rappi", "Rappi", "https://careers.rappi.com/en/careers"},
	{"cider", "Cider", ciderBoard},
	{"protocol-labs", "Protocol Labs", "https://os.pl.xyz/jobs"},
	{"aleph-surgical", "Aleph Surgical", "https://alephsurgical.com/jobs"},
	{"galadyne", "Galadyne", "https://www.galadyne.io/careers"},
	{"untitled", "[untitled]", "https://jobs.untitled.stream/"},
	{"cygnvs", "CYGNVS", "https://cygnvs.com/careers/"},
	{"netris", "Netris", "https://netris.io/careers/"},
	{"atlassian", "Atlassian", "https://www.atlassian.com/company/careers/all-jobs"},
}, naverCareers()...)

func technologySite(slug string) techSite {
	for _, site := range techSites {
		if slug == site.slug {
			return site
		}
	}
	return techSite{}
}

func techBoard(u *url.URL) (core.Board, bool) {
	if u.Host == "jobs.ringier.ch" && ringierID(u.String()) != "" {
		return core.Board{Provider: "tech", Slug: "ringier"}, true
	}
	if u.Host == "jobs.ethz.ch" || u.Host == "www.jobs.ethz.ch" {
		if u.Path == "" || u.Path == "/" || u.Path == "/site/index" || ethPath.MatchString(u.Path) {
			return core.Board{Provider: "tech", Slug: "ethz"}, true
		}
		return core.Board{}, false
	}
	if u.Host == "mycareer.jobcloud.ch" && jobCloudPath.MatchString(u.Path) {
		return core.Board{Provider: "tech", Slug: "jobcloud"}, true
	}
	if ibmID(u) != "" {
		return core.Board{Provider: "tech", Slug: "ibm"}, true
	}
	for _, site := range techSites {
		home, _ := url.Parse(site.url)
		if u.Host != home.Host {
			continue
		}
		path := u.Path
		root := strings.TrimSuffix(home.Path, "/")
		if site.slug == "cembra" {
			if path != root && cembraID(path) == "" {
				continue
			}
		} else if site.slug == "mesoneer" {
			if u.RawPath != "" || path != root && !companyRole.MatchString(strings.TrimPrefix(path, "/de/job/")) {
				continue
			}
		} else if site.slug == "adesso-ch" {
			if u.RawPath != "" || path != root && u.String() != adessoCH && !adessoID.MatchString(strings.TrimPrefix(u.String(), adessoCH)) {
				continue
			}
		} else if site.slug == "rivero" {
			if u.RawPath != "" || path != "/" && path != "" && !postingUUID.MatchString(strings.TrimPrefix(path, "/jobs/")) {
				continue
			}
		} else if site.slug == "singularity" {
			if u.RawPath != "" || path != root && !companyRole.MatchString(strings.TrimPrefix(path, "/job-opportunities/")) {
				continue
			}
		} else if site.slug == "adcubum" {
			if u.RawPath != "" || path != root && !postingUUID.MatchString(strings.TrimPrefix(path, "/de/job/detail/")) {
				continue
			}
		} else if portal, ok := abacusPortals[site.slug]; ok {
			if u.RawPath != "" || path != root && !postingUUID.MatchString(strings.TrimPrefix(path, portal.prefix())) {
				continue
			}
		} else if site.slug == "galaxus" || site.slug == "migros-online" || site.slug == "migros" {
			if u.RawPath != "" || path != root && path != root+"/" && !swissRetailDetail(site.slug, path) {
				continue
			}
		} else if path != root && !strings.HasPrefix(path, root+"/") &&
			!naverDetail(u, site.slug) && radancySites[site.slug].key(u.EscapedPath()) == "" &&
			!(site.slug == "apple" && regexpApplePath.MatchString(path)) &&
			!(site.slug == "disney-research" && path == "/software-engineer/") &&
			!(site.slug == "amazon" && strings.HasPrefix(path, "/en/jobs/")) &&
			!(site.slug == "tencent" && (path == "/en-us/jobdesc.html" || path == "/zh-cn/jobdesc.html" || path == "/jobdesc.html") && jobNumber.MatchString(u.Query().Get("postId"))) &&
			!(site.slug == "snap" && path == "/job" && snapID.MatchString(u.Query().Get("id"))) &&
			!(site.slug == "atlassian" && atlassianPath.MatchString(path)) &&
			!(site.slug == "netris" && netrisPath.MatchString(path)) &&
			!(site.slug == "meta" && metaPath.MatchString(path)) {
			continue
		}
		return core.Board{Provider: "tech", Slug: site.slug}, true
	}
	return core.Board{}, false
}

// One bounded visit. Network errors leave the page pending and preserve
// positive reads. Only a complete inventory can prove a vacancy disappeared.
type visit struct {
	ctx    context.Context
	client http.Client
	board  core.Board
	batch  Batch
	reads  int
	// Only indexes with an absolute row cursor can resume inside a page.
	rowCursor bool
}

func (c *Client) nativeBoard(ctx context.Context, b core.Board, cursor Cursor) (Batch, error) {
	offset := cursor.Offset
	budget := 85 * time.Second
	// Apple uses absolute page numbers. A page may need twenty serial
	// detail checks and cannot resume in the middle after a timeout.
	if b.Provider == "tech" && b.Slug == "apple" {
		budget = 3 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	v := visit{ctx: ctx, client: *c.Public, board: b, batch: Batch{Page: &Page{}}}
	v.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	var err error
	switch b.Provider {
	case "ashby":
		err = v.ashbyHosted(offset)
	case "careers":
		err = v.careers(offset)
	case "yc":
		err = v.yc(offset)
	case "rippling":
		err = v.rippling(offset)
	case "factorial":
		err = v.factorial(offset)
	case "bamboohr":
		err = v.bamboo(offset)
	case "comeet":
		err = v.comeet()
	case "pinpoint":
		err = v.pinpoint()
	case "deel", "recruiterflow":
		err = v.structuredHiring(offset)
	case "trakstar":
		err = v.trakstar(offset)
	case "paylocity":
		err = v.paylocity(offset)
	case "adp":
		err = v.adp(offset)
	case "trinethire":
		err = v.trinet(offset)
	case "inhire":
		err = v.inhire(offset)
	case "lucca":
		err = v.lucca(offset)
	case "icims":
		err = v.icims(offset)
	case "phenom":
		err = v.phenom(cursor, &c.phenomMaps)
	case "humi":
		err = v.humi(offset)
	case "homerun":
		err = v.homerun(offset)
	case "talentio":
		err = v.talentio(offset)
	case "werecruit":
		err = v.werecruit(offset)
	case "greeting":
		err = v.greeting(offset)
	case "moka":
		err = v.moka()
	case "omnihr":
		err = v.omniHR(offset)
	case "pyjama":
		err = v.pyjama(offset)
	case "employmenthero":
		err = v.employmentHero(offset)
	case "keka":
		err = v.keka()
	case "zoho":
		err = v.zoho(offset)
	case "polymer":
		err = v.polymer(offset)
	case "dover":
		err = v.dover(offset)
	case "screenloop":
		err = v.screenloop(offset)
	case "join":
		err = v.joinBoard(offset)
	case "jazzhr", "kula", "manatal", "freshteam", "jobscore", "needle", "hiringthing", "ripplingats":
		err = v.hosted(offset)
	case "tech":
		if s, ok := naverCompany(b.Slug); ok {
			err = v.naver(s, offset)
			break
		}
		switch b.Slug {
		case "google":
			err = v.google(offset)
		case "apple":
			err = v.apple(offset)
		case "amazon":
			err = v.amazon(offset)
		case "ibm":
			err = v.ibm(offset)
		case "rakuten":
			err = v.rakuten(offset)
		case "meta", "arm", "zoom", "intuit", "sonypictures", "paloaltonetworks", "amgen", "zalando":
			err = v.listedDetails(offset)
		case "lgai":
			err = v.lgAI(offset)
		case "kakao":
			err = v.kakao()
		case "sk":
			err = v.sk(offset)
		case "tencent":
			err = v.tencent(offset)
		case "bytedance", "tiktok":
			err = v.byteDance(offset)
		case "cider":
			err = v.cider(cursor)
		case "protocol-labs":
			err = v.protocolLabs(offset)
		case "foodology":
			err = v.foodology(offset)
		case "rappi":
			err = v.rappi(offset)
		case "aleph-surgical":
			err = v.aleph(offset)
		case "galaxus", "migros", "migros-online":
			err = v.swissRetail(offset)
		case "infomaniak":
			err = v.infomaniak(offset)
		case "jobcloud":
			err = v.jobCloud(offset)
		case "ethz":
			err = v.ethZurich(offset)
		case "abacus", "deepcloud":
			err = v.abacus(offset)
		case "cembra":
			err = v.cembra(offset)
		case "epam-ch":
			err = v.epamCH()
		case "swisslog-ch":
			err = v.swisslogCH(offset)
		case "maptiler":
			err = v.mapTiler(offset)
		case "tufa":
			err = v.tufa(offset)
		case "eclectie":
			err = v.eclectie(offset)
		case "cursor", "galadyne", "untitled", "cygnvs", "netris", "snap", "atlassian", "shopify",
			"saphenia", "adcubum", "dream-machines", "rivero", "singularity", "adesso-ch", "logicstar", "aldine", "scait",
			"copebit", "cudos", "mesoneer", "ipt", "ringier", "panter", "scs", "deskbird", "digt-it", "disney-research",
			"srgssr", "onedoc", "css-ch", "generali-ch", "swica", "sensirion-ch":
			err = v.careersSite(offset)
		case "netflix", "microsoft", "nvidia", "qualcomm", "eightfold", "bostonscientific", "paypal", "autodesk", "globalfoundries", "micron", "hp", "dsm", "on-ch":
			err = v.eightfold(offset)
		default:
			err = ErrFeed
		}
	default:
		err = ErrFeed
	}
	p := v.batch.Page
	if err != nil {
		// If a detail read is throttled, the inventory and the verified
		// prefix still belong to this transaction. Never advance over the
		// failing record, a hole in the prefix or a page-number cursor.
		if end := offset + len(p.IDs); v.rowCursor && !p.Partial && end > offset && end < p.Total {
			p.RowOffset = offset
			v.batch.NextOffset = end
			return v.batch, err
		}
		return Batch{Ads: v.batch.Ads, Withdrawn: v.batch.Withdrawn}, err
	}
	if p.Total == 0 && !p.Partial && !p.Sample && offset == 0 && len(p.IDs) == 0 {
		v.batch.Page = nil
		v.batch.Complete = true
	} else if v.batch.NextOffset > 0 {
		v.batch.Warning = fmt.Sprintf("Read %d source records this visit. Sync in progress.", len(p.IDs))
	} else if offset == 0 && !p.Partial && !p.Sample && len(p.IDs) == p.Total {
		seen := make(map[string]bool, len(p.IDs))
		for _, id := range p.IDs {
			seen[id] = true
		}
		v.batch.Complete = len(seen) == p.Total
	}
	return v.batch, nil
}

func (v *visit) pace() error {
	if v.reads > 0 {
		select {
		case <-v.ctx.Done():
			return feedFailure(v.ctx.Err())
		case <-time.After(time.Second):
		}
	}
	v.reads++
	return nil
}

func (v *visit) get(raw string) ([]byte, error) {
	if err := v.pace(); err != nil {
		return nil, err
	}
	if strings.HasPrefix(raw, "https://www.careers.zoom.us/job-details/") || v.board.Provider == "hiringthing" || v.board.Provider == "ripplingats" || v.board.Provider == "trinethire" || v.board.Provider == "talentio" || v.board.Provider == "greeting" || v.board.Provider == "werecruit" || v.board.Provider == "ashby" || v.board.Provider == "factorial" {
		return readAs(v.ctx, &v.client, raw, "text/html", 5<<20)
	}
	return read(v.ctx, &v.client, raw, 5<<20)
}

// Record IDs before screening, including verified pipeline and expired
// records. A malformed record makes the whole scan unsuitable for removals.
func (v *visit) record(id string, j core.Listing) {
	if id == "" || len(id) > 180 || strings.ContainsRune(id, 0) {
		v.batch.Page.Partial = true
		return
	}
	v.batch.Page.IDs = append(v.batch.Page.IDs, id)
	if j.URL == "" {
		return
	}
	job, err := Validate(j)
	// Some published application forms explicitly specify hybrid work
	// without naming an office. Keep the verified arrangement and leave
	// the place empty so the listing cannot satisfy a location filter.
	knownWork := job.Work == "remote" || (job.Work == "hybrid" && (v.board.Provider == "talentio" || v.board.Provider == "greeting"))
	if err != nil || job.Company == "" || len(job.Description) < 30 || job.Location == "" && !knownWork {
		v.batch.Page.Partial = true
		return
	}
	today := time.Now().UTC()
	if postingEnded(job.Expires, today) || job.Published > today.Format(time.DateOnly) {
		return
	}
	v.batch.Ads = append(v.batch.Ads, Ad{job, v.board.Provider + ":" + v.board.Slug, id, 3})
}

func (v *visit) detail(raw string) ([]byte, error) {
	data, err := v.get(raw)
	var status *statusError
	if errors.As(err, &status) && (status.code == 404 || status.code == 410 || status.code >= 300 && status.code < 400) {
		v.batch.Page.Partial = true
		return nil, nil
	}
	return data, err
}

func datePart(s string) string {
	if t, err := time.Parse("02-Jan-2006", s); err == nil {
		return t.Format(time.DateOnly)
	}
	if len(s) >= 10 {
		if _, err := time.Parse(time.DateOnly, s[:10]); err == nil {
			return s[:10]
		}
	}
	return ""
}

// Require one public JobPosting and its canonical URL. A redirect, list
// page, multiple records or a different job ID is never vacancy evidence.
func officialPosting(data []byte, link string, suffix bool) (core.Listing, bool) {
	return postingDocument(data, link, suffix, "")
}

type postingMarkup struct {
	job                     jobLD
	canonical, ogURL, title string
	conflictingURL          bool
}

// A page may contain unrelated structured data, but it must describe a single vacancy.
func readPostingMarkup(data []byte, branded bool) (postingMarkup, bool) {
	var page postingMarkup
	var jobs []jobLD
	z := html.NewTokenizer(bytes.NewReader(data))
	for {
		t := z.Next()
		if t == html.ErrorToken {
			break
		}
		if t != html.StartTagToken && t != html.SelfClosingTagToken {
			continue
		}
		tok := z.Token()
		var rel, href, kind, property, content string
		for _, a := range tok.Attr {
			switch a.Key {
			case "type":
				kind = a.Val
			case "rel":
				rel = a.Val
			case "href":
				href = a.Val
			case "property":
				property = a.Val
			case "content":
				content = a.Val
			}
		}
		switch {
		case tok.Data == "meta" && property == "og:url":
			if content == "" || page.ogURL != "" && page.ogURL != content {
				page.conflictingURL = true
			}
			page.ogURL = content
		case tok.Data == "link" && rel == "canonical":
			if page.canonical != "" && page.canonical != href {
				return postingMarkup{}, false
			}
			page.canonical = href
		case branded && tok.Data == "title" && z.Next() == html.TextToken:
			if page.title != "" {
				return postingMarkup{}, false
			}
			page.title = z.Token().Data
		}
		if tok.Data == "script" && strings.EqualFold(kind, "application/ld+json") && z.Next() == html.TextToken {
			jobs = append(jobs, extract(z.Text(), 0)...)
		}
	}
	// On can publish both local and English descriptions of a single
	// position. Accept only the same canonical job in both languages.
	if len(jobs) == 2 && strings.HasPrefix(page.canonical, "https://jobs.on.com/careers/job/") {
		a, b := jobs[0], jobs[1]
		if string(a.Language) != `"en"` {
			a, b = b, a
		}
		var link, locale string
		if string(a.Language) != `"en"` || json.Unmarshal(b.Language, &locale) != nil || locale == "" || locale == "en" ||
			a.Employer.Name != "On" || json.Unmarshal(a.Link, &link) != nil || link != page.canonical || b.Desc == "" || page.conflictingURL {
			return postingMarkup{}, false
		}
		b.Desc, b.Language = a.Desc, a.Language
		if !reflect.DeepEqual(a, b) {
			return postingMarkup{}, false
		}
		jobs = []jobLD{a}
	}
	if len(jobs) != 1 {
		return postingMarkup{}, false
	}
	page.job = jobs[0]
	return page, true
}

func postingDocument(data []byte, link string, suffix bool, providerID string) (core.Listing, bool) {
	page, ok := readPostingMarkup(data, false)
	if !ok {
		return core.Listing{}, false
	}
	ld, canonical, ogURL := page.job, page.canonical, page.ogURL
	if strings.HasPrefix(link, "https://recruiterflow.com/") || strings.HasPrefix(link, "https://app.screenloop.com/") || strings.HasPrefix(link, "https://www.highstock.com/careers/") {
		if page.conflictingURL || (ogURL != "" && ogURL != link) {
			return core.Listing{}, false
		}
	}
	if strings.HasPrefix(link, "https://www.highstock.com/careers/") && canonical == "" {
		// Highstock identifies the listing by a UUID and an exact Open Graph URL.
		var key struct {
			Value string `json:"value"`
		}
		if json.Unmarshal(ld.Identifier, &key) != nil || !postingUUID.MatchString(key.Value) || ld.Employer.Name != "Highstock" {
			return core.Listing{}, false
		}
		canonical = ogURL
	}
	if strings.HasPrefix(link, "https://app.screenloop.com/") && canonical == "" {
		canonical = ogURL
	}
	if strings.HasPrefix(link, labJobs+"/openings/") {
		var key struct {
			Value string `json:"value"`
		}
		if json.Unmarshal(ld.Identifier, &key) != nil || key.Value == "" || link != labJobs+"/openings/"+key.Value {
			return core.Listing{}, false
		}
	}
	if strings.HasPrefix(link, "https://jobs.needle.so/") {
		var key struct {
			Value string `json:"value"`
		}
		if json.Unmarshal(ld.Identifier, &key) != nil || !postingUUID.MatchString(key.Value) || !strings.HasSuffix(link, "/"+key.Value) {
			return core.Listing{}, false
		}
	}
	if strings.HasPrefix(link, "https://careers.jobscore.com/") {
		var key struct {
			Value string `json:"value"`
		}
		if json.Unmarshal(ld.Identifier, &key) != nil || len(key.Value) != 22 || !strings.HasSuffix(link, "-"+key.Value) {
			return core.Listing{}, false
		}
	}
	if strings.HasPrefix(link, "https://recruiterflow.com/") || strings.HasPrefix(link, "https://jobs.deel.com/") {
		var identity struct {
			Value string `json:"value"`
		}
		if json.Unmarshal(ld.Identifier, &identity) != nil || identity.Value == "" {
			return core.Listing{}, false
		}
		// Recruiterflow publishes only an Open Graph URL. Also require the
		// tenant's structured posting identifier to match the listing ID.
		if strings.HasPrefix(link, "https://recruiterflow.com/") {
			id := link[strings.LastIndexByte(link, '/')+1:]
			if !strings.HasSuffix(identity.Value, "__"+id) {
				return core.Listing{}, false
			}
			if canonical == "" {
				canonical = ogURL
			}
		} else if !postingUUID.MatchString(identity.Value) || !strings.HasSuffix(link, "/job-details/"+identity.Value+"/overview") {
			return core.Listing{}, false
		}
	}
	valid := func(u string) bool {
		if suffix {
			u, _, _ = strings.Cut(u, "?")
		}
		return u == link || suffix && strings.HasPrefix(u, link+"-") && !strings.ContainsAny(u[len(link):], "/?#\\")
	}
	if strings.HasPrefix(link, pyjamaBase) {
		var key struct {
			Value int64 `json:"value"`
		}
		if json.Unmarshal(ld.Identifier, &key) != nil || key.Value <= 0 || strconv.FormatInt(key.Value, 10) != providerID {
			return core.Listing{}, false
		}
	} else if providerID != "" {
		// Freshteam publishes an opaque ID followed by a display name.
		// Only that final display name can differ from the requested slug.
		var u string
		if canonical != "" && canonical != link || json.Unmarshal(ld.Link, &u) != nil {
			return core.Listing{}, false
		}
		tail, ok := strings.CutPrefix(u, providerID)
		if !ok || tail == "" || strings.ContainsAny(tail, "/?#\\") {
			return core.Listing{}, false
		}
		canonical = link
		ld.Link = nil
	}
	if !valid(canonical) {
		return core.Listing{}, false
	}
	if len(ld.Link) > 0 {
		var u string
		if json.Unmarshal(ld.Link, &u) != nil || !valid(u) {
			return core.Listing{}, false
		}
	}
	return ld.datedListing(link)
}

func (ld jobLD) datedListing(link string) (core.Listing, bool) {
	j := ld.listing(link)
	for _, part := range []jsontext.Value{ld.Duties, ld.Qualifications} {
		for _, s := range many[string](part) {
			if extra := text(s); extra != "" {
				j.Description += "\n\n" + extra
			}
		}
	}
	j.Published = datePart(ld.Date)
	j.Expires = datePart(ld.Until)
	return j, j.Published != "" && (ld.Until == "" || j.Expires != "") && j.Company != "" && j.Title != "" && len(j.Description) >= 30
}

var (
	zalandoPath = regexp.MustCompile(`^/en/jobs/([1-9][0-9]{4,11})(?:-[A-Za-z0-9%_()*.-]{1,250})?$`)
	zoomPath    = regexp.MustCompile(`^/job-details/[a-z0-9-]+-jobs-([1-9][0-9]{4,11})$`)
	metaPath    = regexp.MustCompile(`^/profile/job_details/([1-9][0-9]{5,23})/$`)
	jobNumber   = regexp.MustCompile(`^[1-9][0-9]{4,23}$`)
)

func (v *visit) listedDetails(offset int) error {
	site := technologySite(v.board.Slug)
	home, _ := url.Parse(site.url)
	origin := "https://" + home.Host
	pattern, prefix, index := metaPath, "/profile/job_details/", site.url+"sitemap.xml"
	radancy := radancySites[site.slug]
	if radancy.path != nil {
		prefix, index = radancy.prefix, strings.TrimSuffix(site.url, "search-jobs")+"sitemap.xml"
	}
	switch site.slug {
	case "zalando":
		pattern, prefix, index = zalandoPath, "/en/jobs/", origin+"/sitemap.xml"
	case "zoom":
		pattern, prefix, index = zoomPath, "/job-details/", origin+"/sitemap.xml"
	}
	data, err := v.get(index)
	if err != nil {
		return err
	}
	var paths []jobLink
	err = sitemap(data, "", func(link string) {
		path, ok := strings.CutPrefix(link, origin)
		if site.slug != "meta" && ok && !strings.HasPrefix(path, prefix) {
			return
		}
		var id string
		if radancy.path != nil {
			id = radancy.key(path)
		} else if m := pattern.FindStringSubmatch(path); m != nil {
			id = m[1]
		}
		if !ok || id == "" {
			v.batch.Page.Partial = true
			return
		}
		paths = append(paths, jobLink{id: id, url: link})
	})
	if err != nil || len(paths) == 0 {
		return ErrFeed
	}
	start, end := v.window(offset, len(paths))
	for _, record := range paths[start:end] {
		id, link := record.id, record.url
		if site.slug == "zalando" {
			link = origin + prefix + id
		}
		data, err := v.detail(link)
		if err != nil {
			return err
		}
		if site.slug == "zalando" {
			j, ok := zalandoPosting(data, id, link)
			if !ok {
				v.batch.Page.Partial = true
				continue
			}
			v.record(id, j)
			continue
		}
		if radancy.code != nil {
			native, j, ok := radancyPosting(data, site, link)
			if !ok {
				v.batch.Page.Partial = true
				continue
			}
			v.record(native, j)
			continue
		}
		j, ok := officialPosting(data, link, false)
		if !ok || !strings.EqualFold(j.Company, site.name) {
			v.batch.Page.Partial = true
			continue
		}
		j.Company = site.name
		if site.slug == "zoom" && strings.HasPrefix(j.Location, "Remote ") {
			j.Work = "remote"
		}
		v.record(id, j)
	}
	return nil
}

type eightfoldOpening struct {
	Requisition jsontext.Value `json:"atsJobId"`
	Display     jsontext.Value `json:"displayJobId"`
	ID          jsontext.Value `json:"id"`
	Name        string         `json:"name"`
	Positions   []string       `json:"locations"`
	Standard    jsontext.Value `json:"standardizedLocations"`
	Link        string         `json:"positionUrl"`
	Canonical   string         `json:"canonicalPositionUrl"`
	Work        string         `json:"workLocationOption"`
	Flex        string         `json:"work_location_option"`
	Private     bool           `json:"isPrivate"`
}

type eightfoldIndex struct {
	Total *int               `json:"count"`
	Rows  []eightfoldOpening `json:"positions"`
}

var officeCountry = regexp.MustCompile(`(?:^|,\s*)([A-Z]{2})$`)

// On lists free-form display names alongside normalized offices. A posting
// can name both a Swiss office and a region such as "Europe". A region on
// its own cannot establish that the job is in, or outside, Switzerland.
func onSwissOffices(r eightfoldOpening) ([]string, error) {
	var offices []string
	if json.Unmarshal(r.Standard, &offices) != nil || len(offices) == 0 || len(offices) != len(r.Positions) {
		return nil, ErrFeed
	}
	var uncertain error
	for _, office := range offices {
		country := officeCountry.FindStringSubmatch(office)
		if country == nil {
			uncertain = ErrFeed
		} else if country[1] == "CH" {
			return offices, nil
		}
	}
	return nil, uncertain
}

func (v *visit) eightfold(offset int) error {
	site := technologySite(v.board.Slug)
	origin := strings.TrimSuffix(site.url, "/careers")
	domain := site.slug + ".com"
	if site.slug == "eightfold" {
		domain = "volkscience.com"
	} else if site.slug == "on-ch" {
		domain = "on.com"
	}
	path := "/api/pcsx/search?domain=" + domain + "&start=" + strconv.Itoa(offset)
	netflix := site.slug == "netflix"
	if netflix {
		path = "/api/apply/v2/jobs?domain=netflix.com&start=" + strconv.Itoa(offset) + "&num=10&sort_by=timestamp"
	}
	data, err := v.get(origin + path)
	if err != nil {
		return err
	}
	var page eightfoldIndex
	if netflix {
		err = json.Unmarshal(data, &page)
	} else {
		var result struct {
			Data eightfoldIndex `json:"data"`
		}
		err = json.Unmarshal(data, &result)
		page = result.Data
	}
	if err != nil || page.Total == nil || *page.Total < 0 || *page.Total > 50000 || page.Rows == nil || len(page.Rows) > 20 || len(page.Rows) > *page.Total {
		return ErrFeed
	}
	v.rowCursor = true
	v.batch.Page.Total = *page.Total
	if len(page.Rows) == 0 && *page.Total > 0 {
		if offset < *page.Total {
			return ErrFeed
		}
		v.batch.Page.Partial = true
		return nil
	}
	for _, r := range page.Rows {
		id := strings.Trim(string(r.ID), `"`)
		path := "/careers/job/" + id
		link := origin + path
		if !jobNumber.MatchString(id) || r.Name == "" || netflix && r.Canonical != link || !netflix && r.Link != path {
			v.batch.Page.Partial = true
			continue
		}
		_, companion := requisitionBoards["tech:"+site.slug]
		requireCode := companion || site.slug == "dsm"
		if requireCode {
			// The public page has a numerical Eightfold key. Store the
			// employer's requisition only when both index fields agree.
			var code, displayed string
			if json.Unmarshal(r.Requisition, &code) != nil || json.Unmarshal(r.Display, &displayed) != nil || code != displayed || !slug.MatchString(code) || site.slug == "dsm" && !jobNumber.MatchString(code) {
				v.batch.Page.Partial = true
				continue
			}
			// Keep the public Eightfold key for standalone boards.
			if companion {
				id = code
			}
		}
		if r.Private {
			v.record(id, core.Listing{})
			continue
		}
		if site.slug == "on-ch" {
			// Count foreign IDs for pagination without reading their details.
			offices, err := onSwissOffices(r)
			if err != nil {
				v.batch.Page.Partial = true
				continue
			}
			if len(offices) == 0 {
				v.record(id, core.Listing{})
				continue
			}
			r.Positions = offices
		}
		detail, err := v.detail(link)
		if err != nil {
			return err
		}
		j, ok := officialPosting(detail, link, true)
		if !ok || !strings.EqualFold(j.Company, site.name) && !(site.slug == "nvidia" && j.Company == "NVIDIA Corporation") ||
			requireCode && core.Fold(r.Name) != core.Fold(j.Title) {
			v.batch.Page.Partial = true
			continue
		}
		var places string
		for _, where := range r.Positions {
			places = addArea(places, strings.Join(strings.Fields(strings.ReplaceAll(where, ",", ", ")), " "))
		}
		if places != "" {
			j.Location = places
			j.Areas = places
		}
		if j.Work == "unknown" {
			j.Work = status(r.Work + r.Flex)
		}
		v.record(id, j)
	}
	if end := offset + len(page.Rows); end < *page.Total {
		v.batch.NextOffset = end
	}
	return nil
}

// Zalando's public board uses translated, sometimes truncated slugs in
// its sitemap. Both languages link to a numeric canonical requisition.
// Keep the employing entity, including subsidiaries, from that record.
func zalandoPosting(data []byte, id, link string) (core.Listing, bool) {
	var p struct {
		ID      string   `json:"id"`
		Title   string   `json:"title"`
		Closed  *bool    `json:"closed"`
		Offices []string `json:"offices"`
		Posting struct {
			ID     string `json:"Job_Req_Id"`
			Title  string `json:"Posting_Title"`
			Entity string `json:"Company"`
			Start  string `json:"Job_Posting_Start_Date"`
			Kind   string `json:"Time_Type"`
			State  string `json:"Job_Posting_Status"`
		} `json:"rawData"`
	}
	if json.Unmarshal(firstValue(flightData(data), "job", "{"), &p) != nil ||
		p.ID != id || p.Posting.ID != id || p.Closed == nil || *p.Closed ||
		p.Title == "" || p.Title != p.Posting.Title || p.Posting.Entity == "" ||
		datePart(p.Posting.Start) == "" || len(p.Offices) == 0 {
		return core.Listing{}, false
	}
	switch core.Fold(p.Posting.State) {
	case "in review", "posted", "open", "active", "published":
	default:
		return core.Listing{}, false
	}
	doc, err := html.Parse(bytes.NewReader(data))
	if err != nil {
		return core.Listing{}, false
	}
	var heading, canonical, apply bool
	j := core.Listing{URL: link, Company: p.Posting.Entity, Title: p.Title, Published: datePart(p.Posting.Start),
		Contract: contract(p.Posting.Kind), Location: strings.Join(p.Offices, " · ")}
	if slices.Contains(p.Offices, "Remote Work") {
		j.Work = "remote"
	}
elements:
	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}
		// Headings inside the employer's free-form description are not
		// page titles. Only the board's own header can confirm a title.
		if n.Data == "h1" || n.Data == "button" {
			for parent := range n.Ancestors() {
				if parent.Data == "article" {
					continue elements
				}
			}
		}
		switch n.Data {
		case "link":
			if attr(n, "rel") == "canonical" {
				if canonical || attr(n, "href") != link {
					return core.Listing{}, false
				}
				canonical = true
			}
		case "button":
			if nodeText(n) == "Apply" {
				apply = true
			}
		case "h1":
			if heading || strings.Join(strings.Fields(p.Title), " ") != nodeText(n) {
				return core.Listing{}, false
			}
			heading = true
		case "article":
			if j.Description != "" {
				return core.Listing{}, false
			}
			j.Description = jobText(n)
		}
	}
	return j, heading && canonical && apply && len(j.Description) >= 75
}
