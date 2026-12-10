package platform

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/danielgtaylor/huma/v2"
)

func TestHomeQueryAndAvailability(t *testing.T) {
	handler := Handler(failingDatabase{}, nil, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	for _, test := range []struct {
		name, query, code string
		status            int
	}{
		{"missing language", "", invalidParametersCode, http.StatusBadRequest},
		{"empty language", "?language=", invalidParametersCode, http.StatusBadRequest},
		{"duplicate language", "?language=pl&%6canguage=ru", invalidParametersCode, http.StatusBadRequest},
		{"unknown parameter", "?language=pl&extra=value", invalidParametersCode, http.StatusBadRequest},
		{"malformed query", "?language=%zz", invalidParametersCode, http.StatusBadRequest},
		{"invalid language", "?language=pl_PL", "invalid_language", http.StatusBadRequest},
		{"database unavailable", "?language=pl", databaseUnavailableCode, http.StatusServiceUnavailable},
	} {
		for _, path := range []string{homePath, homeIntroPath} {
			t.Run(path+"/"+test.name, func(t *testing.T) {
				assertHomeProblem(t, handler, path+test.query, test.status, test.code)
			})
		}
	}
}

func assertHomeProblem(t *testing.T, handler http.Handler, path string, status int, code string) {
	t.Helper()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	if response.Code != status {
		t.Fatalf("status: got %d, want %d", response.Code, status)
	}
	if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get(contentTypeHeader) != problemJSONMediaType {
		t.Fatalf("unexpected response headers: %v", response.Header())
	}
	var problem publicProblem
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatal(err)
	}
	if problem.Code != code || problem.Status != status {
		t.Fatalf("unexpected response: %+v", problem)
	}
}

const (
	homeIntroResponseField = "intro"
	homeOrderResponseField = "section_order"
)

func TestHomeSectionsOpenAPI(t *testing.T) {
	_, api := newAPI(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	spec := api.OpenAPI()
	operation := spec.Paths[homePath].Get
	if operation.OperationID != "getHome" || len(operation.Parameters) != 1 || len(operation.Security) != 0 {
		t.Fatalf("unexpected homepage operation: %+v", operation)
	}
	assertRequiredLanguage(t, operation)
	assertPublicResponses(t, operation, "200", "400", "404", "503")
	registry := spec.Components.Schemas
	envelope := registry.SchemaFromRef(operation.Responses["200"].Content[jsonMediaType].Schema.Ref)
	assertPublicFields(t, registry, envelope, homeIntroResponseField, homeOrderResponseField, "sections")
	sections := envelope.Properties["sections"]
	section := registry.SchemaFromRef(sections.Items.Ref)
	assertPublicFields(t, registry, section, "items", "name", "namespace", "slot")
	if !slices.Equal(section.Properties["slot"].Enum, []any{"events", "articles"}) || section.Properties["namespace"].Pattern == "" {
		t.Fatal("a homepage section must distinguish its slot and supported collection namespace")
	}
	if cards := section.Properties["items"]; cards.Type != huma.TypeArray || cards.MaxItems == nil || *cards.MaxItems != 12 {
		t.Fatal("a homepage section must expose an array bounded to twelve cards")
	}
}

func TestHomeIntroOpenAPI(t *testing.T) {
	_, api := newAPI(nil, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	spec := api.OpenAPI()
	operation := spec.Paths[homeIntroPath].Get
	if operation.OperationID != "getHomeIntro" || len(operation.Parameters) != 1 || len(operation.Responses) != 4 || len(operation.Security) != 0 {
		t.Fatalf("unexpected home intro operation: %+v", operation)
	}
	assertRequiredLanguage(t, operation)
	assertPublicResponses(t, operation, "200", "400", "404", "503")
	registry := spec.Components.Schemas
	envelope := registry.SchemaFromRef(operation.Responses["200"].Content[jsonMediaType].Schema.Ref)
	assertPublicFields(t, registry, envelope, homeIntroResponseField, homeOrderResponseField)
	if !slices.Equal(envelope.Required, []string{homeIntroResponseField, homeOrderResponseField}) {
		t.Fatal("intro and section order must be present in every successful response")
	}
	order := envelope.Properties[homeOrderResponseField]
	if order.Type != huma.TypeString || !slices.Equal(order.Enum, []any{"events_first", "articles_first"}) {
		t.Fatalf("unexpected section order contract: %+v", order)
	}
	options := envelope.Properties[homeIntroResponseField].OneOf
	if len(options) != 2 || options[0].Ref == "" || options[1].Type != huma.TypeNull {
		t.Fatal("intro must contain a published introduction or null")
	}
	intro := registry.SchemaFromRef(options[0].Ref)
	assertPublicFields(t, registry, intro, "body", "disable_cover", "hero", "title")
	for _, field := range []string{"body", "title"} {
		if !slices.Contains(intro.Required, field) || intro.Properties[field].Type != huma.TypeString {
			t.Errorf("a published introduction requires a text %s", field)
		}
	}
	assertPublicHomeHeroSchema(t, registry, intro)
}

func assertPublicHomeHeroSchema(t *testing.T, registry huma.Registry, intro *huma.Schema) {
	t.Helper()
	if slices.Contains(intro.Required, "hero") {
		t.Fatal("older homepage snapshots can omit the editorial hero")
	}
	hero := registry.SchemaFromRef(intro.Properties["hero"].Ref)
	assertPublicFields(t, registry, hero, "cover", "date", "eyebrow", "lead", "primary", "secondary")
	if slices.Contains(hero.Required, "date") || hero.Properties["date"].Format != "date-time" {
		t.Fatal("the homepage date is an optional timestamp")
	}
	for _, field := range []string{"primary", "secondary"} {
		link := registry.SchemaFromRef(hero.Properties[field].Ref)
		assertPublicFields(t, registry, link, "label", "section")
		if !slices.Equal(link.Properties["section"].Enum, []any{"articles", "events"}) {
			t.Fatalf("unexpected homepage destinations: %+v", link.Properties["section"])
		}
	}
}
