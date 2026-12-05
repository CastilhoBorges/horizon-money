//go:build integration

package httpapi_test

import (
	"net/http"
	"strings"
	"testing"
)

const (
	tagsPath = "/api/v1/tags"
	keyColor = "color"
	blue     = "blue"
	rentName = "rent"
)

func TestTags_CreateAndListSortedIgnoringCase(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	var created object
	c.call(http.MethodPost, tagsPath, object{keyName: rentName, keyColor: blue}, http.StatusCreated, &created)
	want := object{"id": created["id"], keyName: rentName, keyColor: blue}
	if !equalJSON(created, want) {
		t.Errorf("created = %v, want exactly %v", created, want)
	}
	c.call(http.MethodPost, tagsPath, object{keyName: foodName, keyColor: "red"}, http.StatusCreated, nil)
	c.call(http.MethodPost, tagsPath, object{keyName: "bills", keyColor: "gray"}, http.StatusCreated, nil)

	var list struct{ Tags []object }
	c.call(http.MethodGet, tagsPath, nil, http.StatusOK, &list)
	var names []string
	for _, tag := range list.Tags {
		names = append(names, str(t, tag[keyName]))
	}
	if strings.Join(names, ",") != "bills,Food,rent" {
		t.Errorf("names = %v, want bills, Food, rent", names)
	}
}

func TestTags_ListIsEmptyArrayAndPerUser(t *testing.T) {
	t.Parallel()

	owner, stranger := newClient(t), newClient(t)
	owner.call(http.MethodPost, tagsPath, object{keyName: rentName, keyColor: blue}, http.StatusCreated, nil)

	var list object
	stranger.call(http.MethodGet, tagsPath, nil, http.StatusOK, &list)
	if !equalJSON(list, object{"tags": []any{}}) {
		t.Errorf("stranger's list = %v, want an empty tags array", list)
	}
	stranger.call(http.MethodPost, tagsPath, object{keyName: rentName, keyColor: blue}, http.StatusCreated, nil)
}

func TestTags_RefuseBadInput(t *testing.T) {
	t.Parallel()

	c := newClient(t)
	c.call(http.MethodPost, tagsPath, object{keyName: "Rent", keyColor: blue}, http.StatusCreated, nil)
	tests := []struct {
		name   string
		body   object
		status int
		code   string
	}{
		{name: "empty name", body: object{keyName: "", keyColor: blue}, status: 422, code: "tag.name_length"},
		{name: "long name", body: object{keyName: strings.Repeat("a", 100), keyColor: blue}, status: 422, code: "tag.name_length"},
		{name: "unknown color", body: object{keyName: foodName, keyColor: "teal"}, status: 422, code: "tag.color_unknown"},
		{name: "name taken ignoring case", body: object{keyName: rentName, keyColor: "red"}, status: 409, code: "tag.name_taken"},
		{name: "missing color", body: object{keyName: foodName}, status: 400, code: "request.invalid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c.with(t).refused(http.MethodPost, tagsPath, tt.body, tt.status, tt.code)
		})
	}
}
