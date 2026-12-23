package app

import (
	"fmt"
	"litloop/backend/internal/models"
	"testing"
)

func TestMemePostSharesReactionsAndStaysOutOfFeed(t *testing.T) {
	fixture := setup(t)
	meme := models.Meme{MemeID: "reddit-fixture", Title: "Test image", URL: "https://i.redd.it/meme.png"}
	if err := fixture.s.DB.Create(&meme).Error; err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/memes/%d/post", meme.ID)
	imported := fixture.req("GET", path, "", nil, 200)
	id := imported["id"]
	if imported["author"] != nil || len(imported["photos"].([]any)) != 1 {
		t.Fatalf("invalid imported post: %v", imported)
	}
	post := fmt.Sprintf("/posts/%v", id)
	fixture.req("POST", post+"/dislike", fixture.Token, nil, 200)
	fixture.req("POST", post+"/comments/create", fixture.Token, map[string]any{"text": "Comment on the image"}, 201)
	fixture.req("POST", "/posts/impressions/batch", fixture.Token, map[string]any{"post_ids": []any{id}}, 200)
	saved := fixture.req("GET", path, fixture.Token, nil, 200)
	if saved["id"] != id || saved["is_disliked"] != true || saved["impressions_count"] != float64(1) {
		t.Fatalf("meme did not preserve engagement: %v", saved)
	}
	if len(fixture.req("GET", post+"/comments", "", nil, 200)["comments"].([]any)) != 1 {
		t.Fatal("meme comment missing")
	}
	if len(fixture.req("GET", "/posts/feed", "", nil, 200)["posts"].([]any)) != 0 {
		t.Fatal("meme appeared in regular feed")
	}
}
