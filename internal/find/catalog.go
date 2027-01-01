package find

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/trapped/jobs/internal/core"
)

// Adapter definitions describe supported URLs. Scheduling an adapter is a
// separate decision made by the operator at startup or through the UI.
type CrawlPolicy struct {
	IncludeAdapters bool     `json:"includeAdapters"`
	InvestorFeeds   []string `json:"investorFeeds"`
	Platsbanken     bool     `json:"platsbanken"`
	RefreshFunds    []string `json:"refreshFunds"`
	FirstCheckFunds []string `json:"firstCheckFunds"`
	FirstVisitFunds []string `json:"firstVisitFunds"`
	NextVisitFunds  []string `json:"nextVisitFunds"`
}

type CatalogTopic struct{ Field, Term string }

type catalog struct {
	memberCount                int
	policy                     CrawlPolicy
	entries                    []entry
	companies                  map[core.Board]string
	seeds                      []core.Board
	priority, discovery        []string
	topics                     []CatalogTopic
	portfolios, cider, version string
	aliases, former            map[string]string
}

// The process serves one workspace. Configuration is installed before
// starting the database workers or HTTP server and is immutable afterwards.
var registry *catalog

func init() {
	registry = defaultCatalog()
}

func defaultCatalog() *catalog {
	c := newCatalog()
	c.addAdapters(false)
	return c
}

func newCatalog() *catalog {
	return &catalog{companies: map[core.Board]string{}, aliases: map[string]string{}, former: map[string]string{}, discovery: []string{""}}
}

// ConfigureCatalog loads the entire catalog before publishing any of it.
// Call only at startup. No directory means no automatic enrollment.
func ConfigureCatalog(dir string) error {
	c, err := loadCatalog(dir)
	if err != nil {
		return err
	}
	registry = c
	return nil
}

func loadCatalog(dir string) (*catalog, error) {
	if dir == "" {
		return defaultCatalog(), nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.New("cannot open JOBS_CATALOG_DIR")
	}
	defer root.Close()
	return readCatalog(root.FS())
}

// CheckCatalog performs the same parsing as startup. Print aggregate counts
// only. A preview never installs the data, starts workers or needs a database.
func CheckCatalog(dir string, w io.Writer) error {
	c, err := loadCatalog(dir)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "boards=%d priority=%d companies=%d aliases=%d topics=%d discovery_terms=%d feeds=%d posting_hints=%d platsbanken=%t\n", len(c.seeds), len(c.priority), c.memberCount, len(c.aliases), len(c.topics), len(c.discovery)-1, len(c.policy.InvestorFeeds), len(strings.Fields(c.cider)), c.policy.Platsbanken)
	return err
}

func Policy() CrawlPolicy {
	p := registry.policy
	p.InvestorFeeds = slices.Clone(p.InvestorFeeds)
	p.RefreshFunds = slices.Clone(p.RefreshFunds)
	p.FirstCheckFunds = slices.Clone(p.FirstCheckFunds)
	p.FirstVisitFunds = slices.Clone(p.FirstVisitFunds)
	p.NextVisitFunds = slices.Clone(p.NextVisitFunds)
	return p
}
func InitialPostingHints() []string { return strings.Fields(registry.cider) }
func InitialSources() []string      { return slices.Clone(registry.priority) }
func InitialTopics() []CatalogTopic { return slices.Clone(registry.topics) }

func (c *catalog) addBoard(b core.Board, name string, enroll bool) {
	if _, ok := c.companies[b]; ok {
		return
	}

	c.companies[b] = name
	c.entries = append(c.entries, entry{Employer{name, b}, flatten(b.Slug), flatten(name)})
	if enroll {
		if name != b.Slug {
			b.Name = name
		}
		c.seeds = append(c.seeds, b)
	}
}

func readCatalog(dir fs.FS) (*catalog, error) {
	c := newCatalog()
	var version strings.Builder
	inputs := map[string]string{}
	for _, name := range []string{"settings.json", "directory.tsv", "priority.tsv", "portfolios.tsv", "employer_aliases.tsv", "topics.tsv", "discovery.txt", "cider.txt"} {
		data, err := catalogInput(dir, name)
		if err != nil {
			return nil, fmt.Errorf("cannot read catalog %s", name)
		}
		if data == "" {
			continue
		}
		inputs[name] = data
		version.WriteString(name + "=" + Hash(data) + "\n")
	}
	if len(inputs) == 0 {
		return nil, errors.New("no catalog files in JOBS_CATALOG_DIR")
	}
	if raw := inputs["settings.json"]; raw != "" {
		if !strings.HasPrefix(strings.TrimSpace(raw), "{") {
			return nil, errors.New("invalid catalog settings.json")
		}
		if err := json.Unmarshal([]byte(raw), &c.policy, json.RejectUnknownMembers(true)); err != nil {
			return nil, errors.New("invalid catalog settings.json")
		}
		if err := c.policy.validate(); err != nil {
			return nil, err
		}
	}
	entries := func(name string) []string {
		if inputs[name] == "" {
			return nil
		}
		return strings.Split(inputs[name], "\n")
	}
	for _, name := range []string{"directory.tsv", "priority.tsv"} {
		seen := map[core.Board]bool{}
		for i, line := range entries(name) {
			values := strings.Split(line, "\t")
			if len(values) < 2 || len(values) > 3 {
				return nil, fmt.Errorf("invalid %s row %d", name, i+1)
			}
			b := core.Board{Provider: values[0], Slug: values[1]}
			label := b.Slug
			if len(values) == 3 {
				label = values[2]
			}
			if !ValidBoard(b) || b.Provider == "yc" || strings.TrimSpace(label) == "" || utf8.RuneCountInString(label) > 120 || seen[b] {
				return nil, fmt.Errorf("invalid or duplicate board in %s row %d", name, i+1)
			}
			seen[b] = true
			if name == "priority.tsv" {
				c.priority = append(c.priority, strings.ToLower(b.Provider+":"+b.Slug))
			}
			c.addBoard(b, label, true)
		}
	}
	c.addAdapters(c.policy.IncludeAdapters)
	for i, line := range entries("employer_aliases.tsv") {
		old, site, ok := strings.Cut(line, "\t")
		if !ok || old == "" || site == "" || old == site || c.aliases[old] != "" || companyDomain(old) != old || companyDomain(site) != site {
			return nil, fmt.Errorf("invalid employer_aliases.tsv row %d", i+1)
		}
		c.aliases[old] = site
	}
	for _, site := range c.aliases {
		if c.aliases[site] != "" {
			return nil, errors.New("employer_aliases.tsv contains a chain or cycle")
		}
	}
	c.portfolios = inputs["portfolios.tsv"]
	members, err := parseMembers(c.portfolios)
	if err != nil {
		return nil, fmt.Errorf("invalid portfolios.tsv: %w", err)
	}
	c.memberCount = len(members)
	for _, m := range members {
		if site := m.FormerSite(); site != "" {
			c.former[site+"\t"+flatten(m.Name)] = m.Key
		}
	}
	topics := map[string]bool{}
	for i, line := range entries("topics.tsv") {
		field, term, ok := strings.Cut(line, "\t")
		key := field + "\t" + strings.ToLower(term)
		if !ok || !ValidPortalTerm(field, term) || topics[key] || i >= 64 {
			return nil, fmt.Errorf("invalid or duplicate topics.tsv row %d", i+1)
		}
		topics[key] = true
		c.topics = append(c.topics, CatalogTopic{field, term})
	}
	if len(c.topics) != 0 {
		c.addBoard(core.Board{Provider: "eures", Slug: "portal"}, "EURES · Central portal", true)
	}
	for i, term := range entries("discovery.txt") {
		if !ValidPortalTerm("title", term) || i >= 256 {
			return nil, fmt.Errorf("invalid discovery.txt row %d", i+1)
		}
		c.discovery = append(c.discovery, term)
	}
	for i, id := range entries("cider.txt") {
		if i >= 4096 || !feishuID(id) {
			return nil, fmt.Errorf("invalid cider.txt row %d", i+1)
		}
	}
	c.cider = inputs["cider.txt"]
	c.version = Hash(version.String() + fmt.Sprint(sharedOwners, techSites, icimsSites, phenomSites, feishuSites, hiBobSites, sharedBoards))
	return c, nil
}

func catalogInput(dir fs.FS, name string) (string, error) {
	const limit = 8 << 20
	meta, err := fs.Stat(dir, name)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil || !meta.Mode().IsRegular() || meta.Size() > limit {
		return "", ErrFeed
	}
	file, err := dir.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return "", ErrFeed
	}
	body, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(body) > limit || !utf8.Valid(body) {
		return "", ErrFeed
	}
	s := strings.TrimSuffix(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n")
	if strings.IndexFunc(s, func(r rune) bool { return r != '\t' && r != '\n' && unicode.IsControl(r) }) != -1 {
		return "", ErrFeed
	}
	return s, nil
}

func (p *CrawlPolicy) validate() error {
	for _, funds := range [][]string{p.RefreshFunds, p.FirstCheckFunds, p.FirstVisitFunds, p.NextVisitFunds} {
		for _, id := range funds {
			if _, ok := LookupNetwork(id); !ok {
				return errors.New("unknown priority group in settings.json")
			}
		}
	}
	supported := slices.DeleteFunc(InvestorFeeds(), func(id string) bool { return InvestorFund(id) == "yc" })
	active := map[string]bool{}
	for _, id := range p.InvestorFeeds {
		if !slices.Contains(supported, id) || active[id] {
			return errors.New("unsupported or duplicate investor feed in settings.json")
		}
		active[id] = true
	}
	return nil
}
