package chats

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	. "litloop/backend/internal/httpapi"
	"litloop/backend/internal/models"

	"golang.org/x/oauth2/google"
	"gorm.io/gorm/clause"
)

type callPush struct {
	url    string
	client *http.Client
}

func newCallPush(project string) *callPush {
	if project == "" {
		return nil
	}
	credentialPath := os.Getenv("ANDROID_CALL_PUSH_CREDENTIALS")
	if credentialPath == "" {
		if directory := os.Getenv("CREDENTIALS_DIRECTORY"); directory != "" {
			credentialPath = filepath.Join(directory, "android-call-fcm.json")
		}
	}
	auth, err := os.ReadFile(credentialPath)
	if err != nil {
		log.Print("Android call push unavailable: messaging credentials are missing")
		return nil
	}
	config, err := google.JWTConfigFromJSON(auth, "https://www.googleapis.com/auth/firebase.messaging")
	if err != nil {
		log.Print("Android call push unavailable: could not initialize Firebase authentication")
		return nil
	}
	client := config.Client(context.Background())
	client.Timeout = 5 * time.Second
	return &callPush{
		url:    "https://fcm.googleapis.com/v1/projects/" + url.PathEscape(project) + "/messages:send",
		client: client,
	}
}

func (handler *Handler) CallPushDevice(req *Request) any {
	token := strings.TrimSpace(Str(req.Body()["token"]))
	if len(token) == 0 || len(token) > 4096 || strings.ContainsAny(token, " \t\r\n") {
		Fail(400, "Invalid Firebase token")
	}
	if req.R.Method == http.MethodDelete {
		Check(handler.DB.Where("token = ? AND user_id = ?", token, req.User.ID).Delete(&models.CallPushDevice{}).Error)
		return map[string]any{"registered": false}
	}
	if handler.callPush == nil {
		return map[string]any{"registered": false}
	}
	device := models.CallPushDevice{Token: token, UserID: req.User.ID}
	Check(handler.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "token"}},
		DoUpdates: clause.AssignmentColumns([]string{"user_id", "updated_at"}),
	}).Create(&device).Error)
	return map[string]any{"registered": true}
}

func (handler *Handler) notifyAndroidCall(call models.Call, ringing bool) {
	push := handler.callPush
	if push == nil {
		return
	}
	go func() {
		deadline := call.StartedAt.Add(ringDuration)
		if !time.Now().Before(deadline) {
			return
		}
		ctx, cancel := context.WithDeadline(context.Background(), deadline)
		defer cancel()
		var devices []models.CallPushDevice
		participants := handler.DB.Model(&models.ChatParticipant{}).Select("user_id").
			Where("chat_id = ? AND user_id <> ?", call.ChatID, call.CallerID)
		if err := handler.DB.WithContext(ctx).Where("user_id IN (?)", participants).Find(&devices).Error; err != nil {
			log.Print("Could not find Android devices for a call")
			return
		}
		for _, device := range devices {
			if ctx.Err() != nil {
				return
			}
			expired, err := push.send(ctx, device, call, deadline, ringing)
			if expired {
				handler.DB.Where("token = ? AND user_id = ?", device.Token, device.UserID).Delete(&models.CallPushDevice{})
			}
			if err != nil && ctx.Err() == nil {
				log.Printf("Android call push failed: %v", err)
			}
		}
	}()
}

func (push *callPush) send(ctx context.Context, device models.CallPushDevice, call models.Call, deadline time.Time, ringing bool) (bool, error) {
	event := "call_closed"
	if ringing {
		event = "incoming_call"
	}
	remaining := time.Until(deadline).Round(time.Second)
	body, err := json.Marshal(map[string]any{"message": map[string]any{
		"token": device.Token,
		"data": map[string]string{
			"type": event, "account_id": strconv.FormatInt(device.UserID, 10),
			"call_id": strconv.FormatInt(call.ID, 10), "call_type": call.CallType,
			"expires_at": strconv.FormatInt(deadline.UnixMilli(), 10),
		},
		"android": map[string]string{"priority": "HIGH", "ttl": remaining.String()},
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
