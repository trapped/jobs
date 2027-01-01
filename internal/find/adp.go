package find

import (
	"bytes"
	"encoding/json/v2"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/trapped/jobs/internal/core"
	"golang.org/x/net/html"
)

// ADP Workforce Now identifies career centers by two opaque IDs. Its job
// data often omits the employer name. Bind both IDs to links or embedded
// widgets on the employer's own site. A name from search is insufficient.
type adpSite struct{ name, cid, center, domain string }

var adpSites = map[string]adpSite{
	"aktis":              {"Aktis Oncology", "f39470e8-016d-43e9-96ad-3e19388afc17", "9200547490569_2", "aktisoncology.com"},
	"digitaldiagnostics": {"Digital Diagnostics", "4ae189bf-dc1b-40b9-bb3c-0ea2c250ff4e", "19000101_000001", "digitaldiagnostics.com"},
	"ellkay":             {"ELLKAY", "5154a6eb-14d1-4663-b31c-c91a4fc4a51a", "9200096284196_2", "ellkay.com"},
	"enzobiochem":        {"Enzo Biochem", "b28f4f01-4e63-421c-aefe-f4fe746a5516", "2000097597_2164", "enzo.com"},
	"everspin":           {"Everspin Technologies", "4216857b-b67f-4b35-bea7-b30f194f5496", "19000101_000001", "everspin.com"},
	"parrylabs":          {"Parry Labs", "af82a54b-ec37-4427-bf0e-6e7f353babc8", "9201267560603_3", "parrylabs.com"},
	"sortera":            {"Sortera Technologies", "7e0446cf-0d6c-4b7a-be2b-cf1aced27db3", "19000101_000003", "sorteraalloys.com"},
	"synchron":           {"Synchron", "d290c04e-0230-4cd9-8bf0-f116bfab1405", "19000101_000003", "synchron.com"},
	"tsconductor":        {"TS Conductor", "eee849ed-3684-4f60-bc80-eea09aeb8b18", "19000101_000001", "tsconductor.com"},
}

const (
	adpHost      = "https://workforcenow.adp.com"
	adpBoardPath = "/mascsr/default/mdf/recruitment/recruitment.html"
	adpIndex     = adpHost + "/mascsr/default/careercenter/public/events/staffing/v1/job-requisitions"
)

func adpBoard(u *url.URL) (core.Board, bool) {
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q["cid"]) != 1 || len(q["ccId"]) != 1 {
		return core.Board{}, false
	}
	for slug, s := range adpSites {
		if s.cid == q.Get("cid") && s.center == q.Get("ccId") {
			return core.Board{Provider: "adp", Slug: slug}, true
		}
	}
	return core.Board{}, false
}

func (s adpSite) query() string { return "?cid=" + s.cid + "&ccId=" + s.center + "&lang=en_US" }
func (s adpSite) listingURL(id string) string {
	link := adpHost + adpBoardPath + s.query()
	if id != "" {
		link += "&jobId=" + id
	}
	return link
}

type adpField struct {
	Name struct {
		Code string `json:"codeValue"`
	} `json:"nameCode"`
	Flag *bool  `json:"indicatorValue"`
	Text string `json:"stringValue"`
	Code string `json:"codeValue"`
}
type adpRate struct {
	Amount   float64 `json:"amountValue"`
	Currency string  `json:"currencyCode"`
}
type adpJob struct {
	Item        string `json:"itemID"`
	Requisition string `json:"clientRequisitionID"`
	Title       string `json:"requisitionTitle"`
	Body        string `json:"requisitionDescription"`
	Date        string `json:"postDate"`
	Locations   []struct {
		Name struct {
			Label string `json:"shortName"`
		} `json:"nameCode"`
	} `json:"requisitionLocations"`
	Pay struct {
		Low  adpRate `json:"minimumRate"`
		High adpRate `json:"maximumRate"`
	} `json:"payGradeRange"`
	Fields struct {
		Flags []adpField `json:"indicatorFields"`
		Text  []adpField `json:"stringFields"`
		Codes []adpField `json:"codeFields"`
	} `json:"customFieldGroup"`
}

var adpRemoteLabel = regexp.MustCompile(`(?m)^Location\s*[:–—-]\s*Remote(?:\s*[-,]\s*([A-Z]{2}))?[ \t]*$`)
var adpItem = regexp.MustCompile(`^[1-9][0-9]{0,20}_[1-9][0-9]{0,12}$`)

func (j adpJob) externalID() string {
	if !adpItem.MatchString(j.Item) || j.Title == "" || j.Requisition == "" || datePart(j.Date) == "" {
		return ""
	}
	external := false
	for _, f := range j.Fields.Flags {
		if f.Name.Code == "InternalPostingFlag" {
			if f.Flag == nil || *f.Flag {
				return ""
			}
			external = true
		}
	}
	if !external {
		return ""
	}
	id := ""
	for _, f := range j.Fields.Text {
		if f.Name.Code == "ExternalJobID" {
			if id != "" || !jobNumber.MatchString(f.Text) {
				return ""
			}
			id = f.Text
		}
	}
	return id
}

func (j adpJob) salary() core.Pay {
	low, high := j.Pay.Low, j.Pay.High
	if low.Currency != high.Currency {
		return core.Pay{}
	}
	period := ""
	for _, f := range j.Fields.Codes {
		if f.Name.Code == "SalaryType" {
			switch f.Code {
			case "AN":
				period = "year"
			case "HR":
				period = "hour"
			}
		}
	}
	return band(low.Amount, high.Amount, low.Currency, period)
}

// Some requisitions have no structured location on ADP. The Aktis
// directory publishes “Remote” on links to those exact job IDs.
func aktisRemote(data []byte, id, title string) bool {
	root, e := html.Parse(bytes.NewReader(data))
	if e != nil {
		return false
	}
	for a := range root.Descendants() {
		if a.Data != "a" || nodeText(a) != title+", Remote" {
			continue
		}
		u, ok := parseBoardURL(attr(a, "href"))
		if !ok || u.Host != "workforcenow.adp.com" || u.Path != adpBoardPath || u.Query().Get("jobId") != id {
			continue
		}
		if b, ok := adpBoard(u); ok && b.Slug == "aktis" {
			return true
		}
	}
	return false
}

func (v *visit) adp(offset int) error {
	site, ok := adpSites[v.board.Slug]
	if !ok {
		return ErrFeed
	}
	query := site.query() + "&locale=en_US"
	// ADP startSequence and $skip are both one-based.
	data, e := v.get(adpIndex + query + "&$top=20&$skip=" + strconv.Itoa(offset+1))
	if e != nil {
		return e
	}
	var page struct {
		Jobs []adpJob `json:"jobRequisitions"`
		Meta struct {
			Start int  `json:"startSequence"`
			Total *int `json:"totalNumber"`
		} `json:"meta"`
	}
	if json.Unmarshal(data, &page) != nil || page.Jobs == nil || page.Meta.Total == nil || *page.Meta.Total < 0 || *page.Meta.Total > 50000 || page.Meta.Start != offset+1 {
		return ErrFeed
	}
	start, end := v.window(offset, *page.Meta.Total)
	if len(page.Jobs) != end-start {
		return ErrFeed
	}
	var official []byte
	for _, r := range page.Jobs {
		id := r.externalID()
		if id == "" {
			v.batch.Page.Partial = true
			continue
		}
		if !VacancyTitle(core.Fold(r.Title)) {
			v.record(id, core.Listing{})
			continue
		}
		body, e := v.detail(adpIndex + "/" + id + query)
		if e != nil {
			return e
		}
		var job adpJob
		if json.Unmarshal(body, &job) != nil || job.externalID() != id || job.Item != r.Item || job.Requisition != r.Requisition || job.Title != r.Title {
			v.batch.Page.Partial = true
			continue
		}
		j := core.Listing{Title: job.Title, Company: site.name, Description: text(job.Body), URL: site.listingURL(id), Pay: job.salary(), Published: datePart(job.Date)}
		for _, l := range job.Locations {
			j.Areas = addArea(j.Areas, strings.TrimSpace(l.Name.Label))
		}
		if j.Areas == "" {
			if label := adpRemoteLabel.FindStringSubmatch(j.Description); label != nil {
				j.Work = "remote"
				j.Areas = addArea("Remote", label[1])
			}
		}
		j.Location = j.Areas
		if j.Location == "" && v.board.Slug == "aktis" {
			if official == nil {
				official, e = v.get("https://www.aktisoncology.com/join-us/")
				if e != nil {
					return e
				}
			}
			if aktisRemote(official, id, j.Title) {
				j.Location = "Remote"
				j.Work = "remote"
			}
		}
		v.record(id, j)
	}
	return nil
}
