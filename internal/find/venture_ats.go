package find

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"regexp"
	"strings"

	"github.com/trapped/jobs/internal/core"
)

var (
	postingUUID   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	postingNumber = regexp.MustCompile(`^[1-9][0-9]{0,20}$`)
	comeetBoard   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,80}\.[A-F0-9]{2}\.[A-F0-9]{3}$`)
	comeetID      = regexp.MustCompile(`^[A-F0-9]{2}\.[A-F0-9]{3}(?:-[A-F0-9]{2}\.[A-F0-9]{3})?$`)
	pinpointPath  = regexp.MustCompile(`^/(?:[a-z]{2}(?:-[a-zA-Z]{2})?/)?postings/([a-f0-9-]+)$`)
)

// A native inventory is authoritative only when the reader accounts for
// every advertised ID. Detail reads are bounded independently of list size.
func (v *visit) window(offset, total int) (int, int) {
	v.rowCursor = true
	v.batch.Page.Total = total
	if offset >= total {
		v.batch.Page.Partial = offset != 0
		return total, total
	}
	end := min(total, offset+20)
	if end < total {
		v.batch.NextOffset = end
	}
	return offset, end
}

type ripplingRef struct {
	ID    string `json:"uuid"`
	Title string `json:"name"`
	Link  string `json:"url"`
}
type ripplingJob struct {
	ripplingRef
	Board struct {
		Slug    string `json:"slug"`
		Title   string `json:"title"`
		Company string `json:"companyName"`
		Link    string `json:"boardURL"`
		Test    *bool  `json:"isTest"`
	} `json:"board"`
	Hidden      *bool  `json:"unlistedFromSearch"`
	Company     string `json:"companyName"`
	Description struct {
		Role    string `json:"role"`
		Company string `json:"company"`
	} `json:"description"`
	Locations []string `json:"workLocations"`
	Type      struct {
		Label string `json:"label"`
	} `json:"employmentType"`
	Ranges []struct {
		Place    string  `json:"location"`
		Remote   bool    `json:"isRemote"`
		Currency string  `json:"currency"`
		Period   string  `json:"frequency"`
		Low      float64 `json:"rangeStart"`
		High     float64 `json:"rangeEnd"`
	} `json:"payRangeDetails"`
}

func (j ripplingJob) matchesBoard(slug, board string) bool {
	if j.Board.Slug != slug || j.Board.Test == nil || *j.Board.Test {
		return false
	}
	if j.Board.Link == board {
		return true
	}
	// Some tenants publish a custom careers page as boardURL. This is
	// only a label. Never visit it or use it as the listing URL. Both
	// public ATS records must agree on the tenant, UUID, title and URL.
	switch slug + "/" + j.Company {
	case "rippling/Rippling":
		return j.Board.Link == "http://www.rippling.com/careers/open-roles" || j.Board.Link == "https://www.rippling.com/careers/open-roles"
	case "anaconda/Anaconda, Inc.":
		return j.Board.Link == "https://anaconda.com/careers"
	case "ares-interactive-careers/Ares Interactive":
		return j.Board.Link == "https://www.aresinteractive.com/careers"
	case "bioage-labs/BioAge Labs":
		return j.Board.Link == "https://bioagelabs.com/careers"
	case "edgedelta/Edge Delta, Inc.":
		return j.Board.Link == "https://edgedelta.com/company/careers"
	case "hearth-careers/Hearth":
		return j.Board.Link == "https://www.gethearth.com/careers/"
	case "positron/Positron AI":
		return j.Board.Link == "https://positron.ai/careers"
	case "tensorlake/Tensorlake Inc":
		return j.Board.Link == "https://www.tensorlake.ai/careers"
	case "nutrient/Nutrient":
		return j.Board.Link == "https://www.nutrient.io/company/careers"
	case "scope3pbc/Scope3 PBC":
		return j.Board.Link == "https://scope3.com/careers"
	case "sfr3-llc/SFR3":
		return j.Board.Link == "https://www.sfr3.com/careers"
	case "thoughtspot/ThoughtSpot":
		return j.Board.Link == "https://www.thoughtspot.com/careers"
	case "vividly/Vividly Inc":
		return j.Board.Link == "https://www.govividly.com/careers"
	case "wander/Wander":
		return j.Board.Link == "https://wander.com/careers"
	}
	return false
}

// Some employers put the complete job text in the company section and
// leave only routing hashtags (or nothing) in the role. Require matching
// organizations and distinct job-specific sections before using this text.
func (r ripplingJob) content() (string, bool) {
	role, about := text(r.Description.Role), text(r.Description.Company)
	if len(role) >= 30 {
		return role + "\n\n" + about, true
	}
	for _, field := range strings.Fields(role) {
		if !strings.HasPrefix(field, "#") {
			return "", false
		}
	}
	if r.Company == "" || r.Company != r.Board.Company || len(about) < 200 {
		return "", false
	}
	var summary, duties bool
	for line := range strings.SplitSeq(about, "\n") {
		heading := strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(line, ":"), "..."))
		switch strings.ReplaceAll(heading, "’", "'") {
		case "role summary", "the role", "about the role", "qualifications", "what you bring", "what you'll bring":
			summary = true
		case "responsibilities", "key responsibilities", "scope of work", "what you'll do", "what you'll own":
			duties = true
		}
	}
	return about, summary && duties
}

func (v *visit) rippling(offset int) error {
	board := BoardURL(v.board)
	api := "https://api.rippling.com/platform/api/ats/v1/board/" + v.board.Slug + "/jobs"
	data, err := v.get(api)
	if err != nil {
		return err
	}
	var refs []ripplingRef
	if json.Unmarshal(data, &refs) != nil || refs == nil || len(refs) > 5000 {
		return ErrFeed
	}
	// The index can repeat a UUID once per work location. The detail
	// supplies all its locations. Page by requisition and refuse conflicts.
	seen := make(map[string]ripplingRef, len(refs))
	unique := refs[:0]
	for _, r := range refs {
		if previous, exists := seen[r.ID]; exists {
			if previous != r {
				return ErrFeed
			}
			continue
		}
		seen[r.ID] = r
		unique = append(unique, r)
	}
	start, end := v.window(offset, len(unique))
	for _, r := range unique[start:end] {
		if !postingUUID.MatchString(r.ID) || r.Title == "" || r.Link != board+"/"+r.ID {
			v.batch.Page.Partial = true
			continue
		}
		if !VacancyTitle(core.Fold(r.Title)) {
			v.record(r.ID, core.Listing{})
			continue
		}
		data, err := v.detail(api + "/" + r.ID)
		if err != nil {
			return err
		}
		var job ripplingJob
		if json.Unmarshal(data, &job) != nil || job.ripplingRef != r || !job.matchesBoard(v.board.Slug, board) || job.Hidden == nil {
			v.batch.Page.Partial = true
			continue
		}
		if *job.Hidden {
			v.record(r.ID, core.Listing{})
			continue
		}
		// Agora leaves both companyName fields blank on its public
		// board. Accept its visible name only when the registered
		// employer, tenant and hosted board title agree.
		if strings.TrimSpace(job.Company) == "" && strings.TrimSpace(job.Board.Company) == "" &&
			job.Board.Link == board && job.Board.Title == v.board.Name && strings.EqualFold(job.Board.Title, v.board.Slug) {
			job.Company = job.Board.Title
		}
		body, ok := job.content()
		if !ok {
			v.batch.Page.Partial = true
			continue
		}
		places := strings.Join(job.Locations, " · ")
		j := core.Listing{URL: r.Link, Company: job.Company, Title: r.Title, Location: places, Areas: places, Work: workFromLocation(strings.Join(job.Locations, ";")), Description: body}
		// A repeated title in workLocations isn't a place. Keep only the
		// arrangement if the employer explicitly labels this role remote.
		if len(job.Locations) == 1 && strings.TrimSpace(places) == strings.TrimSpace(r.Title) {
			j.Location, j.Areas, j.Work = "", "", "unknown"
			if strings.Contains("\n"+body, "\nThis is a remote role ") {
				j.Work = "remote"
			}
		}
		switch job.Type.Label {
		case "SALARIED_FT", "HOURLY_FT":
			j.Contract = "full-time"
		case "SALARIED_PT", "HOURLY_PT":
			j.Contract = "part-time"
		default:
			j.Contract = contract(job.Type.Label)
		}
		for _, p := range job.Ranges {
			pay := band(p.Low, p.High, p.Currency, interval("1 "+p.Period))
			if len(job.Ranges) == 1 {
				j.Pay = pay
				if p.Remote && len(job.Locations) == 1 && job.Locations[0] == p.Place {
					j.Work = "remote"
				}
			} else if pay.Low > 0 && len(job.Ranges) <= 30 {
				j.Bands = append(j.Bands, core.SalaryBand{Label: Short(p.Place, 150), Pay: pay})
			}
		}
		v.record(r.ID, j)
	}
	return nil
}

type bambooOffice struct {
	City    string `json:"city"`
	State   string `json:"state"`
	Country string `json:"addressCountry"`
}

type bambooIndex struct {
	Meta struct {
		Total *int `json:"totalCount"`
	} `json:"meta"`
	Jobs []struct {
		ID     string       `json:"id"`
		Title  string       `json:"jobOpeningName"`
		Office bambooOffice `json:"location"`
		Remote *bool        `json:"isRemote"`
		Mode   string       `json:"locationType"`
	} `json:"result"`
}
type bambooDetail struct {
	Result struct {
		Job struct {
			Link     string       `json:"jobOpeningShareUrl"`
			Mode     string       `json:"locationType"`
			Title    string       `json:"jobOpeningName"`
			State    string       `json:"jobOpeningStatus"`
			Office   bambooOffice `json:"location"`
			Type     string       `json:"employmentStatusLabel"`
			Body     string       `json:"description"`
			Start    string       `json:"datePosted"`
			Location struct {
				Country  string `json:"country"`
				State    string `json:"state"`
				Province string `json:"province"`
				City     string `json:"city"`
			} `json:"atsLocation"`
		} `json:"jobOpening"`
	} `json:"result"`
}

func (v *visit) bamboo(offset int) error {
	board := BoardURL(v.board)
	data, err := v.get(board + "/list")
	if err != nil {
		return err
	}
	var page bambooIndex
	if json.Unmarshal(data, &page) != nil || page.Jobs == nil || page.Meta.Total == nil || *page.Meta.Total != len(page.Jobs) || len(page.Jobs) > 5000 {
		return ErrFeed
	}
	start, end := v.window(offset, len(page.Jobs))
	origin := strings.TrimSuffix(board, "/careers")
	for _, r := range page.Jobs[start:end] {
		if !postingNumber.MatchString(r.ID) || r.Title == "" {
			v.batch.Page.Partial = true
			continue
		}
		link := board + "/" + r.ID
		data, err := v.detail(link + "/detail")
		if err != nil {
			return err
		}
		var d bambooDetail
		if json.Unmarshal(data, &d) != nil {
			v.batch.Page.Partial = true
			continue
		}
		job := d.Result.Job
		// Some tenants capitalize the host in the share URL. Fold only
		// the ASCII origin and keep the path and requisition ID exact.
		site, ok := strings.CutSuffix(job.Link, "/careers/"+r.ID)
		if !ok || len(site) != len(origin) || !strings.EqualFold(site, origin) ||
			job.Title != r.Title || job.State != "Open" || datePart(job.Start) == "" {
			v.batch.Page.Partial = true
			continue
		}
		// BambooHR shows Remote and Hybrid even when the legacy
		// isRemote bit is null. Require agreement across the public list
		// and detail, and never turn a remote worker's office into a city.
		if r.Mode != job.Mode || r.Remote != nil && (r.Mode == "1" && !*r.Remote || r.Mode == "2" && *r.Remote) {
			v.batch.Page.Partial = true
			continue
		}
		work := ""
		switch {
		case r.Mode == "1" || r.Remote != nil && *r.Remote:
			work = "remote"
		case r.Mode == "2":
			work = "hybrid"
		}
		l := job.Location
		// Some tenants publish the underlying office in both documents
		// with an empty ATS override. Never combine unrelated locations.
		if l.City == "" && l.State == "" && l.Province == "" && l.Country == "" && work != "remote" &&
			r.Office.City != "" && job.Office.City == r.Office.City && job.Office.State == r.Office.State {
			l.City, l.State, l.Country = job.Office.City, job.Office.State, job.Office.Country
		}
		var parts []string
		for _, p := range []string{l.City, l.State, l.Province, l.Country} {
			if p = strings.TrimSpace(p); p != "" {
				parts = append(parts, p)
			}
		}
		j := core.Listing{Company: company(v.board), URL: link, Title: r.Title, Published: datePart(job.Start), Contract: contract(job.Type), Description: text(job.Body), Location: strings.Join(parts, ", "), Work: work}
		v.record(r.ID, j)
	}
	return nil
}

type comeetPosition struct {
	ID       string `json:"uid"`
	Title    string `json:"name"`
	Company  string `json:"company_name"`
	Internal *bool  `json:"is_internal"`
	Link     string `json:"url_comeet_hosted_page"`
	Contract string `json:"employment_type"`
	Work     string `json:"workplace_type"`
	Location struct {
		Name    string `json:"name"`
		Country string `json:"country"`
	} `json:"location"`
	Custom struct {
		Details []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"details"`
	} `json:"custom_fields"`
}

// Read one literal JSON value in the server-rendered page. Scripts and
// expressions are never executed.
func literal(data []byte, marker string) jsontext.Value {
	_, s, ok := bytes.Cut(data, []byte(marker))
	if !ok || bytes.Contains(s, []byte(marker)) {
		return nil
	}
	raw, err := jsontext.NewDecoder(bytes.NewReader(s)).ReadValue()
	if err != nil {
		return nil
	}
	return raw
}

func (v *visit) comeet() error {
	board := BoardURL(v.board)
	data, err := v.get(board)
	if err != nil {
		return err
	}
	var rows []comeetPosition
	if json.Unmarshal(literal(data, "COMPANY_POSITIONS_DATA = "), &rows) != nil || rows == nil || len(rows) > 4000 {
		return ErrFeed
	}
	v.batch.Page.Total = len(rows)
	for _, r := range rows {
		tail, ok := strings.CutPrefix(r.Link, board+"/")
		handle, id, _ := strings.Cut(tail, "/")
		if !ok || !pagePath.MatchString(handle) || !comeetID.MatchString(r.ID) || id != r.ID || r.Internal == nil {
			v.batch.Page.Partial = true
			continue
		}
		if *r.Internal {
			v.record(r.ID, core.Listing{})
			continue
		}
		var desc []string
		for _, part := range r.Custom.Details {
			if s := text(part.Value); s != "" {
				desc = append(desc, strings.TrimSpace(part.Name+"\n"+s))
			}
		}
		place := strings.Trim(strings.Join([]string{r.Location.Name, r.Location.Country}, ", "), ", ")
		v.record(r.ID, core.Listing{Company: r.Company, URL: r.Link, Title: r.Title, Location: place, Contract: contract(r.Contract), Work: status(r.Work), Description: strings.Join(desc, "\n\n")})
	}
	return nil
}

type pinpointIndex struct {
	Jobs []struct {
		ID               string `json:"id"`
		Title            string `json:"title"`
		Link             string `json:"url"`
		Path             string `json:"path"`
		Description      string `json:"description"`
		Responsibilities string `json:"key_responsibilities"`
		Skills           string `json:"skills_knowledge_expertise"`
		Benefits         string `json:"benefits"`
		Deadline         string `json:"deadline_at"`
		Contract         string `json:"employment_type"`
		Work             string `json:"workplace_type"`
		Location         struct {
			Name string `json:"name"`
		} `json:"location"`
	} `json:"data"`
}

func (v *visit) pinpoint() error {
	board := BoardURL(v.board)
	data, err := v.get(board + "postings.json")
	if err != nil {
		return err
	}
	var index pinpointIndex
	if json.Unmarshal(data, &index) != nil || index.Jobs == nil || len(index.Jobs) > 4000 {
		return ErrFeed
	}
	v.batch.Page.Total = len(index.Jobs)
	for _, r := range index.Jobs {
		path := pinpointPath.FindStringSubmatch(r.Path)
		if path == nil || !postingUUID.MatchString(path[1]) || !postingNumber.MatchString(r.ID) || r.Link != strings.TrimSuffix(board, "/")+r.Path || (r.Deadline != "" && datePart(r.Deadline) == "") {
			v.batch.Page.Partial = true
			continue
		}
		v.record(r.ID, core.Listing{Company: company(v.board), URL: r.Link, Title: r.Title, Location: r.Location.Name, Contract: contract(r.Contract), Work: status(r.Work), Expires: datePart(r.Deadline), Description: text(strings.Join([]string{r.Description, r.Responsibilities, r.Skills, r.Benefits}, "<br><br>"))})
	}
	return nil
}
