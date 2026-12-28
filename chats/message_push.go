package chats

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	. "litloop/backend/internal/httpapi"
	"litloop/backend/internal/models"
	"log"
	"net/http"
	"strconv"
	"time"
)

func (handler *Handler) notifyAndroidMessage(chat models.Chat, sender models.User, message models.Message, recipients []models.ChatParticipant, voice int64) {
	if handler.callPush == nil || chat.IsSavedMessages || len(recipients) == 0 {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		users := make([]int64, 0, len(recipients))
		for _, recipient := range recipients {
			users = append(users, recipient.UserID)
		}
		var devices []models.CallPushDevice
		if handler.DB.WithContext(ctx).Where("user_id IN ?", users).Find(&devices).Error != nil {
			log.Print("Could not find Android message notification devices")
			return
		}
		title := sender.Username
		if chat.ChatType == "groupchat" {
			title = chat.Name + " · " + sender.Username
		}
		preview := Truncate(message.Text, 160)
		if preview == "" {
			if voice > 0 {
				preview = "Voice message"
			} else {
				preview = "Attachment"
			}
		}
		for _, device := range devices {
			if ctx.Err() != nil {
				return
			}
			stale, err := handler.callPush.sendMessage(ctx, device, chat.ID, message.ID, title, preview)
			if stale {
				handler.DB.Where("token = ? AND user_id = ?", device.Token, device.UserID).Delete(&models.CallPushDevice{})
			}
			if err != nil && ctx.Err() == nil {
				log.Printf("Android message push failed: %v", err)
			}
		}
	}()
}

func (push *callPush) sendMessage(ctx context.Context, device models.CallPushDevice, chat, message int64, title, preview string) (bool, error) {
	body, err := json.Marshal(map[string]any{"message": map[string]any{
		"token":   device.Token,
		"data":    map[string]string{"type": "new_message", "account_id": strconv.FormatInt(device.UserID, 10), "chat_id": strconv.FormatInt(chat, 10), "message_id": strconv.FormatInt(message, 10), "title": title, "body": preview, "expires_at": strconv.FormatInt(time.Now().Add(24*time.Hour).UnixMilli(), 10)},
		"android": map[string]string{"priority": "HIGH", "ttl": "86400s", "collapse_key": "chat-" + strconv.FormatInt(chat, 10)},
	}})
	if err != nil {
		return false, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, push.url, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := push.client.Do(request)
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusOK {
		return false, nil
	}
	var failure struct {
		Error struct {
			Details []struct {
				Code string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	if json.NewDecoder(response.Body).Decode(&failure) == nil {
		for _, detail := range failure.Error.Details {
			if detail.Code == "UNREGISTERED" {
				return true, nil
			}
		}
	}
	return false, fmt.Errorf("FCM HTTP %d", response.StatusCode)
}
