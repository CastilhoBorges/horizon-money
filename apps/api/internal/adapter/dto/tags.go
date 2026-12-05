package dto

import "github.com/CastilhoBorges/horizon-money/apps/api/internal/domain"

// TagBody is a tag as clients see it.
type TagBody struct {
	ID    string `json:"id" format:"uuid"`
	Name  string `json:"name"`
	Color string `json:"color" example:"blue" doc:"One of gray, blue, yellow, green, red, purple, pink, brown."`
}

// Tag maps a tag.
func Tag(t domain.Tag) TagBody {
	return TagBody{ID: t.ID.String(), Name: t.Name, Color: string(t.Color)}
}

// ListTagsOutputBody is the caller's tags.
type ListTagsOutputBody struct {
	Tags []TagBody `json:"tags" doc:"Sorted by name, ignoring case."`
}

// Tags maps a list of tags.
func Tags(tags []domain.Tag) ListTagsOutputBody {
	out := ListTagsOutputBody{Tags: make([]TagBody, 0, len(tags))}
	for _, t := range tags {
		out.Tags = append(out.Tags, Tag(t))
	}
	return out
}

// CreateTagInputBody is a new tag.
type CreateTagInputBody struct {
	Name  string `json:"name" doc:"Unique per user, ignoring case."`
	Color string `json:"color" example:"blue"`
}
