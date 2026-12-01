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

type homeIntroResponse struct {
	Intro *content.PublicHomeIntro `json:"intro" doc:"Published introduction, or null when no publication is available in this language."`
}

func (homeIntroResponse) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Description = "The published homepage introduction or null for an active content language without a published introduction."
	// Huma's nullable tag supports scalars. Describe the nullable object with a union.
	intro := schema.Properties["intro"]
	schema.Properties["intro"] = &huma.Schema{
		Description: intro.Description,
		OneOf:       []*huma.Schema{{Ref: intro.Ref}, {Type: huma.TypeNull}},
	}
	return schema
}

type homeIntroOutput struct{ Body homeIntroResponse }

func registerHomeIntro(api huma.API, reader *content.PublicReader, logger *slog.Logger) {
	huma.Register(api, huma.Operation{
		Tags: []string{publishedContentTag}, OperationID: "getHomeIntro", Method: http.MethodGet, Path: homeIntroPath,
		Summary:     "Get the published homepage introduction",
		Description: "Returns the homepage introduction in the exact requested content language. An active language without a published introduction returns intro null. The response requires no session and is served with Cache-Control: no-store.",
		Responses:   homeIntroResponses(api),
		Middlewares: huma.Middlewares{publicQuery(api, languageQueryKey)},
	}, func(ctx context.Context, input *homeIntroInput) (*homeIntroOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		intro, err := reader.GetHomeIntro(ctx, input.Language)
		if err != nil {
			return nil, contentProblem(ctx, logger, err)
		}
		return &homeIntroOutput{Body: homeIntroResponse{Intro: intro}}, nil
	})
}

func homeIntroResponses(api huma.API) map[string]*huma.Response {
	responses := problemResponses(api, 400, 404, 503)
	responses["400"].Description = "Missing, repeated, empty, unsupported or malformed query parameters return code invalid_parameters. A malformed language tag returns code invalid_language."
	responses["404"].Description = "The requested content language is unknown or disabled. Code content_not_found."
	responses["200"] = &huma.Response{
		Description: "The published introduction in the requested language, or intro null when it is absent.",
		Content: map[string]*huma.MediaType{
			jsonMediaType: {
				Examples: map[string]*huma.Example{
					"published": {
						Summary: "Published homepage introduction in Polish",
						Value: homeIntroResponse{Intro: &content.PublicHomeIntro{
							Title: "Witamy w portalu",
							Body:  "Poznaj **najnowsze artykuły** i nadchodzące wydarzenia.",
						}},
					},
					emptyExampleName: {Summary: "Active language without a published introduction", Value: homeIntroResponse{}},
				},
			},
		},
	}
	return responses
}
