package chats

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"litloop/backend/internal/models"
)

func TestCallPushDelivery(t *testing.T) {
	device := models.CallPushDevice{UserID: 17, Token: "test-device"}
	call := models.Call{ID: 81, CallType: "video"}
	deadline := time.Now().Add(45 * time.Second)
	received := make(chan map[string]any, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var data struct {
			Message map[string]any `json:"message"`
		}
		if err := json.NewDecoder(req.Body).Decode(&data); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		received <- data.Message
		if data.Message["data"].(map[string]any)["type"] == "call_closed" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":{"details":[{"errorCode":"UNREGISTERED"}]}}`)
		}
	}))
	defer server.Close()
	push := &callPush{url: server.URL, client: server.Client()}
	if obsolete, err := push.send(context.Background(), device, call, deadline, true); err != nil || obsolete {
		t.Fatalf("ring requested: obsolete=%v error=%v", obsolete, err)
	}
	if obsolete, err := push.send(context.Background(), device, call, deadline, false); err != nil || !obsolete {
		t.Fatalf("unregistered device: obsolete=%v error=%v", obsolete, err)
	}
	ring := <-received
	if ring["token"] != device.Token || ring["android"].(map[string]any)["priority"] != "HIGH" ||
		ring["data"].(map[string]any)["account_id"] != "17" || ring["data"].(map[string]any)["call_id"] != "81" {
		t.Fatalf("unexpected push payload: %#v", ring)
	}
}
