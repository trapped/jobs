package app

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/trapped/jobs/internal/db"
)

const apiPrefix = "/api/v1"

// Unstructured maps are used only to serialize the OpenAPI document.
type object = map[string]any
type routes struct {
	mux     *http.ServeMux
	schemas huma.Registry
	paths   map[string]object
	slots   chan struct{}
	uploads chan struct{}
}

func init() { huma.DefaultArrayNullable = false }
func newRoutes(app *App) *routes {
	a := &routes{http.NewServeMux(), huma.NewMapRegistry("#/components/schemas/", huma.DefaultSchemaNamer), map[string]object{}, make(chan struct{}, 12), make(chan struct{}, 1)}
	register(a, "workspace", app.Workspace)
	register(a, "search-progress", app.SearchProgress)
	register(a, "boards", app.Suggest)
	register(a, "catalog", app.Catalog)
	register(a, "retry-board", app.RetryBoard)
	register(a, "prioritize-board", app.PrioritizeBoard)
	register(a, "portfolios", app.Portfolios)
	register(a, "eures", app.TrackPortal)
	register(a, "details", app.Details)
	register(a, "request-description", app.RequestDescription)
	register(a, "profile", app.Profile)
	register(a, "career", app.Career)
	register(a, "save-career", app.SaveCareer)
	register(a, "assist-career", app.AssistCareer)
	register(a, "cv-pdf", app.ExportCV)
	register(a, "training", app.Training)
	register(a, "lesson", app.Lesson)
	register(a, "save-training", app.SaveTraining)
	register(a, "save-leetcode-log", app.SaveLeetCodeLog)
	register(a, "coach", app.Coach)
	register(a, "coach-interview", app.CoachInterview)
	register(a, "search", app.Search)
	register(a, "archive", app.Archive)
	register(a, "pin", app.Pin)
	register(a, "preview", app.Preview)
	register(a, "import", app.Import)
	register(a, "change", app.Change)
	register(a, "prepare", app.Prepare)
	register(a, "upload", app.Upload)
	register(a, "letter", app.Browser.PDF)
	register(a, "document", app.Document)
	return a
}

type DocumentRequest struct {
	Profile  string `json:"profile" format:"uuid"`
	Document string `json:"document" format:"uuid"`
}

func (a *App) Document(ctx context.Context, in DocumentRequest) ([]byte, error) {
	q := db.New(a.Pool)
	if _, e := q.Profile(ctx, in.Profile); e != nil {
		return nil, e
	}
	d, e := q.Document(ctx, db.DocumentParams{Profile: in.Profile, ID: in.Document})
	return d.Content, e
}

func schemaOf[T any](a *routes) *huma.Schema     { return a.schemas.Schema(reflect.TypeFor[T](), true, "") }
func content(kind string, s *huma.Schema) object { return object{kind: object{"schema": s}} }
func Schema() ([]byte, error) {
	a := newRoutes(&App{})
	doc, e := json.MarshalIndent(object{"openapi": "3.1.0", "info": object{"title": "Jobs", "version": "0.1.0"}, "servers": []object{{"url": apiPrefix}}, "paths": a.paths, "components": object{"schemas": a.schemas.Map()}}, "", "  ")
	return append(doc, '\n'), e
}

func register[I, O any](a *routes, name string, fn func(context.Context, I) (O, error)) {
	in := schemaOf[I](a)
	kind, out := "application/json", schemaOf[O](a)
	if reflect.TypeFor[O]() == reflect.TypeFor[[]byte]() {
		kind = "application/pdf"
		out = &huma.Schema{Type: "string", Format: "binary"}
	}
	a.paths["/"+name] = object{"post": object{"operationId": name, "requestBody": object{"required": true, "content": content("application/json", in)}, "responses": object{
		"200":     object{"description": "OK", "content": content(kind, out)},
		"default": object{"description": "Request failed", "content": content("application/json", schemaOf[Problem](a))},
	}}}
	limit := int64(2 << 20)
	slots := a.slots
	if name == "upload" {
		limit = 9 << 20
		slots = a.uploads
	}
	a.mux.HandleFunc("POST "+apiPrefix+"/"+name, func(w http.ResponseWriter, r *http.Request) {
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			fail(w, &Problem{429, "Jobs is busy. Try again shortly."})
			return
		}
		media, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if e != nil || media != "application/json" {
			fail(w, &Problem{415, "Use JSON."})
			return
		}
		b, e := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
		if e != nil {
			fail(w, &Problem{413, "Request too large."})
			return
		}
		var input I
		if e = decode(b, &input, a.schemas, in); e != nil {
			fail(w, e)
			return
		}
		if name == "letter" || name == "cv-pdf" {
			// Extend only this response, after validating and reading the entire request.
			_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(renderTimeout + 5*time.Second))
		}
		result, e := fn(r.Context(), input)
		if e != nil {
			fail(w, e)
			return
		}
		if data, ok := any(result).([]byte); ok {
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("Content-Disposition", "attachment; filename="+name+".pdf")
			_, _ = w.Write(data)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if e = jsonv2.MarshalWrite(w, result); e != nil {
			slog.Warn("response interrupted", "operation", name)
		}
	})
}
func asProblem(e error) *Problem {
	var p *Problem
	var pg *pgconn.PgError
	switch {
	case errors.As(e, &p):
	case errors.Is(e, pgx.ErrNoRows):
		p = missing
	case errors.Is(e, errRender):
		p = &Problem{503, "PDF rendering is unavailable. Try printing from this device."}
	case errors.Is(e, context.Canceled) || errors.Is(e, context.DeadlineExceeded):
		p = &Problem{504, "Operation timed out. Check its status before retrying."}
	case errors.As(e, &pg) && pg.Code == "23505":
		p = conflict
	default:
		code := "internal"
		if pg != nil {
			code = pg.Code
		}
		slog.Error("request failed", "category", fmt.Sprintf("%T", e), "code", code)
		p = &Problem{500, "Could not complete the request. Please reload and try again."}
	}
	return p
}

func fail(w http.ResponseWriter, e error) {
	p := asProblem(e)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(p.Status)
	_ = jsonv2.MarshalWrite(w, p)
}

// Enforce the generated contract at the HTTP boundary as well as in TS.
// json/v2 rejects duplicate names, invalid UTF-8 and unexpected members.
func decode[T any](b []byte, dst *T, reg huma.Registry, schema *huma.Schema) error {
	if err := jsonv2.Unmarshal(b, dst, jsonv2.RejectUnknownMembers(true)); err != nil {
		return invalid("Check the fields and types in the request.")
	}
	var raw any
	if err := json.Unmarshal(b, &raw); err != nil || raw == nil {
		return invalid("Expected a JSON object.")
	}
	result := &huma.ValidateResult{}
	huma.Validate(reg, schema, &huma.PathBuffer{}, huma.ModeWriteToServer, raw, result)
	if len(result.Errors) > 0 {
		var item *huma.ErrorDetail
		if errors.As(result.Errors[0], &item) && len(item.Location) < 140 {
			return invalid(fmt.Sprintf("Check %s. %s", item.Location, item.Message))
		}
		return invalid("Check the required fields and values.")
	}
	return nil
}
