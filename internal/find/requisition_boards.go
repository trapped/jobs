package find

import (
	"net/url"
	"strings"

	"github.com/trapped/jobs/internal/core"
)

// Only these employer feeds publish the Workday requisition ID as
// independent evidence. A board name, job title or similar URL is never
// sufficient to merge two roles.
var requisitionBoards = map[string]string{
	"tech:rakuten":                          "rakuten.wd1.RakutenInc",
	"phenom:www.pgcareers.com.global.en":    "pg.wd5.1000",
	"phenom:careers.ppg.com.us.en":          "ppg.wd5.PPG_CAREERS",
	"phenom:careers.circle.com.us.en":       "circle.wd1.Circle",
	"phenom:careers.blizzard.com.global.en": "xboxgaming.wd1.Blizzard_External_Careers",
	"phenom:careers.activision.com.us.en":   "xboxgaming.wd1.External",
	"phenom:careers.mastercard.com.us.en":   "mastercard.wd1.CorporateCareers",
	"phenom:careers.wbd.com.global.en":      "warnerbros.wd5.global",
	"phenom:careers.fisglobal.com.us.en":    "fis.wd5.SearchJobs",
	"phenom:careers.hpe.com.us.en":          "hpe.wd5.jobsathpe",

	"tech:amgen":            "amgen.wd1.Careers",
	"tech:paloaltonetworks": "paloaltonetworks.wd5.panwexternalcareers",
	"tech:sonypictures":     "spe.wd1.SonyPicturesEntertainment",
	"tech:paypal":           "paypal.wd1.jobs",
	"tech:autodesk":         "autodesk.wd1.Ext",
	"tech:globalfoundries":  "globalfoundries.wd1.External",
	"tech:micron":           "micron.wd1.External",
	"tech:hp":               "hp.wd5.ExternalCareerSite",
}

// Require the public origin and the expected single-job link even if
// a later import supplies a board key independently of the feed reader.
func companionLink(source, raw string) bool {
	if key, ok := strings.CutPrefix(source, "phenom:"); ok {
		site, known := phenomSites[key]
		home, _ := url.Parse(site.root)
		if !known || employerURL(home.Host, raw) == nil {
			return false
		}
		rest, ok := strings.CutPrefix(raw, site.root+"job/")
		id, title, found := strings.Cut(rest, "/")
		return ok && found && site.channel(id) == "" && slug.MatchString(id) && title != "" && !strings.Contains(title, "/")
	}
	handle, ok := strings.CutPrefix(source, "tech:")
	if !ok {
		return false
	}
	site := technologySite(handle)
	if radancy, ok := radancySites[handle]; ok {
		home, _ := url.Parse(site.url)
		path, match := strings.CutPrefix(raw, "https://"+home.Host)
		return match && radancy.key(path) != ""
	}
	n, ok := strings.CutPrefix(raw, site.url+"/job/")
	return site.slug != "" && ok && jobNumber.MatchString(n)
}

// CatalogIdentity returns a stable key and, where verified, a second
// source that can already have an observation for this requisition.
func (ad Ad) CatalogIdentity() (key, peer string) {
	if ad.Quality == 3 && slug.MatchString(ad.Native) {
		if site, ok := requisitionBoards[ad.Source]; ok && companionLink(ad.Source, ad.Job.URL) {
			peer = "workday:" + site
			return Hash(peer + ":" + ad.Native), peer
		}
		if handle, ok := strings.CutPrefix(ad.Source, "workday:"); ok {
			for partner, site := range requisitionBoards {
				if site == handle && workdayLink(core.Board{Provider: "workday", Slug: site}, ad.Native, ad.Job.URL) {
					return Hash(ad.Source + ":" + ad.Native), partner
				}
			}
		}
	}
	return Identity(ad.Job.URL), ""
}

// A Workday application link can add a numeric suffix to the display
// code. Retain the suffix exactly as the board's externalPath does.
func applicationRequisition(source, code, raw string) string {
	handle, ok := requisitionBoards[source]
	if !ok || !slug.MatchString(code) || !strings.HasPrefix(raw, "https://") {
		return ""
	}
	b := core.Board{Provider: "workday", Slug: handle}
	s := workdayOrigin(b)
	// HPE capitalizes the first letter only in the public apply link.
	if handle == "hpe.wd5.jobsathpe" {
		raw = strings.Replace(raw, "https://"+s.host+"/Jobsathpe/job/", "https://"+s.host+"/"+s.name+"/job/", 1)
	}
	detail := workdayDetail(s.host, s.name, code, raw)
	if i := strings.LastIndex(detail, "_"); i >= 0 && workdayLink(b, detail[i+1:], detail) {
		return detail[i+1:]
	}
	return ""
}
