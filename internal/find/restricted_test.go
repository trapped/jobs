package find

import (
	"errors"
	"net/http"
	"testing"
)

func TestOfflineDirectory(t *testing.T) {
	// An empty transport cannot make network calls. Even a direct request
	// or redirect to a subdomain must stop before reaching that transport.
	for _, name := range []string{"ycombinator.com", "www.ycombinator.com", "JOBS.YCOMBINATOR.COM.:443"} {
		req, err := http.NewRequestWithContext(t.Context(), "GET", "https://"+name+"/", nil)
		if err != nil {
			t.Fatal(err)
		}
		if res, err := (&publicTransport{}).RoundTrip(req); !errors.Is(err, ErrURL) || res != nil {
			t.Fatal("expected blocked destination", err)
		}
	}
	out, err := Suggest(t.Context(), DirectoryQuery{Term: "https://www.ycombinator.com/companies/studio"})
	if err != nil || len(out.Employers) != 0 {
		t.Fatal("inactive board suggested", err)
	}
}
