package memes

import (
	. "litloop/backend/internal/httpapi"
	"litloop/backend/internal/models"
	memeModel "litloop/backend/memes/model"
	"net/url"
	"strconv"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (handler *Handler) Memes(req *Request) any {
	if req.R.URL.Path == "/memes" {
		data := handler.FetchJSON(req, "GET", "https://meme-api.com/gimme/20", nil, nil)
		if payload, ok := data.(map[string]any); ok {
			if list, ok := payload["memes"].([]any); ok {
				for _, entry := range list {
					if post, ok := entry.(map[string]any); ok {
						url := Str(post["postLink"])
						if url == "" {
							continue
						}
						preview := models.AsJSON(post["preview"])
						meme := models.Meme{MemeID: url, Title: Str(post["title"]), URL: Str(post["url"]), PostLink: url, Subreddit: Str(post["subreddit"]), Author: Str(post["author"]), Preview: string(preview)}
						if err := handler.DB.Where("meme_id = ?", url).FirstOrCreate(&meme).Error; err == nil {
							post["id"] = meme.ID
						}
					}
				}
			}
		}
		return data
	}
	return req.Page(handler.DB.Model(&models.Meme{}).Order("created_at DESC"), &[]models.Meme{}, func(value any) any { return value })
}

func (handler *Handler) MemePost(req *Request) any {
	id := req.ID("id")
	friendly := memeModel.PostPrefix + strconv.FormatInt(id, 10)
	var post models.Post
	req.Tx(func(tx *gorm.DB) error {
		var meme models.Meme
		Check(tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&meme, id).Error)
		image, err := url.Parse(meme.URL)
		if err != nil || image.Scheme != "https" || image.Host == "" || image.User != nil {
			Fail(404, "Image unavailable")
		}
		post = models.Post{Title: Truncate(Clean(meme.Title), 99), FriendlyID: friendly}
		return tx.Where("friendly_id = ?", friendly).FirstOrCreate(&post).Error
	})
	return handler.PostJSON(post, req.User)
}
