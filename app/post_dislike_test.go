package app

import (
	"fmt"
	"testing"
)

func TestPostDislikeReplacesLikeAndToggles(t *testing.T) {
	fixture := setup(t)
	post := fixture.req("POST", "/posts/create", fixture.Token, map[string]any{"description": "Testing reactions"}, 201)
	path := "/posts/" + fmt.Sprint(post["id"])
	fixture.req("POST", path+"/like", fixture.Token, nil, 200)
	mark := fixture.req("POST", path+"/dislike", fixture.Token, nil, 200)
	if mark["disliked"] != true || mark["liked"] != false || mark["likes_count"] != float64(0) || mark["dislikes_count"] != float64(1) {
		t.Fatalf("expected dislike to replace like, got %v", mark)
	}
	read := fixture.req("GET", path, fixture.Token, nil, 200)
	if read["is_disliked"] != true || read["dislikes_count"] != float64(1) {
		t.Fatalf("expected saved dislike, got %v", read)
	}
	clear := fixture.req("POST", path+"/dislike", fixture.Token, nil, 200)
	if clear["disliked"] != false || clear["dislikes_count"] != float64(0) {
		t.Fatalf("expected dislike to toggle off, got %v", clear)
	}
	fixture.req("POST", path+"/dislike", fixture.Token, nil, 200)
	like := fixture.req("POST", path+"/like", fixture.Token, nil, 200)
	if like["liked"] != true || like["disliked"] != false || like["dislikes_count"] != float64(0) {
		t.Fatalf("expected like to remove dislike, got %v", like)
	}
}
