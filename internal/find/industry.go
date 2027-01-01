package find

import (
	"regexp"

	"github.com/trapped/jobs/internal/core"
)

// Split the Oracle tenant, region and site without accepting an arbitrary
// URL, path, query string or a different service on the same host.
var oracleHandle = regexp.MustCompile(`^([a-z0-9][a-z0-9-]{0,62})\.fa\.([a-z0-9-]{2,20})\.([a-zA-Z0-9][a-zA-Z0-9_-]{0,60})$`)

func oracleSite(b core.Board) (string, string) {
	p := oracleHandle.FindStringSubmatch(b.Slug)
	return "https://" + p[1] + ".fa." + p[2] + ".oraclecloud.com", p[3]
}

// Only approved SuccessFactors hosts can be used to construct requests.
func sapHost(host string) bool {
	switch host {
	case "job.post.ch",
		"jobs.zkb.ch",
		"jobs.worldline.com",
		"careers.epfl.ch",
		"jobs.mobiliar.ch",
		"jobs.swisscard.ch",
		"careers.sbb.ch",
		"careers.hexagon.com",
		"careers.novonordisk.com",
		"jobs.lubrizol.com",
		"jobdetails.nestle.com",
		"careers.bachem.com",
		"careers.esteve.com",
		"jobsearch.grifols.com",
		"careers.endress.com",
		"careers.clariant.com",
		"basf.jobs",
		"jobs.danfoss.com",
		"jobs.boehringer-ingelheim.com":
		return true
	}
	return false
}
