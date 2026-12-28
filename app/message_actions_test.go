package app

import (
	"fmt"
	"litloop/backend/internal/models"
	"testing"
)

func TestMessageActionsOwnershipReplyEditAndDeletion(t *testing.T) {
	fixture := setup(t)
	bob, bobID := fixture.second()
	chat := fixture.req("GET", fmt.Sprintf("/chats/direct/%d", bobID), fixture.Token, nil, 200)
	chatID := int64(chat["id"].(float64))
	base := fmt.Sprintf("/chats/%d", chatID)
	send := func(token, text string, reply any) map[string]any {
		body := map[string]any{"text": text, "attachments": []any{}}
		if reply != nil {
			body["reply_to"] = reply
		}
		return fixture.req("POST", base+"/send", token, body, 200)["message"].(map[string]any)
	}
	parent := send(fixture.Token, "Before edit", nil)
	id := int64(parent["id"].(float64))
	path := fmt.Sprintf("%s/messages/%d", base, id)
	child := send(bob, "A reply", id)
	if child["reply_to_message"].(map[string]any)["text"] != "Before edit" {
		t.Fatal(child)
	}
	fixture.req("PATCH", path, bob, map[string]any{"text": "unauthorized"}, 403)
	fixture.req("DELETE", path+"?scope=both", bob, nil, 403)
	fixture.req("PATCH", path, fixture.Token, map[string]any{"text": " "}, 400)
	changed := fixture.req("PATCH", path, fixture.Token, map[string]any{"text": "After edit"}, 200)["message"].(map[string]any)
	if changed["text"] != "After edit" || changed["edited_at"] == nil || changed["created_at"] != parent["created_at"] {
		t.Fatal(changed)
	}
	history := fixture.req("GET", base+"/messages", bob, nil, 200)["messages"].([]any)
	if history[0].(map[string]any)["text"] != "After edit" || history[1].(map[string]any)["reply_to_message"].(map[string]any)["text"] != "After edit" {
		t.Fatal(history)
	}
	fixture.req("DELETE", path+"?scope=invalid", fixture.Token, nil, 400)
	fixture.req("DELETE", path+"?scope=me", fixture.Token, nil, 200)
	own := fixture.req("GET", base+"/messages", fixture.Token, nil, 200)["messages"].([]any)
	other := fixture.req("GET", base+"/messages", bob, nil, 200)["messages"].([]any)
	if len(own) != 1 || len(other) != 2 {
		t.Fatalf("for-me deletion leaked: own %d other %d", len(own), len(other))
	}
	if own[0].(map[string]any)["reply_to_message"].(map[string]any)["text"] != "Deleted message" {
		t.Fatal(own)
	}
	fixture.req("DELETE", path+"?scope=me", fixture.Token, nil, 200)
	fixture.req("DELETE", path+"?scope=both", fixture.Token, nil, 200)
	other = fixture.req("GET", base+"/messages", bob, nil, 200)["messages"].([]any)
	if len(other) != 1 || other[0].(map[string]any)["reply_to_message"].(map[string]any)["text"] != "Deleted message" {
		t.Fatal(other)
	}
	fixture.req("PATCH", path, fixture.Token, map[string]any{"text": "resurrect"}, 404)
	fixture.req("POST", base+"/send", bob, map[string]any{"text": "reply to deleted", "reply_to": id}, 404)
	var stored models.Message
	if err := fixture.s.DB.First(&stored, id).Error; err != nil {
		t.Fatal(err)
	}
	if stored.DeletedAt == nil || stored.Text != "" {
		t.Fatal("deleted message contents retained in message row")
	}
}

func TestMessageReadCounterAndHiddenLastMessage(t *testing.T) {
	fixture := setup(t)
	bob, bobID := fixture.second()
	chat := fixture.req("GET", fmt.Sprintf("/chats/direct/%d", bobID), fixture.Token, nil, 200)
	chatID := int64(chat["id"].(float64))
	base := fmt.Sprintf("/chats/%d", chatID)
	first := fixture.req("POST", base+"/send", fixture.Token, map[string]any{"text": "First"}, 200)["message"].(map[string]any)
	second := fixture.req("POST", base+"/send", fixture.Token, map[string]any{"text": "Second"}, 200)["message"].(map[string]any)
	rows := fixture.req("GET", "/chats", bob, nil, 200)["chats"].([]any)
	if rows[0].(map[string]any)["unread_count"] != float64(2) {
		t.Fatal(rows)
	}
	fixture.req("POST", base+"/read", bob, map[string]any{}, 200)
	rows = fixture.req("GET", "/chats", bob, nil, 200)["chats"].([]any)
	if rows[0].(map[string]any)["unread_count"] != float64(0) {
		t.Fatal(rows)
	}
	path := fmt.Sprintf("%s/messages/%d?scope=me", base, int64(second["id"].(float64)))
	fixture.req("DELETE", path, fixture.Token, nil, 200)
	own := fixture.req("GET", "/chats", fixture.Token, nil, 200)["chats"].([]any)
	other := fixture.req("GET", "/chats", bob, nil, 200)["chats"].([]any)
	if own[0].(map[string]any)["last_message"].(map[string]any)["id"] != first["id"] {
		t.Fatal(own)
	}
	if other[0].(map[string]any)["last_message"].(map[string]any)["id"] != second["id"] {
		t.Fatal(other)
	}
}
