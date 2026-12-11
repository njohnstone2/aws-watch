package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	log "github.com/sirupsen/logrus"
	"github.com/slack-go/slack"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type slackCall struct {
	channel string
	blocks  string
}

type fakeSecretProvider struct {
	value string
	err   error
	calls []string
}

func (f *fakeSecretProvider) GetAwsSecret(ctx context.Context, name string) (string, error) {
	f.calls = append(f.calls, name)
	if f.err != nil {
		return "", f.err
	}
	return f.value, nil
}

func slackClientForTest(t *testing.T, calls *[]slackCall, response string) *slack.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.NoError(t, r.ParseForm())
		*calls = append(*calls, slackCall{
			channel: r.Form.Get("channel"),
			blocks:  r.Form.Get("blocks"),
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)

	return slack.New("xoxb-test", slack.OptionAPIURL(server.URL+"/"))
}

func invokeHandler(secrets secretProvider, poster slackPoster, event events.CloudwatchLogsEvent) error {
	deps := handlerDeps{
		secrets: secrets,
		newSlack: func(token string) slackPoster {
			return poster
		},
	}
	return deps.handle(context.Background(), event)
}

func useFakeConfig(t *testing.T, provider configProvider, initErr error) {
	t.Helper()
	original := newConfigProvider
	newConfigProvider = func(context.Context, string) (configProvider, error) {
		return provider, initErr
	}
	t.Cleanup(func() { newConfigProvider = original })
}

func captureLogOutput(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	original := log.StandardLogger().Out
	log.SetOutput(buf)
	t.Cleanup(func() {
		log.SetOutput(original)
		log.SetLevel(log.InfoLevel)
	})
	return buf
}

func slackSubscriber(channel string) *MockConfigClient {
	return &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return &AppConfig{Subscribers: []Subscriber{{
				Name: "Team A",
				Notifiers: Notifiers{Slack: SlackConfig{
					Enabled:   true,
					Sources:   []string{"*"},
					ChannelId: channel,
				}},
			}}}, nil
		},
	}
}

func testEvent(t *testing.T) events.CloudwatchLogsEvent {
	t.Helper()
	data, err := os.ReadFile("../../testdata/ec2_sg.json")
	require.NoError(t, err)
	var event events.CloudwatchLogsEvent
	require.NoError(t, json.Unmarshal(data, &event))
	return event
}

func TestHandler_ConfigInitFailure(t *testing.T) {
	initErr := errors.New("s3 unavailable")
	useFakeConfig(t, nil, initErr)
	secrets := &fakeSecretProvider{}
	slackCalls := &[]slackCall{}
	client := slackClientForTest(t, slackCalls, `{"ok":true}`)

	err := invokeHandler(secrets, client, events.CloudwatchLogsEvent{})

	require.Error(t, err)
	assert.ErrorIs(t, err, initErr)
	assert.ErrorContains(t, err, "init config client")
	assert.Empty(t, secrets.calls)
	assert.Empty(t, *slackCalls)
}

func TestHandler_ConfigLoadFailure(t *testing.T) {
	loadErr := errors.New("config not found")
	useFakeConfig(t, &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return nil, loadErr
		},
	}, nil)
	secrets := &fakeSecretProvider{}
	slackCalls := &[]slackCall{}
	client := slackClientForTest(t, slackCalls, `{"ok":true}`)

	err := invokeHandler(secrets, client, events.CloudwatchLogsEvent{})

	require.Error(t, err)
	assert.ErrorIs(t, err, loadErr)
	assert.ErrorContains(t, err, "load config")
	assert.Empty(t, secrets.calls)
	assert.Empty(t, *slackCalls)
}

func TestHandler_NoSubscribers(t *testing.T) {
	useFakeConfig(t, &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return &AppConfig{}, nil
		},
	}, nil)
	secrets := &fakeSecretProvider{}
	slackCalls := &[]slackCall{}
	client := slackClientForTest(t, slackCalls, `{"ok":true}`)

	err := invokeHandler(secrets, client, events.CloudwatchLogsEvent{})

	require.Error(t, err)
	assert.ErrorContains(t, err, "one or more subscribers")
	assert.Empty(t, secrets.calls)
	assert.Empty(t, *slackCalls)
}

func TestHandler_TokenSecretFailure(t *testing.T) {
	errToken := errors.New("token secret unavailable")
	useFakeConfig(t, slackSubscriber("C1234567890"), nil)
	secrets := &fakeSecretProvider{err: errToken}
	slackCalls := &[]slackCall{}
	client := slackClientForTest(t, slackCalls, `{"ok":true}`)

	err := invokeHandler(secrets, client, events.CloudwatchLogsEvent{})

	require.Error(t, err)
	assert.ErrorIs(t, err, errToken)
	assert.ErrorContains(t, err, "get slack token secret")
	assert.Equal(t, []string{secret_slack_token}, secrets.calls)
	assert.Empty(t, *slackCalls)
}

func TestHandler_ParseFailurePostsNothing(t *testing.T) {
	t.Setenv("LOG_LEVEL", "DEBUG")
	useFakeConfig(t, slackSubscriber("C-config-channel"), nil)
	secrets := &fakeSecretProvider{}
	slackCalls := &[]slackCall{}
	client := slackClientForTest(t, slackCalls, `{"ok":true}`)
	logs := captureLogOutput(t)

	err := invokeHandler(secrets, client, events.CloudwatchLogsEvent{
		AWSLogs: events.CloudwatchLogsRawData{Data: "not-base64"},
	})

	require.Error(t, err)
	assert.Contains(t, logs.String(), "failed_to_parse_event")
	assert.Equal(t, []string{secret_slack_token}, secrets.calls)
	assert.Empty(t, *slackCalls)
}

func TestHandler_SlackPostFailureIsNonFatal(t *testing.T) {
	useFakeConfig(t, slackSubscriber("C-config-channel"), nil)
	secrets := &fakeSecretProvider{value: "xoxb-test"}
	slackCalls := &[]slackCall{}
	client := slackClientForTest(t, slackCalls, `{"ok":false,"error":"invalid_auth"}`)

	require.NoError(t, invokeHandler(secrets, client, testEvent(t)))
	require.Len(t, *slackCalls, 1)
	assert.Equal(t, []string{secret_slack_token}, secrets.calls)
}

func TestHandler_EKSFixture(t *testing.T) {
	useFakeConfig(t, slackSubscriber("C-config-channel"), nil)
	secrets := &fakeSecretProvider{value: "xoxb-test"}
	slackCalls := &[]slackCall{}
	client := slackClientForTest(t, slackCalls, `{"ok":true}`)

	data, err := os.ReadFile("../../testdata/eks_audit.json")
	require.NoError(t, err)
	var event events.CloudwatchLogsEvent
	require.NoError(t, json.Unmarshal(data, &event))

	parsed, err := event.AWSLogs.Parse()
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(parsed.LogStream, cloudwatch_eks_audit_log_prefix))
	assert.Equal(t, "/aws/eks/example-eks/cluster", parsed.LogGroup)

	require.NoError(t, invokeHandler(secrets, client, event))
	require.Len(t, *slackCalls, 1)
	assert.Equal(t, "C-config-channel", (*slackCalls)[0].channel)
	assert.NotEmpty(t, (*slackCalls)[0].blocks)
	assert.Equal(t, []string{secret_slack_token}, secrets.calls)
}

func TestHandler_PostsMessageWithConfigChannel(t *testing.T) {
	useFakeConfig(t, slackSubscriber("C-config-channel"), nil)
	secrets := &fakeSecretProvider{value: "xoxb-test"}
	slackCalls := &[]slackCall{}
	client := slackClientForTest(t, slackCalls, `{"ok":true}`)

	require.NoError(t, invokeHandler(secrets, client, testEvent(t)))

	require.Len(t, *slackCalls, 1)
	assert.Equal(t, "C-config-channel", (*slackCalls)[0].channel)
	assert.NotEmpty(t, (*slackCalls)[0].blocks)
	// The token is read once per invocation; the channel comes from the subscriber config.
	assert.Equal(t, []string{secret_slack_token}, secrets.calls)
}
