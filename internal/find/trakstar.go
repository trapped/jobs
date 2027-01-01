package find

import (
	"encoding/xml"
	"regexp"
	"strings"
	"time"

	"github.com/trapped/jobs/internal/core"
)

// The RSS feed advertised on each Trakstar Hire careers page publishes
// full jobs. Its legacy Recruiterbox URLs are identifiers only. Construct
// every request and public job link on the tenant's HTTPS origin.
type trakstarFeed struct {
	XMLName  xml.Name `xml:"rss"`
	Channels []struct {
		Title   string `xml:"title"`
		Summary string `xml:"description"`
		Links   []struct {
			URL string `xml:"href,attr"`
			Rel string `xml:"rel,attr"`
		} `xml:"http://www.w3.org/2005/Atom link"`
		Jobs []struct {
			Title    string `xml:"title"`
			Link     string `xml:"link"`
			GUID     string `xml:"guid"`
			Body     string `xml:"description"`
			Posted   string `xml:"pubDate"`
			City     string `xml:"https://recruiterbox.com/rss/job/ locationCity"`
			State    string `xml:"https://recruiterbox.com/rss/job/ locationState"`
			Country  string `xml:"https://recruiterbox.com/rss/job/ locationCountry"`
			Contract string `xml:"https://recruiterbox.com/rss/job/ positionType"`
			Until    string `xml:"https://recruiterbox.com/rss/job/ closeDte"`
		} `xml:"item"`
	} `xml:"channel"`
}

var trakstarID = regexp.MustCompile(`^[a-zA-Z0-9]{5,32}$`)

func (v *visit) trakstar(offset int) error {
	if offset != 0 {
		return ErrFeed
	}
	board := BoardURL(v.board)
	data, err := v.get(board + "jobfeeds/" + v.board.Slug)
	if err != nil {
		return err
	}
	var feed trakstarFeed
	if xml.Unmarshal(data, &feed) != nil || len(feed.Channels) != 1 {
		return ErrFeed
	}
	ch := feed.Channels[0]
	employer, ok := strings.CutPrefix(ch.Title, "Jobs at ")
	if !ok || employer == "" || ch.Summary != "Current open positions at "+employer || len(ch.Links) != 1 || ch.Links[0].Rel != "self" || ch.Links[0].URL != "http://recruiterbox.com/jobfeeds/"+v.board.Slug || len(ch.Jobs) > 5000 {
		return ErrFeed
	}
	v.batch.Page.Total = len(ch.Jobs)
	for _, x := range ch.Jobs {
		path := "http://" + v.board.Slug + ".hire.trakstar.com/jobs/"
		id, ok := strings.CutPrefix(x.Link, path)
		posted, err := time.Parse(time.RFC1123Z, x.Posted)
		end := datePart(x.Until)
		if !ok || !trakstarID.MatchString(id) || x.GUID != x.Link || err != nil || x.Until != "" && end == "" {
			v.batch.Page.Partial = true
			continue
		}
		_, desc, ok := strings.Cut(x.Body, `<div id="job_description">`)
		if !ok {
			desc = x.Body
		}
		loc := location{City: x.City, Region: x.State, Country: x.Country}
		v.record(id, core.Listing{URL: board + "jobs/" + id + "/", Company: employer, Title: x.Title, Description: text(desc), Contract: contract(x.Contract), Work: status(x.City), Location: loc.String(), Published: posted.Format(time.DateOnly), Expires: end})
	}
	return nil
}
