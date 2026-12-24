package comments

import (
	. "litloop/backend/internal/httpapi"
	"litloop/backend/internal/models"

	"gorm.io/gorm"
)

type commentMedia struct {
	Photos []int64 `json:"photo_ids,omitempty"`
	Videos []int64 `json:"video_ids,omitempty"`
	Tracks []int64 `json:"track_ids,omitempty"`
}

func (media commentMedia) empty() bool {
	return len(media.Photos)+len(media.Videos)+len(media.Tracks) == 0
}

func (media commentMedia) attach(tx *gorm.DB, author int64) {
	for _, group := range []struct {
		model any
		ids   []int64
	}{
		{&models.Photo{}, media.Photos},
		{&models.Video{}, media.Videos},
		{&models.Track{}, media.Tracks},
	} {
		if len(group.ids) == 0 {
			continue
		}
		ids := make(map[int64]bool, len(group.ids))
		for _, id := range group.ids {
			ids[id] = true
		}
		result := tx.Model(group.model).Where("id IN ? AND user_id = ?", group.ids, author).Update("status", "attached")
		Check(result.Error)
		if result.RowsAffected != int64(len(ids)) {
			Fail(400, "Media is missing or belongs to another user")
		}
	}
}
