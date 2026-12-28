package chats

import (
	"fmt"
	. "litloop/backend/internal/httpapi"
	"litloop/backend/internal/models"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (handler *Handler) visibleMessages(user int64) *gorm.DB {
	hidden := handler.DB.Model(&models.MessageHidden{}).Select("message_id").Where("user_id = ?", user)
	return handler.DB.Where("chats_message.deleted_at IS NULL AND chats_message.id NOT IN (?)", hidden)
}
func (handler *Handler) hideDeletedQuotes(bundle *messageBundle, user int64) {
	if len(bundle.replied) == 0 {
		return
	}
	ids := make([]int64, 0, len(bundle.replied))
	for id := range bundle.replied {
		ids = append(ids, id)
	}
	for _, hidden := range All[models.MessageHidden](handler.DB.Where("user_id = ? AND message_id IN ?", user, ids)) {
		delete(bundle.replied, hidden.MessageID)
	}
}
func (handler *Handler) messagesJSONFor(messages []models.Message, user int64) []any {
	bundle := handler.loadMessageBundle(messages)
	handler.hideDeletedQuotes(bundle, user)
	result := make([]any, 0, len(messages))
	for _, message := range messages {
		result = append(result, handler.messageJSONWith(message, bundle))
	}
	return result
}
func messagesIDs(messages []models.Message) []int64 {
	ids := make([]int64, 0, len(messages))
	for _, message := range messages {
		ids = append(ids, message.ID)
	}
	return ids
}
func (handler *Handler) broadcastMessageEvent(chat int64, event map[string]any) {
	handler.Hub.Broadcast(fmt.Sprint(chat), event)
	for _, member := range All[models.ChatParticipant](handler.DB.Where("chat_id = ?", chat)) {
		handler.Hub.Broadcast("user:"+fmt.Sprint(member.UserID), event)
	}
}

func (handler *Handler) MessageAction(req *Request) any {
	chat := handler.ChatAccess(req, req.ID("id"))
	message := Get[models.Message](handler.DB.Where("chat_id = ? AND deleted_at IS NULL", chat.ID), req.ID("message"))
	if message.UserID == nil || *message.UserID != req.User.ID {
		Fail(403, "Only the sender can edit or delete this message")
	}
	if req.R.Method == http.MethodPatch {
		body := req.Body()
		text, valid := body["text"].(string)
		if !valid || len(text) > 100000 {
			Fail(400, "Invalid message text")
		}
		var voices int64
		Check(handler.DB.Model(&models.MessageVoice{}).Where("message_id = ?", message.ID).Count(&voices).Error)
		if len(strings.TrimSpace(text)) == 0 && len(messageAttachments(message)) == 0 && voices == 0 {
			Fail(400, "Message cannot be empty")
		}
		now := time.Now().UTC()
		updated := handler.DB.Model(&models.Message{}).Where("id = ? AND deleted_at IS NULL", message.ID).Updates(map[string]any{"text": text, "edited_at": now})
		Check(updated.Error)
		if updated.RowsAffected == 0 {
			Fail(404, "Message was deleted")
		}
		message.Text = text
		message.EditedAt = &now
		result := handler.messagesJSONFor([]models.Message{message}, req.User.ID)[0]
		handler.broadcastMessageEvent(chat.ID, map[string]any{"type": "message_edited", "chat_id": chat.ID, "message": handler.MessageJSON(message)})
		return map[string]any{"message": result}
	}
	scope := req.R.URL.Query().Get("scope")
	if scope != "me" && scope != "both" {
		Fail(400, "scope must be me or both")
	}
	event := map[string]any{"type": "message_deleted", "chat_id": chat.ID, "message_id": message.ID, "scope": scope}
	if scope == "me" {
		Check(handler.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&models.MessageHidden{MessageID: message.ID, UserID: req.User.ID}).Error)
		handler.Hub.Broadcast("user:"+fmt.Sprint(req.User.ID), event)
	} else {
		now := time.Now().UTC()
		Check(handler.DB.Model(&models.Message{}).Where("id = ?", message.ID).Updates(map[string]any{"deleted_at": now, "text": "", "attachments": models.AsJSON([]any{})}).Error)
		handler.broadcastMessageEvent(chat.ID, event)
	}
	return map[string]any{"deleted": true, "id": message.ID, "scope": scope}
}
