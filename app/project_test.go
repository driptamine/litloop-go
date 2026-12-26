package app

import (
	"fmt"
	"testing"
)

func TestProjectByID(t *testing.T) {
	fixture := setup(t)
	data := map[string]any{"version": 1, "bpm": 120, "patterns": []any{map[string]any{"id": 1}}}
	fixture.req("POST", "/project", "", map[string]any{"data": data}, 401)
	fixture.req("POST", "/project", fixture.Token, map[string]any{"title": "Empty"}, 400)
	created := fixture.req("POST", "/project", fixture.Token, map[string]any{"title": "Demo", "data": data}, 201)
	id := int64(created["id"].(float64))
	path := fmt.Sprintf("/project/%d", id)
	got := fixture.req("GET", path, "", nil, 200)
	if got["title"] != "Demo" || got["data"].(map[string]any)["bpm"] != float64(120) {
		t.Fatalf("unexpected project: %#v", got)
	}
	otherToken, _ := fixture.second()
	fixture.req("PATCH", path, otherToken, map[string]any{"title": "Stolen"}, 403)
	fixture.req("PATCH", path, fixture.Token, map[string]any{"title": "Updated"}, 200)
	if got = fixture.req("GET", path, "", nil, 200); got["title"] != "Updated" {
		t.Fatalf("project update missing: %#v", got)
	}
	fixture.req("DELETE", path, fixture.Token, nil, 204)
	fixture.req("GET", path, "", nil, 404)
}
