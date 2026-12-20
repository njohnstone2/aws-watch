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
	token   string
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

func slackClientFactoryForTest(t *testing.T, calls *[]slackCall, response string) func(token string) slackPoster {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.NoError(t, r.ParseForm())
		*calls = append(*calls, slackCall{
			token:   r.Form.Get("token"),
			channel: r.Form.Get("channel"),
			blocks:  r.Form.Get("blocks"),
		})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)

	return func(token string) slackPoster {
		return slack.New(token, slack.OptionAPIURL(server.URL+"/"))
	}
}

func invokeHandler(config configProvider, secrets secretProvider, newSlack func(token string) slackPoster, event events.CloudwatchLogsEvent) error {
	deps := handlerDeps{
		config:   config,
		secrets:  secrets,
		newSlack: newSlack,
	}
	return deps.handle(context.Background(), event)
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

func TestHandler_ConfigLoadFailure(t *testing.T) {
	loadErr := errors.New("config not found")
	config := &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return nil, loadErr
		},
	}
	secrets := &fakeSecretProvider{}
	slackCalls := &[]slackCall{}
	newSlack := slackClientFactoryForTest(t, slackCalls, `{"ok":true}`)

	err := invokeHandler(config, secrets, newSlack, events.CloudwatchLogsEvent{})

	require.Error(t, err)
	assert.ErrorIs(t, err, loadErr)
	assert.ErrorContains(t, err, "load config")
	assert.Empty(t, secrets.calls)
	assert.Empty(t, *slackCalls)
}

func TestHandler_NoSubscribers(t *testing.T) {
	config := &MockConfigClient{
		LoadConfigFunc: func(context.Context, string, string) (*AppConfig, error) {
			return &AppConfig{}, nil
		},
	}
	secrets := &fakeSecretProvider{}
	slackCalls := &[]slackCall{}
	newSlack := slackClientFactoryForTest(t, slackCalls, `{"ok":true}`)

	err := invokeHandler(config, secrets, newSlack, events.CloudwatchLogsEvent{})

	require.Error(t, err)
	assert.ErrorContains(t, err, "one or more subscribers")
	assert.Empty(t, secrets.calls)
	assert.Empty(t, *slackCalls)
}

func TestHandler_TokenSecretFailure(t *testing.T) {
	errToken := errors.New("token secret unavailable")
	secrets := &fakeSecretProvider{err: errToken}
	slackCalls := &[]slackCall{}
	newSlack := slackClientFactoryForTest(t, slackCalls, `{"ok":true}`)

	err := invokeHandler(slackSubscriber("C1234567890"), secrets, newSlack, events.CloudwatchLogsEvent{})

	require.Error(t, err)
	assert.ErrorIs(t, err, errToken)
	assert.ErrorContains(t, err, "get slack token secret")
	assert.Equal(t, []string{secret_slack_token}, secrets.calls)
	assert.Empty(t, *slackCalls)
}

func TestHandler_ParseFailurePostsNothing(t *testing.T) {
	setLogger("DEBUG")
	secrets := &fakeSecretProvider{value: "xoxb-super-secret-token"}
	slackCalls := &[]slackCall{}
	newSlack := slackClientFactoryForTest(t, slackCalls, `{"ok":true}`)
	logs := captureLogOutput(t)

	err := invokeHandler(slackSubscriber("C-config-channel"), secrets, newSlack, events.CloudwatchLogsEvent{
		AWSLogs: events.CloudwatchLogsRawData{Data: "not-base64"},
	})

	require.Error(t, err)
	output := logs.String()
	assert.NotContains(t, output, "xoxb-super-secret-token")
	assert.Contains(t, output, "failed_to_parse_event")
	assert.Equal(t, []string{secret_slack_token}, secrets.calls)
	assert.Empty(t, *slackCalls)
}

func TestHandler_SlackPostFailureIsNonFatal(t *testing.T) {
	secrets := &fakeSecretProvider{value: "xoxb-test"}
	slackCalls := &[]slackCall{}
	newSlack := slackClientFactoryForTest(t, slackCalls, `{"ok":false,"error":"invalid_auth"}`)

	require.NoError(t, invokeHandler(slackSubscriber("C-config-channel"), secrets, newSlack, testEvent(t)))
	require.Len(t, *slackCalls, 1)
	assert.Equal(t, []string{secret_slack_token}, secrets.calls)
}

func TestHandler_EKSFixture(t *testing.T) {
	secrets := &fakeSecretProvider{value: "xoxb-test"}
	slackCalls := &[]slackCall{}
	newSlack := slackClientFactoryForTest(t, slackCalls, `{"ok":true}`)

	data, err := os.ReadFile("../../testdata/eks_audit.json")
	require.NoError(t, err)
	var event events.CloudwatchLogsEvent
	require.NoError(t, json.Unmarshal(data, &event))

	parsed, err := event.AWSLogs.Parse()
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(parsed.LogStream, cloudwatch_eks_audit_log_prefix))
	assert.Equal(t, "/aws/eks/example-eks/cluster", parsed.LogGroup)

	require.NoError(t, invokeHandler(slackSubscriber("C-config-channel"), secrets, newSlack, event))
	require.Len(t, *slackCalls, 1)
	assert.Equal(t, "xoxb-test", (*slackCalls)[0].token)
	assert.Equal(t, "C-config-channel", (*slackCalls)[0].channel)
	assert.NotEmpty(t, (*slackCalls)[0].blocks)
	assert.Equal(t, []string{secret_slack_token}, secrets.calls)
}

func TestHandler_PostsMessageWithConfigChannel(t *testing.T) {
	secrets := &fakeSecretProvider{value: "xoxb-test"}
	slackCalls := &[]slackCall{}
	newSlack := slackClientFactoryForTest(t, slackCalls, `{"ok":true}`)

	require.NoError(t, invokeHandler(slackSubscriber("C-config-channel"), secrets, newSlack, testEvent(t)))

	require.Len(t, *slackCalls, 1)
	assert.Equal(t, "xoxb-test", (*slackCalls)[0].token)
	assert.Equal(t, "C-config-channel", (*slackCalls)[0].channel)
	assert.NotEmpty(t, (*slackCalls)[0].blocks)
	// The token is read once per invocation; the channel comes from the subscriber config.
	assert.Equal(t, []string{secret_slack_token}, secrets.calls)
}
