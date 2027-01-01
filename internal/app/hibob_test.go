package app

import (
	"strings"
	"testing"
)

func TestHiBobPageRequests(t *testing.T) {
	const origin = "https://xanadu.careers.hibob.com"
	const list = origin + "/api/job-ad"
	const locale = hiBobLocales + "/bob2-recruitment_pluralized/en.json"
	bundle := hiBobAssets + "/master-" + strings.Repeat("a", 40) + "/careers/main.011.js"
	tab := hiBobTab{publicTab: &publicTab{home: origin + "/jobs", origin: origin, rootFrame: "tab"}, ready: true}
	for _, tc := range []struct {
		kind, verb, url, frame string
		ok, observe            bool
	}{
		{"Document", "GET", tab.home, "tab", true, true},
		{"Fetch", "GET", list, "tab", true, true},
		{"XHR", "GET", origin + "/api/career-site", "tab", true, true},
		{"XHR", "GET", origin + "/api/toggles", "tab", true, false},
		{"Script", "GET", bundle, "tab", true, false},
		{"XHR", "GET", locale, "tab", true, false},
		{"XHR", "OPTIONS", locale, "tab", true, false},
		{"XHR", "OPTIONS", list, "tab", false, false},
		{"XHR", "POST", list, "tab", false, false},
		{"XHR", "GET", origin + "/api/apply", "tab", false, false},
		{"Fetch", "GET", list + "/apply", "tab", false, false},
		{"Fetch", "GET", list + "?lookup=employee", "tab", false, false},
		{"XHR", "GET", list, "frame", false, false},
		{"Fetch", "GET", "https://otrium.careers.hibob.com/api/job-ad", "tab", false, false},
		{"Script", "GET", strings.Replace(bundle, "careers/main", "careers/../other", 1), "tab", false, false},
		{"Script", "GET", strings.Replace(bundle, "front.hibob.com", "front.hibob.com.example", 1), "tab", false, false},
		{"Script", "GET", list, "tab", false, false},
		{"Script", "GET", locale, "tab", false, false},
		{"XHR", "POST", locale, "tab", false, false},
		{"XHR", "GET", locale + "?next=test", "tab", false, false},
		{"Document", "GET", tab.home + "/apply", "tab", false, false},
	} {
		p := pauseEvent{Type: tc.kind, Frame: tc.frame}
		p.Request.URL, p.Request.Method = tc.url, tc.verb
		item, ok := tab.allow(p)
		if ok != tc.ok || (item != nil) != tc.observe {
			t.Error(tc, ok, item)
		}
	}
}
