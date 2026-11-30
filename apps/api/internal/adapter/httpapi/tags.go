package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"
)

const tagsTag = "Tags"

// tagBody is a tag as clients see it.
type tagBody struct {
	ID    string `json:"id" format:"uuid"`
	Name  string `json:"name"`
	Color string `json:"color" example:"blue" doc:"One of gray, blue, yellow, green, red, purple, pink, brown."`
}

func tagDTO(t domain.Tag) tagBody {
	return tagBody{ID: t.ID.String(), Name: t.Name, Color: string(t.Color)}
}

type tagOutput struct{ Body tagBody }

type createTagInput struct {
	Body struct {
		Name  string `json:"name" doc:"Unique per user, ignoring case."`
		Color string `json:"color" example:"blue"`
	}
}

type listTagsOutput struct {
	Body struct {
		Tags []tagBody `json:"tags" doc:"Sorted by name, ignoring case."`
	}
}

func registerTags(api huma.API, uc *app.Tags) {
	create := operation(http.MethodPost, "/tags", "create-tag", "Create a tag", tagsTag)
	create.DefaultStatus = http.StatusCreated
	huma.Register(api, create, func(ctx context.Context, in *createTagInput) (*tagOutput, error) {
		t, err := uc.Create(ctx, caller(ctx), in.Body.Name, in.Body.Color)
		if err != nil {
			return nil, problemFrom(err)
		}
		return &tagOutput{Body: tagDTO(t)}, nil
	})

	huma.Register(api, operation(http.MethodGet, "/tags", "list-tags", "List tags", tagsTag),
		func(ctx context.Context, _ *struct{}) (*listTagsOutput, error) {
			tags, err := uc.List(ctx, caller(ctx))
			if err != nil {
				return nil, problemFrom(err)
			}
			out := &listTagsOutput{}
			out.Body.Tags = make([]tagBody, 0, len(tags))
			for _, t := range tags {
				out.Body.Tags = append(out.Body.Tags, tagDTO(t))
			}
			return out, nil
		})
}
