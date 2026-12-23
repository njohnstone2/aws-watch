package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Phase 3: transport hardening, secret-ref resolution, and failure metrics.

type fakeSecretStore struct {
	values map[string]string
	errs   map[string]error
	calls  []string
}

func (f *fakeSecretStore) GetAwsSecret(ctx context.Context, name string) (string, error) {
	f.calls = append(f.calls, name)
	if err := f.errs[name]; err != nil {
		return "", err
	}
	return f.values[name], nil
}

func TestPostJSON_NoRetriesAndTimeout(t *testing.T) {
	assert.Equal(t, httpTimeout, newHTTPClient().Timeout)

	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Equal(t, "token-value", r.Header.Get("Authorization"))
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		var got map[string]string
		require.NoError(t, json.Unmarshal(body, &got))
		assert.Equal(t, "hello", got["message"])
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	err := postJSON(context.Background(), server.Client(), server.URL,
		map[string]string{"message": "hello"},
		map[string]string{"Authorization": "token-value"})
	require.NoError(t, err)
	assert.Equal(t, 1, requests)

	failServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(failServer.Close)

	err = postJSON(context.Background(), failServer.Client(), failServer.URL, map[string]string{"message": "hello"}, nil)
	require.Error(t, err)
	assert.Equal(t, 2, requests) // exactly one attempt for the failing server
}

func TestHandler_SecretRefResolvedOncePerInvocation(t *testing.T) {
	cfg := &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return &AppConfig{Subscribers: []Subscriber{
				{Name: "Team A", ConfiguredDestinations: []Destination{
					{Type: "slack", Enabled: true, Sources: []string{"*"}, ChannelID: "C-A", SecretRef: "teams_webhook"},
				}},
				{Name: "Team B", ConfiguredDestinations: []Destination{
					{Type: "slack", Enabled: true, Sources: []string{"*"}, ChannelID: "C-B", SecretRef: "teams_webhook"},
				}},
			}}, nil
		},
	}
	secrets := &fakeSecretStore{values: map[string]string{
		secret_slack_token: "xoxb-legacy",
		"teams_webhook":    "xoxb-from-secret",
	}}
	var calls []slackCall
	newSlack := slackClientFactoryForTest(t, &calls, `{"ok":true}`)
	deps := handlerDeps{
		config: cfg, secrets: secrets, newSlack: newSlack,
		doer: newHTTPClient(), registry: Registry,
	}

	require.NoError(t, deps.handle(context.Background(), loadFixture(t, "ec2_sg.json")))
	require.NoError(t, deps.handle(context.Background(), loadFixture(t, "ec2_sg.json")))

	require.Len(t, calls, 4)
	for _, c := range calls {
		assert.Equal(t, "xoxb-from-secret", c.token)
	}
	assert.Equal(t, []string{
		secret_slack_token, "teams_webhook",
		secret_slack_token, "teams_webhook",
	}, secrets.calls)
}

func TestHandler_SecretRefFailureNonFatalAndEmitsMetric(t *testing.T) {
	cfg := &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return &AppConfig{Subscribers: []Subscriber{
				{
					Name:      "Team Legacy",
					Notifiers: Notifiers{Slack: SlackConfig{Enabled: true, Sources: []string{"*"}, ChannelId: "C-LEGACY"}},
				},
				{Name: "Team Secret", ConfiguredDestinations: []Destination{
					{Type: "slack", Enabled: true, Sources: []string{"*"}, ChannelID: "C-SECRET", SecretRef: "missing_secret"},
				}},
			}}, nil
		},
	}
	secrets := &fakeSecretStore{
		values: map[string]string{secret_slack_token: "xoxb-legacy"},
		errs:   map[string]error{"missing_secret": errors.New("secret unavailable")},
	}
	var calls []slackCall
	newSlack := slackClientFactoryForTest(t, &calls, `{"ok":true}`)
	deps := handlerDeps{
		config: cfg, secrets: secrets, newSlack: newSlack,
		doer: newHTTPClient(), registry: Registry,
	}

	originalFormatter := log.StandardLogger().Formatter
	log.SetFormatter(&log.JSONFormatter{})
	t.Cleanup(func() { log.SetFormatter(originalFormatter) })
	logs := captureLogOutput(t)

	require.NoError(t, deps.handle(context.Background(), loadFixture(t, "ec2_sg.json")))
	require.Len(t, calls, 1)
	assert.Equal(t, "C-LEGACY", calls[0].channel)
	assert.Equal(t, "xoxb-legacy", calls[0].token)

	output := logs.String()
	assert.Contains(t, output, "notification_failed")
	assert.Contains(t, output, `"NotificationFailures":1`)
	assert.Contains(t, output, `"Namespace":"aws-watch"`)
	assert.Contains(t, output, `"DestinationType":"slack"`)
}
