package app

import (
	"context"
	_ "embed"
	"fmt"
	"html/template"
	"strings"
	"unicode"

	"github.com/trapped/jobs/internal/core"
)

//go:embed print/cv.css
var cvCSS string

func cvFilename(title string, rev int32) string {
	name := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			return r
		}
		return ' '
	}, title)
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		name = "CV"
	}
	return fmt.Sprintf("%s - v%d.pdf", name, rev)
}

func nonempty(separator string, values ...string) string {
	fields := []string{}
	for _, v := range values {
		if text := strings.TrimSpace(v); text != "" {
			fields = append(fields, text)
		}
	}
	return strings.Join(fields, separator)
}

var cvPage = template.Must(template.New("cv").Funcs(template.FuncMap{
	"join": nonempty,
	"lines": func(text string) []string {
		var lines []string
		for _, line := range strings.Split(text, "\n") {
			if s := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "•*- ")); s != "" {
				lines = append(lines, s)
			}
		}
		return lines
	},
	"entries": func(items []core.CareerEntry) []core.CareerEntry {
		var out []core.CareerEntry
		for _, v := range items {
			if nonempty("", v.Title, v.Organization, v.Location, v.Dates, v.Details) != "" {
				out = append(out, v)
			}
		}
		return out
	},
}).Parse(`<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none';style-src 'unsafe-inline'">
<style>@page{size:A4;margin:18mm 19mm}body{margin:0}` + cvCSS + `</style></head>
<body><main class="cvPage {{.Style}}">
<div class="cvIdentity"><h1>{{.Name}}</h1>
{{with .CV.Headline}}<p class="cvHeadline">{{.}}</p>{{end}}
{{with join " · " .Location .Email .Phone .Links}}<p class="cvContact">{{.}}</p>{{end}}</div>
{{with .CV.Summary}}<h2>Profile</h2><p>{{.}}</p>{{end}}
{{with entries .CV.Experience}}<h2>Experience</h2>{{template "group" .}}{{end}}
{{with entries .CV.Projects}}<h2>Projects</h2>{{template "group" .}}{{end}}
{{with entries .CV.Education}}<h2>Education</h2>{{template "group" .}}{{end}}
{{with .CV.Skills}}<h2>Skills</h2><p>{{.}}</p>{{end}}
{{with .CV.Additional}}<h2>Additional information</h2><p>{{.}}</p>{{end}}
</main></body></html>
{{define "group"}}{{range .}}<div class="cvItem">
{{with join " · " .Title .Organization}}<h3>{{.}}</h3>{{end}}
{{with join " · " .Dates .Location}}<p class="cvMeta">{{.}}</p>{{end}}
{{with lines .Details}}<ul>{{range .}}<li>{{.}}</li>{{end}}</ul>{{end}}
</div>{{end}}{{end}}`))

func (b *Browser) CV(ctx context.Context, in core.CareerDraft) ([]byte, error) {
	return b.print(ctx, cvPage, in)
}
