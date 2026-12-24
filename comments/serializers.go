package comments

import (
	"encoding/json"
	. "litloop/backend/internal/httpapi"
	"litloop/backend/internal/models"
)

func (handler *Handler) CommentJSON(comment models.Comment) map[string]any {
	out := Object(comment)
	user := Get[models.User](handler.DB, comment.UserID)
	out["username"] = user.Username
	out["avatar"] = user.Avatar
	out["created_at"] = comment.AddDate
	out["author_name"] = user.Username
	out["author_thumbnail_url"] = user.Avatar
	out["author_profile"] = "/users/" + user.Username + "/"
	out["parent"] = nil
	if comment.ParentID != nil {
		var parent models.Comment
		if handler.DB.First(&parent, *comment.ParentID).Error == nil {
			out["parent"] = parent.UID
		}
	}
	var media commentMedia
	if len(comment.MediaIDs) != 0 && json.Unmarshal(comment.MediaIDs, &media) == nil {
		if len(media.Photos) != 0 {
			out["photos"] = handler.MediaList(All[models.Photo](handler.DB.Where("id IN ?", media.Photos)))
		}
		if len(media.Videos) != 0 {
			out["videos"] = handler.MediaList(All[models.Video](handler.DB.Where("id IN ?", media.Videos)))
		}
		if len(media.Tracks) != 0 {
			tracks := []any{}
			for _, track := range All[models.Track](handler.DB.Where("id IN ?", media.Tracks)) {
				tracks = append(tracks, handler.TrackJSON(track))
			}
			out["tracks"] = tracks
		}
	}
	return out
}
