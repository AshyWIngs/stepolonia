package platform

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/apiexamples"
	"stepolonia/apps/api/internal/content"
)

const homePath = "/api/v1/home"

type homeInput struct {
	Language string `query:"language" required:"true" doc:"Required BCP 47 language for the homepage and its cards, with no content fallback." example:"pl"`
}

type homeResponse content.PublicHomepage

func (homeResponse) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Description = "The published homepage introduction, section order and visible cards read from the same snapshot."
	nullableHomeIntro(schema)
	return schema
}

type homeOutput struct{ Body homeResponse }

func registerHome(api huma.API, reader *content.PublicReader, logger *slog.Logger) {
	huma.Register(api, huma.Operation{
		Tags: []string{publishedContentTag}, OperationID: "getHome", Method: http.MethodGet, Path: homePath,
		Summary:     "Get the published homepage and section cards",
		Description: "Returns the homepage in the exact requested content language. Each section shows up to its published card limit (1 to 12, default 3). Visible pins appear first in editorial order. Remaining places use the public collection order without duplicates. A missing introduction is null. The response requires no session and uses Cache-Control: no-store.",
		Responses:   homeResponses(api),
		Middlewares: huma.Middlewares{publicQuery(api, languageQueryKey)},
	}, func(ctx context.Context, input *homeInput) (*homeOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		home, err := reader.GetHome(ctx, input.Language)
		if err != nil {
			return nil, contentProblem(ctx, logger, err)
		}
		return &homeOutput{Body: homeResponse(home)}, nil
	})
}

func homeResponses(api huma.API) map[string]*huma.Response {
	const articlesSection = "articles"
	responses := homeProblemResponses(api)
	responses["200"] = &huma.Response{
		Description: "The introduction and ordered sections in the requested content language.",
		Content: map[string]*huma.MediaType{
			jsonMediaType: {
				Examples: map[string]*huma.Example{
					"published": {
						Summary: "An articles section with a published Polish card",
						Value: homeResponse{
							PublicHome: content.PublicHome{SectionOrder: content.HomeArticlesFirst, Intro: &content.PublicHomeIntro{
								Title: "Polskie historie", Body: "Poznaj historie polskich rodzin.",
							}},
							Sections: []content.PublicHomeSection{{Namespace: articlesSection, Slot: articlesSection, Items: []content.PublicItem{apiexamples.Article()}}},
						},
					},
					emptyExampleName: {
						Summary: "An active language with an empty section",
						Value: homeResponse{
							PublicHome: content.PublicHome{SectionOrder: content.HomeEventsFirst},
							Sections:   []content.PublicHomeSection{{Namespace: articlesSection, Slot: articlesSection, Items: []content.PublicItem{}}},
						},
					},
				},
			},
		},
	}
	return responses
}
