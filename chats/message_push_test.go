package chats

import (
	"context"
	"encoding/json"
	"litloop/backend/internal/models"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAndroidMessagePushPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Message struct {
				Token   string            `json:"token"`
				Data    map[string]string `json:"data"`
				Android map[string]string `json:"android"`
			} `json:"message"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if body.Message.Token != "device" || body.Message.Data["type"] != "new_message" || body.Message.Data["account_id"] != "12" || body.Message.Data["chat_id"] != "7" || body.Message.Data["message_id"] != "81" || body.Message.Data["body"] != "Hello" || body.Message.Android["priority"] != "HIGH" {
			t.Errorf("invalid message notification: %+v", body)
		}
		if body.Message.Data["call_id"] != "" {
			t.Error("message incorrectly requires call data")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	push := &callPush{url: server.URL, client: server.Client()}
	stale, err := push.sendMessage(context.Background(), models.CallPushDevice{UserID: 12, Token: "device"}, 7, 81, "Alice", "Hello")
	if err != nil || stale {
		t.Fatalf("stale=%v error=%v", stale, err)
	}
}
