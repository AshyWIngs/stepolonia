package platform

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/apiexamples"
	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/publication"
)

type compositionRequest struct {
	TypeKey  string `path:"type_key" doc:"Registry key of the collection that owns the material." example:"article"`
	Slug     string `path:"slug" doc:"Current or historical slug of the translated material." example:"welcome"`
	Language string `query:"language" required:"true" doc:"Requested language of the published material and its layout." example:"pl"`
	View     string `query:"view" default:"detail" enum:"detail,card" example:"detail" doc:"Material or card presentation to resolve for this publication."`
}
type compositionOutput struct{ Body content.PublicComposition }
type compositionListOutput struct{ Body content.CompositionPage }

func registerCompositions(api huma.API, reader *content.PublicReader, logger *slog.Logger) {
	responses := func(list bool) map[string]*huma.Response {
		rs := problemResponses(api, 400, 404, 409, 503)
		item := apiexamples.Article()
		var sample any = content.PublicComposition{Item: (*content.CompositionItem)(&item), Sections: []content.ComposedSection{}}
		if list {
			sample = content.CompositionPage{DisplayName: "Artykuły", Items: []content.ComposedCard{{Item: content.CompositionItem(item), Sections: []content.CardSection{}}}, Sections: []content.CardSection{}}
		}
		rs["200"] = &huma.Response{Description: "Published presentation and permitted content in the exact requested language.", Content: map[string]*huma.MediaType{jsonMediaType: {Examples: map[string]*huma.Example{"standard": {Summary: "Published material using the standard presentation", Value: sample}}}}}
		return rs
	}
	huma.Register(api, huma.Operation{Tags: []string{publishedContentTag}, OperationID: "getComposition", Method: http.MethodGet, Path: "/api/v1/composition/{type_key}/{slug}", Summary: "Resolve a material presentation", Description: "Returns the visible blocks of the selected publication in the requested language. Language overrides take precedence over the shared collection template.", Responses: responses(false), Middlewares: huma.Middlewares{publicQuery(api, languageQueryKey, "view")}}, func(ctx context.Context, in *compositionRequest) (*compositionOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		out, err := reader.Composition(ctx, in.TypeKey, in.Language, in.Slug, in.View)
		if err != nil {
			return nil, contentProblem(ctx, logger, err)
		}
		return &compositionOutput{out}, nil
	})
	huma.Register(api, huma.Operation{Tags: []string{publishedContentTag}, OperationID: "getHomeComposition", Method: http.MethodGet, Path: "/api/v1/home/composition", Summary: "Resolve the assigned homepage", Description: "Uses the same detail presentation and translated publication as the assigned material's canonical page. The material is absent if its translation is unavailable.", Responses: responses(false), Middlewares: huma.Middlewares{publicQuery(api, languageQueryKey)}}, func(ctx context.Context, in *homeInput) (*compositionOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		out, err := reader.HomeComposition(ctx, in.Language)
		if err != nil {
			return nil, contentProblem(ctx, logger, err)
		}
		return &compositionOutput{out}, nil
	})
	huma.Register(api, huma.Operation{Tags: []string{publishedContentTag}, OperationID: "listCompositions", Method: http.MethodGet, Path: "/api/v1/composition/{type_key}", Summary: "Read a composed collection page", Description: "Resolves one visible page of material cards in the requested language with the collection list or card layout. Pagination uses the public listing order.", Responses: responses(true), Middlewares: huma.Middlewares{publicQuery(api, languageQueryKey, limitQueryKey, offsetQueryKey, publication.FromQuery, publication.BeforeQuery, publication.SortQuery)}}, func(ctx context.Context, in *contentListInput) (*compositionListOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		window, err := publication.ParseWindow(in.PublishedFrom, in.PublishedBefore, in.PublicationOrder)
		if err != nil {
			return nil, newProblem(http.StatusBadRequest, invalidParametersCode)
		}
		out, err := reader.ListCompositions(ctx, in.TypeKey, in.Language, content.Page{Limit: in.Limit, Offset: in.Offset, Publication: window})
		if err != nil {
			return nil, contentProblem(ctx, logger, err)
		}
		return &compositionListOutput{out}, nil
	})
}
