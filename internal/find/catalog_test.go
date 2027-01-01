package find

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/trapped/jobs/internal/core"
)

func formerFixture(site, name, group string) string {
	return strings.Join([]string{formerKey(site, name), name, group, "", "", "-"}, "\t") + "\n"
}

func fixtureFS(rows map[string]string) fstest.MapFS {
	f := fstest.MapFS{}
	for name, data := range rows {
		f[name] = &fstest.MapFile{Data: []byte(data)}
	}
	return f
}

// Install before any worker starts. Tests changing process-wide startup
// settings run serially and restore the catalog when their subtests finish.
func useCatalog(t *testing.T, rows map[string]string) {
	t.Helper()
	prev := registry
	c, err := readCatalog(fixtureFS(rows))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { registry = prev })
	registry = c
}

func TestEmptyCatalog(t *testing.T) {
	prev := registry
	t.Cleanup(func() { registry = prev })
	if err := ConfigureCatalog(""); err != nil {
		t.Fatal(err)
	}
	members, err := Members()
	if err != nil || len(members)+len(Seeds())+len(InitialTopics())+len(InitialSources())+len(EmployerAliases()) != 0 || RegistryVersion() != "" || !slices.Equal(registry.discovery, []string{""}) {
		t.Fatal("unexpected startup data", err)
	}
	p := Policy()
	if p.IncludeAdapters || p.Platsbanken || len(p.InvestorFeeds)+len(p.FirstCheckFunds)+len(p.FirstVisitFunds)+len(p.NextVisitFunds)+len(p.RefreshFunds) != 0 {
		t.Fatal(p)
	}
	if len(registry.entries) == 0 {
		t.Fatal("supported adapters must still be discoverable")
	}
}

func TestFileCatalog(t *testing.T) {
	data := map[string]string{
		"settings.json":        `{"investorFeeds":["a16z-hiring"],"firstVisitFunds":["tech"]}`,
		"directory.tsv":        "greenhouse\tstudio\tStudio\r\n",
		"priority.tsv":         "greenhouse\tstudio\nashby\tcloud\tCloud\n",
		"portfolios.tsv":       "studio.example.org\tStudio\ttech\t\tgreenhouse:studio\t-\n",
		"topics.tsv":           "title\tData analyst\nemployer\tStudio\n",
		"discovery.txt":        "Product design\n",
		"employer_aliases.tsv": "old.example.org\tstudio.example.org\n",
	}
	useCatalog(t, data)
	want := []core.Board{{Provider: "greenhouse", Slug: "studio", Name: "Studio"}, {Provider: "ashby", Slug: "cloud", Name: "Cloud"}, {Provider: "eures", Slug: "portal", Name: "EURES · Central portal"}}
	if !slices.Equal(Seeds(), want) || !slices.Equal(InitialSources(), []string{"greenhouse:studio", "ashby:cloud"}) || !slices.Equal(registry.discovery, []string{"", "Product design"}) || len(InitialTopics()) != 2 || EmployerAliases()["old.example.org"] != "studio.example.org" {
		t.Fatal(Seeds(), InitialSources())
	}
	v := RegistryVersion()
	if v == "" {
		t.Fatal("missing catalog version")
	}
	c, err := readCatalog(fixtureFS(data))
	if err != nil || v != c.version {
		t.Fatal("unstable version", err)
	}
	data["topics.tsv"] = "title\tDesigner\n"
	c, err = readCatalog(fixtureFS(data))
	if err != nil || v == c.version {
		t.Fatal("configuration change missed", err)
	}
	p := Policy()
	p.InvestorFeeds[0] = "changed"
	Seeds()[0].Name = "changed"
	InitialTopics()[0].Term = "changed"
	InitialSources()[0] = "changed"
	EmployerAliases()["old.example.org"] = "changed"
	if Policy().InvestorFeeds[0] != "a16z-hiring" || Seeds()[0].Name != "Studio" || InitialTopics()[0].Term != "Data analyst" || InitialSources()[0] != "greenhouse:studio" || EmployerAliases()["old.example.org"] != "studio.example.org" {
		t.Fatal("catalog mutated")
	}
}

func TestCatalogRejectsInvalidInput(t *testing.T) {
	for name, cases := range map[string][]string{
		"settings.json":        {`{"unknown":true}`, `{"platsbanken":true,"platsbanken":false}`, "null", `{"investorFeeds":["yc"]}`, `{"investorFeeds":["*"]}`, `{"investorFeeds":["a16z-hiring","a16z-hiring"]}`, `{"investorFeeds":["sensitive"]}`, `{"refreshFunds":["sensitive"]}`},
		"directory.tsv":        {"sensitive\tstudio", "greenhouse\tstudio\nmalformed", "greenhouse\tstudio\ngreenhouse\tstudio", "yc\tsensitive", "greenhouse\tsensitive\t\x00", "greenhouse\tsensitive\t\xff"},
		"topics.tsv":           {"invalid\tsensitive", "title\tsensitive\ntitle\tSensitive", "title\tsensitive\n\nemployer\tstudio"},
		"employer_aliases.tsv": {"x.com\ty.com\ny.com\tz.com", "https://sensitive.com\tx.com", "x.com\tx.com"},
		"portfolios.tsv":       {"x.com\tStudio\tsensitive\t\t\t-", "x.com\tStudio\ttech\t\tsensitive:bad\t-"},
		"discovery.txt":        {"sensitive\n" + strings.Repeat("x", 71)},
		"cider.txt":            {"sensitive", "7777777777777777771\nwrong"},
		"wrong.txt":            {"sensitive"},
	} {
		for _, input := range cases {
			if _, err := readCatalog(fixtureFS(map[string]string{name: input})); err == nil || strings.Contains(strings.ToLower(err.Error()), "sensitive") {
				t.Errorf("%s unexpectedly accepted or disclosed private data: %v", name, err)
			}
		}
	}
}

func TestCatalogRoot(t *testing.T) {
	prev := registry
	t.Cleanup(func() { registry = prev })
	root := t.TempDir()
	var output strings.Builder
	file := filepath.Join(root, "directory.tsv")
	if err := os.WriteFile(file, []byte("ashby\tstudio\tStudio\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := CheckCatalog(root, &output); err != nil || output.String() != "boards=1 priority=0 companies=0 aliases=0 topics=0 discovery_terms=0 feeds=0 posting_hints=0 platsbanken=false\n" || strings.Contains(output.String(), "Studio") || registry != prev {
		t.Fatal("preview exposed or installed catalog data", err)
	}
	if err := ConfigureCatalog(root); err != nil || len(Seeds()) != 1 {
		t.Fatal(err)
	}
	before := registry
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("title\tExample\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "topics.tsv")); err != nil {
		t.Skip(err)
	}
	if err := ConfigureCatalog(root); err == nil || registry != before || strings.Contains(err.Error(), root) {
		t.Fatal("escaped catalog root or replaced active config", err)
	}
}
