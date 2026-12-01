package platform

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/content"
)

const homeIntroPath = "/api/v1/home-intro"

type homeIntroInput struct {
	Language string `query:"language" required:"true" doc:"Required BCP 47 content language, normalized by the server. The introduction uses this exact language." example:"pl"`
}

type homeIntroResponse content.PublicHome

func (homeIntroResponse) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Description = "The published homepage introduction and the order of the homepage sections for an active content language."
	nullableHomeIntro(schema)
	return schema
}

func nullableHomeIntro(schema *huma.Schema) {
	// Huma's nullable tag supports scalars. Describe the nullable object with a union.
	intro := schema.Properties["intro"]
	schema.Properties["intro"] = &huma.Schema{
		Description: intro.Description,
		OneOf:       []*huma.Schema{{Ref: intro.Ref}, {Type: huma.TypeNull}},
	}
}

type homeIntroOutput struct{ Body homeIntroResponse }

func registerHomeIntro(api huma.API, reader *content.PublicReader, logger *slog.Logger) {
	huma.Register(api, huma.Operation{
		Tags: []string{publishedContentTag}, OperationID: "getHomeIntro", Method: http.MethodGet, Path: homeIntroPath,
		Summary:     "Get the published homepage introduction and section order",
		Description: "Returns the homepage introduction and section order in the exact requested content language. An active language without a published introduction returns intro null. Events appear first without a published order. The response requires no session and is served with Cache-Control: no-store.",
		Responses:   homeIntroResponses(api),
		Middlewares: huma.Middlewares{publicQuery(api, languageQueryKey)},
	}, func(ctx context.Context, input *homeIntroInput) (*homeIntroOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		home, err := reader.GetHomeIntro(ctx, input.Language)
		if err != nil {
			return nil, contentProblem(ctx, logger, err)
		}
		return &homeIntroOutput{Body: homeIntroResponse(home)}, nil
	})
}

func homeIntroResponses(api huma.API) map[string]*huma.Response {
	responses := homeProblemResponses(api)
	responses["200"] = &huma.Response{
		Description: "The introduction and section order in the requested language. Intro is null when absent.",
		Content: map[string]*huma.MediaType{
			jsonMediaType: {
				Examples: map[string]*huma.Example{
					"published": {
						Summary: "Published homepage introduction in Polish",
						Value: homeIntroResponse{SectionOrder: content.HomeArticlesFirst, Intro: &content.PublicHomeIntro{
							Title: "Witamy w portalu",
							Body:  "Poznaj **najnowsze artykuły** i nadchodzące wydarzenia.",
						}},
					},
					emptyExampleName: {Summary: "Active language without a published introduction or order", Value: homeIntroResponse{SectionOrder: content.HomeEventsFirst}},
				},
			},
		},
	}
	return responses
}

func homeProblemResponses(api huma.API) map[string]*huma.Response {
	responses := problemResponses(api, http.StatusBadRequest, http.StatusNotFound, http.StatusServiceUnavailable)
	responses["400"].Description = "Missing, repeated, empty, unsupported or malformed query parameters return code invalid_parameters. A malformed language tag returns code invalid_language."
	responses["404"].Description = "The requested content language is unknown or disabled. Code content_not_found."
	return responses
}
