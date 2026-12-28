package app

import (
	"encoding/json"
	"io"
	"litloop/backend/internal/models"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

type mobileMovieTransport func(*http.Request) (*http.Response, error)

func (transport mobileMovieTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}
func movieJSON(value any) *http.Response {
	data, _ := json.Marshal(value)
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(data)))}
}

func TestMobileFullCatalogSearchAndStableIDs(t *testing.T) {
	fixture := setup(t)
	fixture.s.Config.TMDBKey = "test-key"
	fixture.s.Client = &http.Client{Transport: mobileMovieTransport(func(request *http.Request) (*http.Response, error) {
		if request.URL.Path != "/3/search/movie" {
			t.Errorf("unexpected endpoint: %s", request.URL.Path)
		}
		query := request.URL.Query()
		if query.Get("query") != "Star Wars & C++" || query.Get("include_adult") != "false" {
			t.Errorf("search encoding/flags: %v", query)
		}
		if query.Get("page") != "1" && query.Get("page") != "2" {
			t.Errorf("page: %s", query.Get("page"))
		}
		return movieJSON(map[string]any{"total_pages": 2, "results": []any{
			map[string]any{"id": 11, "title": "Star Wars", "poster_path": "/one.jpg"},
			map[string]any{"id": 12, "title": "The Empire Strikes Back", "overview": "Sequel"},
		}}), nil
	})}
	first := fixture.req("GET", "/movies/feed?query=Star%20Wars%20%26%20C%2B%2B&page=1", "", nil, 200)
	entries := first["results"].([]any)
	if len(entries) != 2 || first["total_pages"].(float64) != 2 {
		t.Fatal(first)
	}
	ids := []float64{}
	for _, entry := range entries {
		id := entry.(map[string]any)["db_id"].(float64)
		if id <= 0 {
			t.Fatal(entry)
		}
		ids = append(ids, id)
	}
	again := fixture.req("GET", "/movies/feed?query=Star%20Wars%20%26%20C%2B%2B&page=2", "", nil, 200)["results"].([]any)
	for i, entry := range again {
		if entry.(map[string]any)["db_id"] != ids[i] {
			t.Fatal("unstable database ID")
		}
	}
	var count int64
	fixture.s.DB.Model(&models.Movie{}).Count(&count)
	if count != 2 {
		t.Fatalf("duplicates: %d", count)
	}
}

func TestMobileMovieDetailsImagesTrailersAndIMDb(t *testing.T) {
	fixture := setup(t)
	fixture.s.Config.TMDBKey = "test-key"
	tmdbID := int64(68735)
	movie := models.Movie{TmdbID: &tmdbID, Title: "Warcraft"}
	if err := fixture.s.DB.Create(&movie).Error; err != nil {
		t.Fatal(err)
	}
	externalRatings := 0
	fixture.s.Client = &http.Client{Transport: mobileMovieTransport(func(request *http.Request) (*http.Response, error) {
		if request.URL.Host == "v3-cinemeta.strem.io" {
			externalRatings++
			return movieJSON(map[string]any{"meta": map[string]any{"imdbRating": "6.7"}}), nil
		}
		if request.URL.Query().Get("append_to_response") != "images,videos" {
			t.Error("missing appended media")
		}
		return movieJSON(map[string]any{"imdb_id": "tt0803096", "images": map[string]any{"backdrops": []any{map[string]any{"file_path": "/scene.jpg"}}}, "videos": map[string]any{"results": []any{
			map[string]any{"site": "YouTube", "type": "Trailer", "key": "trailer-1", "name": "Official Trailer", "official": true},
			map[string]any{"site": "YouTube", "type": "Clip", "key": "clip-1"},
		}}}), nil
	})}
	path := "/movies/" + strconv.FormatInt(movie.ID, 10) + "/details"
	details := fixture.req("GET", path, "", nil, 200)
	if details["imdb_rating"] != 6.7 || details["imdb_id"] != "tt0803096" || externalRatings != 1 {
		t.Fatal(details)
	}
	if len(details["images"].([]any)) != 1 || len(details["trailers"].([]any)) != 1 {
		t.Fatal(details)
	}
	rating := 7.1
	if err := fixture.s.DB.Create(&models.ImdbMovie{ImdbID: "tt0803096", Title: "Warcraft", ImdbRating: &rating}).Error; err != nil {
		t.Fatal(err)
	}
	if fixture.req("GET", path, "", nil, 200)["imdb_rating"] != 7.1 || externalRatings != 1 {
		t.Fatal("local IMDb rating not used")
	}
	fixture.s.Config.TMDBKey = ""
	empty := fixture.req("GET", path, "", nil, 200)
	if len(empty["images"].([]any)) != 0 || empty["imdb_rating"] != nil {
		t.Fatal(empty)
	}
	fixture.req("GET", "/movies/999999999/details", "", nil, 404)
}
