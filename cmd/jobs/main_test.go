package main

import (
	"strings"
	"testing"
)

func TestFlagsRequireExplicitConsent(t *testing.T) {
	for _, envvar := range []struct{ name, on, off string }{{"JOBS_CRAWL", "true", "false"}, {"DECISIONS", "on", "off"}} {
		for _, value := range []string{"", envvar.off, envvar.on, "invalid-input"} {
			t.Setenv(envvar.name, value)
			got, err := flag(envvar.name, envvar.on, envvar.off)
			if (value == envvar.on) != got || (value == "invalid-input") != (err != nil) || err != nil && strings.Contains(err.Error(), value) {
				t.Fatal(envvar.name, value, got, err)
			}
		}
	}
}
