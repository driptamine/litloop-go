package app

import (
	"fmt"
	"litloop/backend/internal/models"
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

func TestProjectForkByUsername(t *testing.T) {
	fixture := setup(t)
	originalData := map[string]any{"version": 1, "bpm": 120}
	original := fixture.req("POST", "/project", fixture.Token, map[string]any{"title": "Original", "data": originalData}, 201)
	originalID := int64(original["id"].(float64))
	bobToken, bobID := fixture.second()
	forkPath := fmt.Sprintf("/project/%d/bob", originalID)
	fixture.req("GET", forkPath, "", nil, 404)
	forked := fixture.req("POST", "/project", bobToken, map[string]any{
		"title": "Bob's copy", "fork_of_id": originalID,
		"data": map[string]any{"version": 1, "bpm": 140},
	}, 201)
	forkID := int64(forked["id"].(float64))
	if int64(forked["owner_id"].(float64)) != bobID || int64(forked["fork_of_id"].(float64)) != originalID || forked["fork_slug"] != "bob" {
		t.Fatalf("unexpected fork metadata: %#v", forked)
	}
	if got := fixture.req("GET", forkPath, "", nil, 200); int64(got["id"].(float64)) != forkID {
		t.Fatalf("username link resolves to wrong project: %#v", got)
	}
	fixture.req("PATCH", fmt.Sprintf("/project/%d", forkID), fixture.Token, map[string]any{"title": "Stolen"}, 403)
	updated := fixture.req("PATCH", fmt.Sprintf("/project/%d", forkID), bobToken, map[string]any{
		"title": "Bob's edit", "data": map[string]any{"version": 1, "bpm": 150},
	}, 200)
	if updated["data"].(map[string]any)["forkUsername"] != "bob" {
		t.Fatalf("fork alias was lost during update: %#v", updated)
	}
	resaved := fixture.req("POST", "/project", bobToken, map[string]any{
		"title": "Bob's next edit", "fork_of_id": originalID,
		"data": map[string]any{"version": 1, "bpm": 160},
	}, 200)
	if int64(resaved["id"].(float64)) != forkID {
		t.Fatalf("fork URL changed on repeated save: %#v", resaved)
	}
	if got := fixture.req("GET", fmt.Sprintf("/project/%d", originalID), "", nil, 200); got["data"].(map[string]any)["bpm"] != float64(120) {
		t.Fatalf("original was changed: %#v", got)
	}
	if err := fixture.s.DB.Model(&models.User{}).Where("id = ?", bobID).Update("username", "bob_new").Error; err != nil {
		t.Fatal(err)
	}
	if got := fixture.req("GET", forkPath, "", nil, 200); int64(got["id"].(float64)) != forkID {
		t.Fatalf("changing username broke the shared link: %#v", got)
	}
}
