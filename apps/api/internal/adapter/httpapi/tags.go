package httpapi

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/CastilhoBorges/horizon-money/apps/api/internal/adapter/dto"
	"github.com/CastilhoBorges/horizon-money/apps/api/internal/app"
)

const tagsTag = "Tags"

type tagOutput struct{ Body dto.TagBody }

type createTagInput struct{ Body dto.CreateTagInputBody }

type listTagsOutput struct{ Body dto.ListTagsOutputBody }

func registerTags(api huma.API, uc *app.Tags) {
	create := operation(http.MethodPost, "/tags", "create-tag", "Create a tag", tagsTag)
	create.DefaultStatus = http.StatusCreated
	huma.Register(api, create, func(ctx context.Context, in *createTagInput) (*tagOutput, error) {
		t, err := uc.Create(ctx, caller(ctx), in.Body.Name, in.Body.Color)
		if err != nil {
			return nil, problemFrom(err)
		}
		return &tagOutput{Body: dto.Tag(t)}, nil
	})

	huma.Register(api, operation(http.MethodGet, "/tags", "list-tags", "List tags", tagsTag),
		func(ctx context.Context, _ *struct{}) (*listTagsOutput, error) {
			tags, err := uc.List(ctx, caller(ctx))
			if err != nil {
				return nil, problemFrom(err)
			}
			return &listTagsOutput{Body: dto.Tags(tags)}, nil
		})
}
