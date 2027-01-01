package find

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// Phenom can host several employers under one DNS name. Each path here
// represents a single public brand. Require the search result and canonical
// structured detail to agree before accepting the requisition.
const inceptionPhenom = "careers.g42.ai.inception.global.en"

type phenomSite struct {
	root, site, brand, employer, domain string
}

const givaudanSite = "GIVGIVGB"

var phenomSites = map[string]phenomSite{
	"careers.givaudan.com.global.en": {"https://careers.givaudan.com/global/en/", givaudanSite, "", "Givaudan", "givaudan.com"},
	"www.pgcareers.com.global.en":    {"https://www.pgcareers.com/global/en/", "PGBPGNGLOBAL", "", "Procter & Gamble", "pgcareers.com"},
	"careers.ppg.com.us.en":          {"https://careers.ppg.com/us/en/", "PIIPIIUS", "", "PPG", "ppg.com"},
	"careers.circle.com.us.en":       {"https://careers.circle.com/us/en/", "CIICIRUS", "", "Circle", "circle.com"},
	"careers.activision.com.us.en":   {"https://careers.activision.com/", "ACPUUS", "", "Activision", "activision.com"},
	"careers.blizzard.com.global.en": {"https://careers.blizzard.com/global/en/", "BLENGLOBAL", "", "Blizzard Entertainment", "blizzard.com"},
	"careers.mastercard.com.us.en":   {"https://careers.mastercard.com/us/en/", "MASRUS", "", "Mastercard", "mastercard.com"},
	"careers.wbd.com.global.en":      {"https://careers.wbd.com/global/en/", "WAMEGLOBAL", "", "Warner Bros. Discovery", "wbd.com"},
	"careers.fisglobal.com.us.en":    {"https://careers.fisglobal.com/us/en/", "FIGLUS", "", "FIS Global", "fisglobal.com"},
	"careers.hpe.com.us.en":          {"https://careers.hpe.com/us/en/", "HPE1US", "", "HPE", "hpe.com"},
	inceptionPhenom:                  {"https://careers.g42.ai/inception/global/en/", "OGWOGJGLOBAL", "Inception42", "INCEPTION ARTIFICIAL INTELLIGENCE L.L.C - O.P.C", "inception42.ai"},
	"careers.tii.ae.us.en":           {"https://careers.tii.ae/us/en/", "TUYTIIGB", "", "Technology Innovation Institute", "tii.ae"},
}

// PhenomSources lists the fixed, independently hosted boards whose
// dedicated readers verify individual details on every short page.
func PhenomSources() []string {
	sources := make([]string, 0, len(phenomSites))
	for slug := range phenomSites {
		sources = append(sources, "phenom:"+slug)
	}
	slices.Sort(sources)
	return sources
}

func (site phenomSite) publicJob(r phenomRow) bool {
	if r.SiteType != "external" || r.Visibility != "External" {
		return false
	}
	region := "ENUS"
	if site.brand != "" || site.site == givaudanSite {
		var vis []string
		var req string
		if r.Locale != "en_GLOBAL" || json.Unmarshal(r.Requisition, &req) != nil || json.Unmarshal(r.JobVisibility, &vis) != nil {
			return false
		}
		if site.site == givaudanSite {
			if !jobNumber.MatchString(req) || !slices.Contains(vis, "external") {
				return false
			}
		} else if req != r.ID || !slices.Equal(vis, []string{"external", "inception"}) {
			return false
		}
		region = "ENGLOBAL"
	} else if r.Locale != "en_US" {
		return false
	}
	return r.ID != "" && len(r.ID) <= 14 && strings.Trim(r.ID, "0123456789") == "" && r.Brand == site.brand &&
		r.Seq == site.site+r.ID+"EXTERNAL"+region && r.Title != "" && datePart(r.Date) != ""
}

var simplePhenomTitle = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 -]{1,149}$`)

// A newly posted role can appear before the sitemap refreshes. Use
// the site's ID and simple title format only for these two brands.
// The document must still declare this exact canonical URL and ID.
func (site phenomSite) detailLink(r phenomRow) string {
	if !simplePhenomTitle.MatchString(r.Title) {
		return ""
	}
	id := r.ID
	if site.brand != "" || site.site == givaudanSite {
		id = r.Seq
	}
	return site.root + "job/" + id + "/" + strings.Join(strings.Fields(r.Title), "-")
}

func (site phenomSite) matches(ld jobLD, id string) bool {
	var key struct {
		Value string `json:"value"`
		Name  string `json:"name"`
	}
	return id != "" && ld.Employer.Name == site.employer && json.Unmarshal(ld.Identifier, &key) == nil && key.Value == id && key.Name == site.employer
}

var (
	pgMokaCode       = regexp.MustCompile(`^(?:CNJ|CNC|HKJ|TWJ)[0-9]{6}$`)
	ppgCandidateCode = regexp.MustCompile(`^P-[0-9]{6}$`)
)

// Some employers mix recruitment channels. Verify the ATS on the
// individual job when the public and underlying IDs may differ.
func (site phenomSite) channel(code string) string {
	switch {
	case site.site == givaudanSite:
		return "SUCCESSFACTORS"
	case site.site == "PGBPGNGLOBAL" && pgMokaCode.MatchString(code):
		return "MOKA"
	case site.site == "PIIPIIUS" && ppgCandidateCode.MatchString(code):
		return "CRM"
	}
	return ""
}

// Require the public detail to confirm the alternate channel independently
// of the search result, including the exact ID and application link.
func confirmChannel(data []byte, r phenomRow, channel string) bool {
	const field = `"jobDetail":`
	i := bytes.Index(data, []byte(field+`{"status":`))
	if i < 0 {
		return false
	}
	payload := data[i+len(field):]
	raw, err := jsontext.NewDecoder(bytes.NewReader(payload)).ReadValue()
	var d struct {
		Status int `json:"status"`
		Hits   int `json:"hits"`
		Total  int `json:"totalHits"`
		Data   struct {
			Job struct {
				ID     string `json:"jobId"`
				Req    string `json:"reqId"`
				Seq    string `json:"jobSeqNo"`
				Apply  string `json:"applyUrl"`
				ATS    string `json:"ats"`
				Source string `json:"source"`
			} `json:"job"`
		} `json:"data"`
	}
	if err != nil || json.Unmarshal(raw, &d) != nil || d.Status != 200 || d.Hits != 1 || d.Total != 1 {
		return false
	}
	j := d.Data.Job
	// Givaudan has separate public posting and SAP requisition IDs.
	// Match both with the provider's channel and sequence.
	if channel == "SUCCESSFACTORS" {
		var req string
		return json.Unmarshal(r.Requisition, &req) == nil && req != "" && j.ID == r.ID && j.Req == req && j.Seq == r.Seq && j.ATS == "SUCCESSFACTOR" && j.Source == channel
	}
	return j.ID == r.ID && j.Req == r.ID && j.Seq == r.Seq && j.Apply == r.Apply && j.ATS == channel && j.Source == channel
}

// Public requisition IDs are stable across the inventory and the
// detail. Some sites publish a different ID in the public URL.
func (site phenomSite) identity(handle string, r phenomRow) (native, token string) {
	source := "phenom:" + handle
	if _, paired := requisitionBoards[source]; !paired {
		if !site.publicJob(r) {
			return "", ""
		}
		if site.brand != "" || site.site == givaudanSite {
			return r.ID, r.Seq
		}
		return r.ID, r.ID
	}
	var reqID string
	var visibility []string
	if r.SiteType != "external" || r.Brand != "" || r.Title == "" || datePart(r.Date) == "" ||
		json.Unmarshal(r.JobVisibility, &visibility) != nil || !slices.Contains(visibility, "external") ||
		json.Unmarshal(r.Requisition, &reqID) != nil || r.ID != reqID || !slug.MatchString(reqID) {
		return "", ""
	}
	if site.channel(reqID) == "MOKA" {
		// The regional P&G feed uses Moka. Match both the recruiting
		// programme and the per-job UUID without following the apply link.
		root := "https://recruit.pg.com.cn/social-recruitment/pg/91934#/job/"
		if strings.HasPrefix(reqID, "CNC") {
			root = "https://recruit.pg.com.cn/campus-recruitment/pg/91935#/job/"
		}
		id, ok := strings.CutPrefix(r.Apply, root)
		if !ok || !postingUUID.MatchString(id) || r.Locale != "en_GLOBAL" || r.Seq != site.site+reqID+"EXTERNALENGLOBAL" ||
			len(visibility) != 1 || (r.Visibility != "" && r.Visibility != "External") {
			return "", ""
		}
		return reqID, reqID
	}
	// Blizzard publishes only a public channel list on some rows.
	// A missing visibility type must be backed by that single channel.
	if r.Visibility != "External" && !(r.Visibility == "" && site.site == "BLENGLOBAL" && len(visibility) == 1) {
		return "", ""
	}
	token = r.ID
	locale, suffix := "en_US", "ENUS"
	prefix, size := "", 7
	switch site.site {
	case "MASRUS":
		prefix, size = "R-", 6
	case "WAMEGLOBAL", "PGBPGNGLOBAL":
		prefix, size = "R", 9
		locale, suffix = "en_GLOBAL", "ENGLOBAL"
	case "PIIPIIUS":
		if site.channel(reqID) == "CRM" && r.Apply == "" && r.Locale == "en_US" &&
			r.Seq == site.site+strings.ReplaceAll(reqID, "-", "")+"EXTERNALENUS" {
			return reqID, r.Seq
		}
		prefix = "JR"
		size = len(reqID) - len(prefix)
		if size < 5 || size > 7 {
			return "", ""
		}
		token = r.Seq
	case "FIGLUS":
		prefix = "JR"
		suffix = ""
		token = r.Seq
	case "CIICIRUS":
		// Circle keeps -EG in the inventory, detail ID and URL token.
		// Only the Workday application code omits it.
		reqID = strings.TrimSuffix(reqID, "-EG")
		prefix, size = "JR", 6
		token = r.Seq
	case "ACPUUS":
		prefix, size = "R", 6
		suffix = ""
		token = r.Seq
	case "BLENGLOBAL":
		prefix, size = "R", 6
		locale, suffix = "en_GLOBAL", "ENGLOBAL"
	case "HPE1US":
	default:
		return "", ""
	}
	digits, ok := strings.CutPrefix(reqID, prefix)
	if !ok || len(digits) != size || strings.Trim(digits, "0123456789") != "" {
		return "", ""
	}
	seq := site.site + strings.ReplaceAll(r.ID, "-", "") + "EXTERNAL" + suffix
	if r.Locale != locale || r.Seq != seq {
		return "", ""
	}
	return applicationRequisition(source, reqID, r.Apply), token
}

// Public localized slugs may spell UTF-8 letters literally in HTML and
// as percent-encoded bytes in HTTP. Compare the full canonical URL.
func (site phenomSite) sameJob(raw, link string) bool {
	if !strings.HasPrefix(raw, site.root+"job/") {
		return false
	}
	if raw == link {
		return true
	}
	home, _ := url.Parse(site.root)
	u := employerURL(home.Host, raw)
	return u != nil && u.String() == link
}

func (site phenomSite) posting(data []byte, link, id string) (core.Listing, bool) {
	page, ok := readPostingMarkup(data, false)
	if !ok || !site.sameJob(page.canonical, link) || !site.matches(page.job, id) {
		return core.Listing{}, false
	}
	if len(page.job.Link) > 0 {
		var u string
		if json.Unmarshal(page.job.Link, &u) != nil || !site.sameJob(u, link) {
			return core.Listing{}, false
		}
	}
	return page.job.datedListing(link)
}

// Four sites put a sequence number in their public URL rather than
// the display code. Reconstruct only a search term. The response has
// to prove the exact code, external audience and original URL token.
func (site phenomSite) searchCode(token string) string {
	switch site.site {
	case "ACPUUS", "FIGLUS", "CIICIRUS", "PIIPIIUS":
		code := strings.TrimPrefix(token, site.site)
		suffix := "EXTERNAL"
		if site.site == "CIICIRUS" || site.site == "PIIPIIUS" {
			suffix += "ENUS"
		}
		code = strings.TrimSuffix(code, suffix)
		if site.site == "CIICIRUS" && strings.HasSuffix(code, "EG") {
			return strings.TrimSuffix(code, "EG") + "-EG"
		}
		if site.site == "PIIPIIUS" && strings.HasPrefix(code, "P") {
			return "P-" + code[1:]
		}
		return code
	}
	return token
}

// Workday appends a numeric suffix to some external IDs. Exclude both
// the external and display spellings from the recovery candidates.
func phenomUnseen(site phenomSite, links map[string]string, used map[string]bool) []string {
	display := make(map[string]bool, len(used))
	for id := range used {
		if i := strings.LastIndexByte(id, '-'); i > 1 && strings.Trim(id[i+1:], "0123456789") == "" {
			id = id[:i]
		}
		display[id] = true
	}
	var out []string
	for token := range links {
		code := site.searchCode(token)
		if slug.MatchString(code) && !display[strings.TrimSuffix(code, "-EG")] {
			out = append(out, token)
		}
	}
	slices.Sort(out)
	return out
}

// Phenom can reorder equal-ranked rows between calls. Replace a duplicate
// only after a single-code query proves the missing job is in the current
// index. The ordinary canonical detail check is still required. One extra
// request per repeated row bounds the work even if a site is changing.
func (v *visit) recoverPhenomRows(site phenomSite, links map[string]string, known []string, rows []phenomRow) error {
	used := make(map[string]bool, len(known)+len(rows))
	for _, id := range known {
		used[id] = true
	}
	var repeated []int
	for i, r := range rows {
		native, _ := site.identity(v.board.Slug, r)
		if native == "" {
			continue
		}
		if used[native] {
			repeated = append(repeated, i)
		} else {
			used[native] = true
		}
	}
	if len(repeated) == 0 {
		return nil
	}
	candidates := phenomUnseen(site, links, used)
	for j, i := range repeated {
		rows[i] = phenomRow{}
		if j >= len(candidates) {
			continue
		}
		token := candidates[j]
		code := site.searchCode(token)
		body, err := v.get(site.root + "search-results?keywords=" + url.QueryEscape(code))
		if err != nil {
			return err
		}
		hit, err := phenomResultPage(body)
		if err != nil {
			return err
		}
		if *hit.Total != 1 || len(hit.Data.Jobs) != 1 {
			continue
		}
		match := hit.Data.Jobs[0]
		native, found := site.identity(v.board.Slug, match)
		if match.ID == code && found == token && native != "" && !used[native] {
			rows[i] = match
			used[native] = true
		}
	}
	return nil
}

func (v *visit) phenom(cursor Cursor, cache *phenomCache) error {
	offset := cursor.Offset
	site, ok := phenomSites[v.board.Slug]
	if !ok {
		return ErrFeed
	}
	v.rowCursor = true
	c := &Client{Public: &v.client}
	if err := v.pace(); err != nil {
		return err
	}
	d, err := c.phenomRows(v.ctx, v.board, offset)
	if err != nil {
		return err
	}
	n, total := len(d.Data.Jobs), *d.Total
	if total < 1 || total > 15000 || n == 0 || n > 20 || offset+n > total {
		return ErrFeed
	}
	links, err := cache.links(v, site)
	if err != nil {
		return err
	}
	p := v.batch.Page
	p.Total, p.RowOffset = total, offset
	_, paired := requisitionBoards["phenom:"+v.board.Slug]
	// Only the employer's current results drive the inventory. Older
	// sitemap links are never evidence that a job is still open.
	if paired && len(links) == total && len(cursor.Known) == offset {
		if err := v.recoverPhenomRows(site, links, cursor.Known, d.Data.Jobs); err != nil {
			return err
		}
	}
	// Givaudan's public index and live SAP detail agree on both IDs.
	// Its sitemap also contains old links and only supplies navigation.
	if !paired && site.site != givaudanSite && len(links) > total {
		p.Partial = true
	}
	for _, r := range d.Data.Jobs {
		native, token := site.identity(v.board.Slug, r)
		if native == "" {
			p.Partial = true
			continue
		}
		link := links[token]
		if link == "" && !paired {
			link = site.detailLink(r)
		}
		if !strings.HasPrefix(link, site.root+"job/"+token+"/") {
			p.Partial = true
			continue
		}
		data, e := v.detail(link)
		if e != nil {
			return e
		}
		if channel := site.channel(r.ID); channel != "" {
			if !confirmChannel(data, r, channel) {
				p.Partial = true
				continue
			}
			if channel == "CRM" {
				// Candidate pools occupy a row but do not advertise a vacancy.
				v.record(native, core.Listing{})
				continue
			}
		}
		listing, ok := site.posting(data, link, r.ID)
		if !ok || !strings.EqualFold(text(listing.Title), text(r.Title)) {
			p.Partial = true
			v.record(native, core.Listing{})
			continue
		}
		// The index can preserve the original date when the detail is
		// republished. Both sources must already be public.
		first := datePart(r.Date)
		if max(first, listing.Published) > time.Now().UTC().Format(time.DateOnly) {
			v.record(native, core.Listing{})
			continue
		}
		listing.Published = min(first, listing.Published)
		if listing.Location == "" {
			listing.Location = r.Location
		}
		listing.Areas = strings.Join(r.Places, " · ")
		if site.brand != "" {
			listing.Company = site.brand
		}
		v.record(native, listing)
	}
	if offset+n < total {
		v.batch.NextOffset = offset + n
	}
	return nil
}

// Cache only URL lookups for the fixed set of employer sites. Results,
// titles and application links are fetched again on every visit.
type phenomCache struct {
	mu    sync.Mutex
	sites map[string]phenomIndex
}

type phenomIndex struct {
	links map[string]string
	until time.Time
}

func (c *phenomCache) links(v *visit, site phenomSite) (map[string]string, error) {
	c.mu.Lock()
	cached := c.sites[site.root]
	c.mu.Unlock()
	if time.Now().Before(cached.until) {
		return cached.links, nil
	}
	pages := []string{site.root + "sitemap.xml"}
	if site.site == "HPE1US" || site.site == "PIIPIIUS" || site.site == "PGBPGNGLOBAL" {
		data, err := v.get(site.root + "sitemap_index.xml")
		if err != nil {
			return nil, err
		}
		pages = nil
		invalid := false
		if err = sitemap(data, "index", func(link string) {
			if len(pages) >= 8 || link != site.root+"sitemap"+strconv.Itoa(len(pages)+1)+".xml" {
				invalid = true
				return
			}
			pages = append(pages, link)
		}); err != nil || invalid || len(pages) == 0 {
			return nil, ErrFeed
		}
	}
	u, _ := url.Parse(site.root)
	links := map[string]string{}
	for _, page := range pages {
		data, err := v.get(page)
		if err != nil {
			return nil, err
		}
		if err = addPhenomURLs(data, u.Host, u.Path, links); err != nil {
			return nil, err
		}
	}
	if len(links) == 0 {
		return nil, ErrFeed
	}
	c.mu.Lock()
	if c.sites == nil {
		c.sites = make(map[string]phenomIndex)
	}
	c.sites[site.root] = phenomIndex{links, time.Now().Add(30 * time.Minute)}
	c.mu.Unlock()
	return links, nil
}
