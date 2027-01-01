package find

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/trapped/jobs/internal/core"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

const (
	PortalSource = "eures:portal"
	portalHome   = "https://europa.eu/eures/portal/jv-se/home?lang=en&pageCode=find_a_job"
	portalPath   = "/eures/portal/jv-se/jv-details/"
	portalAPI    = "https://europa.eu/eures/api/jv-searchengine/public/"
	portalSize   = 10
	portalPages  = 100
)

var (
	errPortalRecord = errors.New("unconfirmed EURES vacancy")
	portalTerm      = regexp.MustCompile(`^[\pL\pN.+#][\pL\pN\pM .+#&'’/-]*$`)
	portalKey       = regexp.MustCompile(`^[^\pC]{1,290} [1-9][0-9]{0,8}$`)
)

// EURES only receives public job terms explicitly tracked for this board.
// It never receives a candidate, a saved search or arbitrary API parameters.
type PortalQuery struct {
	Field, Term string
	Page        int
	Recheck     []string
}

// A title window is never an inventory. Only explicit withdrawals and
// deadlines from the detail service can retire existing portal records.
type PortalObservation struct {
	NextPage, Total int
	Gone            []string
}

func ValidPortalTerm(field, term string) bool {
	folded := core.Fold(term)
	return (field == "title" || field == "employer") && utf8.RuneCountInString(term) <= 70 &&
		portalTerm.MatchString(term) && len(strings.Fields(folded)) <= 8 && strings.Trim(folded, " +#") != ""
}

func (q PortalQuery) matches(title, employer string) bool {
	if q.Field == "latest" {
		return true
	}
	value := core.Fold(title)
	needle := core.Fold(q.Term)
	if q.Field == "employer" {
		return strings.Contains(" "+core.Fold(employer)+" ", " "+needle+" ")
	}
	for term := range strings.FieldsSeq(needle) {
		if !strings.Contains(" "+value+" ", " "+term+" ") {
			return false
		}
	}
	return true
}

func validPortalID(id string) bool {
	if len(id) > 400 {
		return false
	}
	raw, e := base64.RawURLEncoding.Strict().DecodeString(id)
	return e == nil && utf8.Valid(raw) && portalKey.Match(raw)
}

func portalLink(id string) string { return "https://europa.eu" + portalPath + id + "?lang=en" }

func portalID(u *url.URL) string {
	if u.Scheme != "https" || strings.ToLower(u.Host) != "europa.eu" || u.User != nil || u.RawPath != "" || u.Fragment != "" {
		return ""
	}
	id, ok := strings.CutPrefix(u.Path, portalPath)
	if !ok || !validPortalID(id) {
		return ""
	}
	return id
}

type portalKeyword struct {
	Word  string `json:"keyword"`
	Field string `json:"specificSearchCode"`
}

type portalSearch struct {
	Page        int             `json:"page"`
	Size        int             `json:"resultsPerPage"`
	Sort        string          `json:"sortSearch"`
	Language    string          `json:"requestLanguage"`
	Session     string          `json:"sessionId"`
	Keywords    []portalKeyword `json:"keywords"`
	Occupations []string        `json:"occupationUris"`
	Skills      []string        `json:"skillUris"`
	Experience  []string        `json:"requiredExperienceCodes"`
	Schedule    []string        `json:"positionScheduleCodes"`
	Sectors     []string        `json:"sectorCodes"`
	Education   []string        `json:"educationAndQualificationLevelCodes"`
	Offering    []string        `json:"positionOfferingCodes"`
	Locations   []string        `json:"locationCodes"`
	Flags       []string        `json:"euresFlagCodes"`
	Benefits    []string        `json:"otherBenefitsCodes"`
	Languages   []string        `json:"requiredLanguages"`
}

type portalIndex struct {
	Total *int `json:"numberRecords"`
	Rows  []struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Employer struct {
			Name string `json:"name"`
		} `json:"employer"`
	} `json:"jvs"`
}

// ErrPortalBusy is EURES' transient 400 response for an otherwise valid
// query. Invalid queries and provider limits must never trigger this retry.
var ErrPortalBusy = errors.New("EURES resource temporarily unavailable")

func portalPayload(ctx context.Context, client *http.Client, path string, payload []byte, limit int64) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		method := http.MethodGet
		var body io.Reader
		if payload != nil {
			method, body = http.MethodPost, bytes.NewReader(payload)
		}
		req, e := http.NewRequestWithContext(ctx, method, portalAPI+path, body)
		if e != nil {
			return nil, ErrFeed
		}
		req.Header.Set("Accept", "application/json")
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("User-Agent", "Jobs/1.0 (personal job search)")
		res, e := client.Do(req)
		if e != nil {
			return nil, ErrFeed
		}
		if res.StatusCode == http.StatusOK {
			raw, err := limited(res.Body, limit)
			res.Body.Close()
			return raw, err
		}
		status := providerError(res)
		if status.code != http.StatusBadRequest || res.Header.Get("Retry-After") != "" {
			res.Body.Close()
			return nil, status
		}
		raw, err := limited(res.Body, 1024)
		res.Body.Close()
		var failure struct {
			Type string `json:"errorType"`
		}
		if err != nil || json.Unmarshal(raw, &failure) != nil || failure.Type != "RESOURCE_UNAVAILABLE" {
			return nil, status
		}
		if attempt > 0 {
			return nil, ErrPortalBusy
		}
		select {
		case <-ctx.Done():
			return nil, ErrPortalBusy
		case <-time.After(5 * time.Second):
		}
	}
}

// Separate TITLE clauses intersect terms. A single multiword clause on
// the portal admits partial, fuzzy matches even with quotation marks.
func portalWindow(ctx context.Context, client *http.Client, q PortalQuery) (portalIndex, error) {
	var data portalIndex
	if q.Page < 1 || q.Page > portalPages || (!ValidPortalTerm(q.Field, q.Term) && !(q.Field == "latest" && q.Term == "" && q.Page == 1)) {
		return data, ErrFeed
	}
	in := portalSearch{Page: q.Page, Size: portalSize, Sort: "MOST_RECENT", Language: "en", Session: uuid.NewString()}
	for term := range strings.FieldsSeq(core.Fold(q.Term)) {
		key := portalKeyword{term, strings.ToUpper(q.Field)}
		if !slices.Contains(in.Keywords, key) {
			in.Keywords = append(in.Keywords, key)
		}
	}
	body, e := json.Marshal(in)
	if e != nil {
		return data, ErrFeed
	}
	raw, e := portalPayload(ctx, client, "jv-search/search", body, 4<<20)
	if e != nil {
		return data, e
	}
	if json.Unmarshal(raw, &data) != nil || data.Total == nil || *data.Total < 0 || *data.Total > 100_000_000 ||
		data.Rows == nil || len(data.Rows) > portalSize || len(data.Rows) > *data.Total || len(data.Rows) == 0 && (q.Page-1)*portalSize < *data.Total {
		return data, ErrFeed
	}
	return data, nil
}

type portalProfile struct {
	Title       string   `json:"title"`
	Posts       int      `json:"numberOfPosts"`
	Description string   `json:"description"`
	Deadline    *int64   `json:"lastApplicationDate"`
	Schedules   []string `json:"positionScheduleCodes"`
	Offering    string   `json:"positionOfferingCode"`
	Working     []string `json:"workingLanguageCodes"`
	Languages   []struct {
		Code     string `json:"languageCode"`
		Required string `json:"requiredSkillLevel"`
		Desired  string `json:"desiredSkillLevel"`
	} `json:"positionLanguages"`
	Employment struct {
		End *int64 `json:"endDate"`
	} `json:"employmentPeriod"`
	Employer struct {
		Name string `json:"name"`
	} `json:"employer"`
	Locations []struct {
		Country string `json:"countryCode"`
		City    string `json:"cityName"`
		Region  string `json:"region"`
	} `json:"locations"`
	Remuneration struct {
		Salaries []struct {
			Low    float64 `json:"minimumSalary"`
			High   float64 `json:"maximumSalary"`
			Code   string  `json:"currencyCode"`
			Period string  `json:"payingIntervalCode"`
			Kind   string  `json:"remunerationTypeCode"`
		} `json:"salaries"`
	} `json:"offeredRemunerationPackage"`
}

type portalRecord struct {
	ID        string                   `json:"id"`
	Reference string                   `json:"reference"`
	Partner   int                      `json:"connectionPointId"`
	Source    string                   `json:"source"`
	Created   int64                    `json:"creationDate"`
	Language  string                   `json:"preferredLanguage"`
	Profiles  map[string]portalProfile `json:"jvProfiles"`
}

func (p portalProfile) places() (string, string) {
	var places string
	for _, l := range p.Locations {
		r, e := language.ParseRegion(l.Country)
		if e != nil || !r.IsCountry() {
			continue
		}
		name := display.English.Regions().Name(r)
		city := strings.Join(strings.Fields(l.City), " ")
		if city != "" && !strings.EqualFold(city, l.Region) && !strings.EqualFold(city, name) {
			name = city + ", " + name
		}
		places = addArea(places, name)
	}
	first, others, _ := strings.Cut(places, " · ")
	return first, others
}

// Working language and preferred proficiency are separate from a
// required CEFR level. Never infer any of these from the ad's language.
func (p portalProfile) languageNotes() string {
	var lines []string
	add := func(label, code, level string) {
		base, err := language.ParseBase(code)
		if err != nil || base.String() == "und" || len(lines) >= 12 {
			return
		}
		name := display.English.Languages().Name(base)
		if name == "" {
			return
		}
		line := label + " · " + name
		if level != "" {
			upper := strings.ToUpper(level)
			if !slices.Contains([]string{"A1", "A2", "B1", "B2", "C1", "C2"}, upper) {
				return
			}
			line += " " + upper
		}
		if !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	for _, code := range p.Working {
		add("Working language", code, "")
	}
	for _, l := range p.Languages {
		if l.Required != "" {
			add("Required", l.Code, l.Required)
		}
		if l.Desired != "" && !strings.EqualFold(l.Required, l.Desired) {
			add("Preferred", l.Code, l.Desired)
		}
	}
	return strings.Join(lines, "\n")
}

// Do not read contacts, application instructions, embedded links or machine
// translations. Pick one publisher-supplied language profile as a unit.
func portalOffer(raw []byte, id string, today time.Time) (core.Listing, bool, error) {
	var d portalRecord
	var job core.Listing
	if json.Unmarshal(raw, &d) != nil || d.ID != id || !validPortalID(id) || d.Partner <= 0 || d.Source == "" ||
		base64.RawURLEncoding.EncodeToString([]byte(d.Reference+" "+strconv.Itoa(d.Partner))) != id ||
		d.Created < 946684800000 || d.Created > today.UTC().UnixMilli() {
		return job, false, ErrFeed
	}
	p, ok := d.Profiles[d.Language]
	if !ok && len(d.Profiles) == 1 {
		for _, x := range d.Profiles {
			p, ok = x, true
		}
	}
	if !ok {
		return job, false, ErrFeed
	}
	job.Published = time.UnixMilli(d.Created).UTC().Format(time.DateOnly)
	// An elapsed fixed term also rules out an offer, but its end is
	// never presented as the deadline for applying.
	for _, date := range []*int64{p.Deadline, p.Employment.End} {
		if date == nil {
			continue
		}
		if *date < 946684800000 || *date > 4102444800000 {
			return job, false, ErrFeed
		}
		end := time.UnixMilli(*date).UTC().Format(time.DateOnly)
		if date == p.Deadline {
			job.Expires = end
		}
		if postingEnded(end, today) {
			return job, true, nil
		}
	}
	job.URL = portalLink(id)
	job.Title = text(p.Title)
	job.Company = text(p.Employer.Name)
	job.Description = text(p.Description)
	job.Location, job.Areas = p.places()
	if p.Posts <= 0 || !VacancyTitle(core.Fold(job.Title)) || job.Location == "" || len(core.Fold(job.Description)) < 30 {
		return job, false, ErrFeed
	}
	switch core.Fold(job.Company) {
	case "", "unknown", "see description", "siehe beschreibung", "confidential", "anonymous", "not specified", "n a":
		return job, false, ErrFeed
	}
	job.Contract = contract(p.Offering)
	if len(p.Schedules) == 1 {
		if schedule := contract(p.Schedules[0]); schedule != "unknown" {
			if job.Contract != "unknown" && job.Contract != schedule {
				job.Description = "Employment · " + job.Contract + "\n\n" + job.Description
			}
			job.Contract = schedule
		}
	}
	if notes := p.languageNotes(); notes != "" {
		job.Description = notes + "\n\n" + job.Description
	}
	// Some partners label yearly pay as monthly. Preserve the published
	// numbers and score only a single, unambiguous annual base range.
	if len(p.Remuneration.Salaries) == 1 {
		s := p.Remuneration.Salaries[0]
		if s.Low > 0 && s.High >= s.Low && s.High <= 1e9 && currency.MatchString(s.Code) && slices.Contains([]string{"hour", "day", "week", "month", "year"}, s.Period) {
			if s.Period == "year" && (s.Kind == "" || s.Kind == "basepay") {
				job.Pay = band(s.Low, s.High, s.Code, "year")
			}
			if job.Pay.Low == 0 {
				job.Description = fmt.Sprintf("Reported pay · %g–%g %s per %s\n\n%s", s.Low, s.High, s.Code, s.Period, job.Description)
			}
		}
	}
	job, e := Validate(job)
	return job, false, e
}

func (c *Client) portalClient() *http.Client {
	client := *c.Public
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &client
}

func readPortalOffer(ctx context.Context, client *http.Client, id string) (core.Listing, bool, error) {
	if !validPortalID(id) {
		return core.Listing{}, false, ErrFeed
	}
	body, e := portalPayload(ctx, client, "jv/id/"+id+"?requestLang=en&preferredLang=null", nil, 1<<20)
	if e != nil {
		var status *statusError
		if errors.As(e, &status) && (status.code == http.StatusNotFound || status.code == http.StatusGone) {
			return core.Listing{}, true, nil
		}
		return core.Listing{}, false, e
	}
	job, gone, e := portalOffer(body, id, time.Now().UTC())
	if e != nil {
		return core.Listing{}, false, errPortalRecord
	}
	return job, gone, nil
}

// The search response narrows the ID set only. No search text survives.
// An older record gets checked directly, even if it has dropped off every
// first page. Network errors leave the page in place for a later retry.
func (c *Client) portal(ctx context.Context, q PortalQuery) (Batch, error) {
	if len(q.Recheck) > 4 {
		return Batch{}, ErrFeed
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	client := c.portalClient()
	data, e := portalWindow(ctx, client, q)
	if e != nil {
		return Batch{}, e
	}
	progress := &PortalObservation{Total: *data.Total, NextPage: 1}
	if q.Field != "latest" && q.Page < portalPages && q.Page*portalSize < progress.Total && len(data.Rows) != 0 {
		progress.NextPage = q.Page + 1
	}
	batch := Batch{Portal: progress}
	var ids []string
	for _, r := range data.Rows {
		if validPortalID(r.ID) && q.matches(r.Title, r.Employer.Name) && !slices.Contains(ids, r.ID) {
			ids = append(ids, r.ID)
		}
	}
	for _, id := range q.Recheck {
		if validPortalID(id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	// Persist positive confirmations even if a later read fails. Without
	// Portal metadata the transaction cannot advance a partial page or
	// infer a withdrawal for IDs we did not reach.
	for _, id := range ids {
		select {
		case <-ctx.Done():
			return Batch{Ads: batch.Ads}, ErrFeed
		case <-time.After(time.Second):
		}
		job, gone, err := readPortalOffer(ctx, client, id)
		if err != nil {
			var status *statusError
			if errors.Is(err, errPortalRecord) || errors.As(err, &status) && status.code >= 300 && status.code < 400 {
				continue
			}
			return Batch{Ads: batch.Ads}, err
		}
		if gone {
			progress.Gone = append(progress.Gone, id)
			continue
		}
		if job.Title != "" && (q.matches(job.Title, job.Company) || slices.Contains(q.Recheck, id)) {
			batch.Ads = append(batch.Ads, Ad{job, PortalSource, id, 3})
		}
	}
	batch.Warning = fmt.Sprintf("Checked %d records. %d verified on this pass.", len(ids), len(batch.Ads))
	return batch, nil
}
