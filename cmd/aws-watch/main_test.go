package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/slack-go/slack"
	"github.com/stretchr/testify/assert"
)

func TestPostSlack_NoAuth(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/chat.postMessage", r.URL.Path)
		assert.NoError(t, r.ParseForm())
		assert.Equal(t, "INVALID", r.Form.Get("token"))
		assert.Equal(t, "INVALID", r.Form.Get("channel"))

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":false,"error":"invalid_auth"}`))
	}))
	defer server.Close()

	client := slack.New("INVALID", slack.OptionAPIURL(server.URL+"/"))
	message := buildCloudTrailMessage(cloudtrailEvent)

	err := postToSlack(context.Background(), client, "INVALID", message)

	assert.Error(t, err)
	assert.ErrorContains(t, err, "invalid_auth")
}

func TestPostSlack_Success(t *testing.T) {
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/chat.postMessage", r.URL.Path)
		assert.NoError(t, r.ParseForm())
		assert.Equal(t, "xoxb-test", r.Form.Get("token"))
		assert.Equal(t, "C1234567890", r.Form.Get("channel"))
		assert.NotEmpty(t, r.Form.Get("blocks"))

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"channel":"C1234567890","ts":"1234567890.000001"}`))
	}))
	defer server.Close()

	client := slack.New("xoxb-test", slack.OptionAPIURL(server.URL+"/"))
	message := buildCloudTrailMessage(cloudtrailEvent)

	err := postToSlack(context.Background(), client, "C1234567890", message)

	assert.NoError(t, err)
	assert.Equal(t, 1, requestCount)
}
