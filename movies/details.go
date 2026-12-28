package movies

import (
	"context"
	"encoding/json"
	"io"
	. "litloop/backend/internal/httpapi"
	"litloop/backend/internal/models"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"
)

var imdbTitleID = regexp.MustCompile(`^tt[0-9]+$`)

// MovieDetails keeps TMDB credentials on the server and uses database movie IDs.
func (handler *Handler) MovieDetails(req *Request) any {
	movie := Get[models.Movie](handler.DB, req.ID("id"))
	result := map[string]any{"images": []string{}, "trailers": []any{}, "imdb_rating": nil}
	if movie.TmdbID == nil || handler.Config.TMDBKey == "" {
		return result
	}
	query := url.Values{"api_key": {handler.Config.TMDBKey}, "append_to_response": {"images,videos"}}
	data := handler.FetchJSON(req, "GET", "https://api.themoviedb.org/3/movie/"+Str(*movie.TmdbID)+"?"+query.Encode(), nil, nil).(map[string]any)
	images := []string{}
	if gallery, ok := data["images"].(map[string]any); ok {
		if entries, ok := gallery["backdrops"].([]any); ok {
			for _, entry := range entries {
				if image, ok := entry.(map[string]any); ok {
					if path, ok := image["file_path"].(string); ok && path != "" {
						images = append(images, "https://image.tmdb.org/t/p/w780"+path)
					}
				}
			}
		}
	}
	result["images"] = images
	trailers := []any{}
	if videos, ok := data["videos"].(map[string]any); ok {
		if entries, ok := videos["results"].([]any); ok {
			for _, entry := range entries {
				if video, ok := entry.(map[string]any); ok && video["site"] == "YouTube" && video["type"] == "Trailer" {
					key, _ := video["key"].(string)
					if key != "" {
						trailers = append(trailers, map[string]any{"title": video["name"], "url": "https://www.youtube.com/watch?v=" + url.QueryEscape(key), "thumbnail": "https://i.ytimg.com/vi/" + url.PathEscape(key) + "/hqdefault.jpg", "official": video["official"]})
					}
				}
			}
		}
	}
	result["trailers"] = trailers
	imdbID, _ := data["imdb_id"].(string)
	if !imdbTitleID.MatchString(imdbID) {
		return result
	}
	result["imdb_id"] = imdbID
	var local models.ImdbMovie
	if handler.DB.Where("imdb_id = ?", imdbID).First(&local).Error == nil && local.ImdbRating != nil {
		result["imdb_rating"] = *local.ImdbRating
	} else if rating := handler.externalImdbRating(req, imdbID); rating != nil {
		result["imdb_rating"] = *rating
	}
	return result
}

// Cinemeta supplies IMDb metadata for titles missing from the imported IMDb table.
// A missing rating never prevents images or trailers from being returned.
func (handler *Handler) externalImdbRating(req *Request, id string) *float64 {
	ctx, cancel := context.WithTimeout(req.R.Context(), 6*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, "GET", "https://v3-cinemeta.strem.io/meta/movie/"+id+".json", nil)
	if err != nil {
		return nil
	}
	response, err := handler.Client.Do(request)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil
	}
	var data struct {
		Meta struct {
			Rating string `json:"imdbRating"`
		} `json:"meta"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&data) != nil {
		return nil
	}
	rating, err := strconv.ParseFloat(data.Meta.Rating, 64)
	if err != nil || math.IsNaN(rating) || math.IsInf(rating, 0) || rating < 0 || rating > 10 {
		return nil
	}
	return &rating
}
