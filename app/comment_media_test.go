package app

import (
	"fmt"
	"testing"

	"litloop/backend/internal/models"
)

func TestCommentMediaRoundTrip(t *testing.T) {
	fixture := setup(t)
	bob, _ := fixture.second()
	photo := models.Photo{UserID: &fixture.user, Filename: "test.jpg"}
	video := models.Video{UserID: &fixture.user, Filename: "test.mp4"}
	track := models.Track{UserID: &fixture.user, Filename: "test.mp3", Name: "Sample"}
	for _, record := range []any{&photo, &video, &track} {
		if err := fixture.s.DB.Create(record).Error; err != nil {
			t.Fatal(err)
		}
	}
	post := fixture.req("POST", "/posts/create", fixture.Token, map[string]any{"description": "Media discussion"}, 201)
	path := fmt.Sprintf("/posts/%.0f/comments", post["id"].(float64))
	payload := map[string]any{"photo_ids": []int64{photo.ID}, "video_ids": []int64{video.ID}, "track_ids": []int64{track.ID}}
	fixture.req("POST", path+"/create", bob, payload, 400)
	added := fixture.req("POST", path+"/create", fixture.Token, payload, 201)
	payload["parent_comment_id"] = added["id"]
	fixture.req("POST", path+"/create", fixture.Token, payload, 201)
	list := fixture.req("GET", path, "", nil, 200)["comments"].([]any)
	if len(list) != 2 || list[1].(map[string]any)["parent_id"] != added["id"] {
		t.Fatalf("incorrect thread: %v", list)
	}
	for _, value := range list {
		item := value.(map[string]any)
		for _, key := range []string{"photos", "videos", "tracks"} {
			if entries, ok := item[key].([]any); !ok || len(entries) != 1 {
				t.Fatalf("missing %s: %v", key, item)
			}
		}
	}
}
