package telegram

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSendMessagePostsChatIDAndTextToSendMessageEndpoint(t *testing.T) {
	var gotPath string
	var gotBody sendMessageRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		json.NewDecoder(r.Body).Decode(&gotBody)
		w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer srv.Close()

	c := &botClient{baseURL: srv.URL + "/botfake-token", chatID: "-100123", http: srv.Client()}
	if err := c.SendMessage(context.Background(), "hello"); err != nil {
		t.Fatalf("SendMessage: %v", err)
	}
	if !strings.HasSuffix(gotPath, "/sendMessage") {
		t.Fatalf("path = %q, want suffix /sendMessage", gotPath)
	}
	if gotBody.ChatID != "-100123" || gotBody.Text != "hello" {
		t.Fatalf("body = %+v", gotBody)
	}
}

func TestSendMessagePropagatesTelegramAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":false,"description":"chat not found"}`))
	}))
	defer srv.Close()

	c := &botClient{baseURL: srv.URL + "/botfake-token", chatID: "-100123", http: srv.Client()}
	err := c.SendMessage(context.Background(), "hello")
	if err == nil || !strings.Contains(err.Error(), "chat not found") {
		t.Fatalf("err = %v, want it to mention the API description", err)
	}
}

func TestSendMessageErrorNeverContainsTheBotToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"ok":false,"description":"unauthorized"}`))
	}))
	defer srv.Close()

	c := &botClient{baseURL: srv.URL + "/botTHE-SECRET-TOKEN", chatID: "-100123", http: srv.Client()}
	err := c.SendMessage(context.Background(), "hello")
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "THE-SECRET-TOKEN") {
		t.Fatalf("error leaked the bot token: %v", err)
	}
}

func TestSendMessageMalformedResponseIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not json"))
	}))
	defer srv.Close()

	c := &botClient{baseURL: srv.URL + "/botfake-token", chatID: "-100123", http: srv.Client()}
	if err := c.SendMessage(context.Background(), "hello"); err == nil {
		t.Fatal("expected an error for a malformed response body")
	}
}
