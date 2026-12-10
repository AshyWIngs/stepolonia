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

type authorProfileInput struct {
	ProfileID string `path:"profile_id" doc:"Public profile identifier from a named publication." example:"dc9d9dc6-ffcd-40ba-9748-9ff6a566c7d7"`
	Language  string `query:"language" required:"true" doc:"Required content language of the named publications." example:"pl"`
	Limit     int    `query:"limit" default:"20" minimum:"1" maximum:"100" doc:"Maximum publications on this page." example:"20"`
	Offset    int    `query:"offset" default:"0" minimum:"0" maximum:"10000" doc:"Number of visible publications to skip." example:"0"`
}
type authorProfileOutput struct{ Body content.AuthorProfile }

func registerAuthorProfile(api huma.API, reader *content.PublicReader, logger *slog.Logger) {
	responses := problemResponses(api, 400, 404, 503)
	article := apiexamples.Article()
	responses["200"] = &huma.Response{Description: "Public author login and a page of credited translations.", Content: map[string]*huma.MediaType{
		jsonMediaType: {Example: content.AuthorProfile{Login: article.Author.Login, Items: []content.PublicItem{article}}},
	}}
	huma.Register(api, huma.Operation{
		Tags: []string{publishedContentTag}, OperationID: "getAuthorProfile", Method: http.MethodGet, Path: "/api/v1/authors/{profile_id}",
		Summary:     "Read a public author profile",
		Description: "Lists current translations attributed to this profile in the requested language. Anonymous items and collections with hidden authors are excluded before pagination. Profiles without any visible publications in that language return 404.",
		Responses:   responses, Middlewares: huma.Middlewares{publicQuery(api, languageQueryKey, limitQueryKey, offsetQueryKey)},
	}, func(ctx context.Context, input *authorProfileInput) (*authorProfileOutput, error) {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		profile, err := reader.AuthorProfile(ctx, input.ProfileID, input.Language, input.Limit, input.Offset)
		if err != nil {
			return nil, contentProblem(ctx, logger, err)
		}
		return &authorProfileOutput{Body: profile}, nil
	})
}
