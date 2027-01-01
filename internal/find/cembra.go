package find

import (
	"encoding/json/v2"
	"strconv"
	"strings"
)

// Cembra publishes a schema.org DataFeed with the full description and
// structured address. It links back to a role by both URL and fragment.
const cembraHome = "https://careers.cembra.ch/"

func cembraID(path string) string {
	term, ok := strings.CutPrefix(path, "/jobs/")
	if !ok || !strings.HasSuffix(term, "/") {
		return ""
	}
	id, slug, ok := strings.Cut(strings.TrimSuffix(term, "/"), "/")
	if !ok || !postingNumber.MatchString(id) || slug == "" || strings.ContainsAny(slug, "/\\") {
		return ""
	}
	return id
}

func (v *visit) cembra(offset int) error {
	data, err := v.get(cembraHome + "jobs.feed.json")
	if err != nil {
		return err
	}
	var feed struct {
		Meta struct {
			Source string `json:"source"`
			Schema string `json:"schema"`
		} `json:"meta"`
		Type    string `json:"@type"`
		Count   int    `json:"numberOfItems"`
		Entries []struct {
			Type string `json:"@type"`
			Item struct {
				jobLD
				Ref string `json:"@id"`
			} `json:"item"`
		} `json:"dataFeedElement"`
	}
	if json.Unmarshal(data, &feed) != nil || feed.Meta.Source != cembraHome || feed.Meta.Schema != "https://schema.org/JobPosting" ||
		feed.Type != "DataFeed" || feed.Count < 1 || feed.Count > 1000 || feed.Count != len(feed.Entries) {
		return ErrFeed
	}
	seen := map[string]bool{}
	keys := make([]jobLink, feed.Count)
	for i, entry := range feed.Entries {
		r := entry.Item
		var link string
		var key struct {
			Name  string `json:"name"`
			Value int64  `json:"value"`
		}
		if entry.Type != "DataFeedItem" || string(r.Type) != `"JobPosting"` || r.Employer.Name != "Cembra Money Bank AG" ||
			json.Unmarshal(r.Link, &link) != nil || !strings.HasPrefix(link, cembraHome) || r.Ref != link+"#jobposting" ||
			json.Unmarshal(r.Identifier, &key) != nil || key.Name != r.Employer.Name || key.Value <= 0 {
			return ErrFeed
		}
		id := strconv.FormatInt(key.Value, 10)
		u := employerURL("careers.cembra.ch", link)
		if u == nil || cembraID(u.Path) != id || seen[id] {
			return ErrFeed
		}
		seen[id] = true
		keys[i] = jobLink{id: id, url: link}
	}
	start, end := v.window(offset, feed.Count)
	for i := start; i < end; i++ {
		j, ok := feed.Entries[i].Item.datedListing(keys[i].url)
		if !ok || j.Location == "" {
			v.batch.Page.Partial = true
			continue
		}
		v.record(keys[i].id, j)
	}
	return nil
}
