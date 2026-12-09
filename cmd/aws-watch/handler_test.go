package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/aws/aws-lambda-go/events"
	log "github.com/sirupsen/logrus"
	"github.com/slack-go/slack"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSecretProvider struct {
	values map[string]string
	errs   map[string]error
	calls  []string
}

func (f *fakeSecretProvider) GetAwsSecret(name string) (string, error) {
	f.calls = append(f.calls, name)
	if err := f.errs[name]; err != nil {
		return "", err
	}
	return f.values[name], nil
}

type slackCall struct {
	token   string
	channel string
	msg     slack.Message
}

func useFakeSecrets(t *testing.T, provider secretProvider) {
	t.Helper()
	original := newSecretProvider
	newSecretProvider = func(string) secretProvider { return provider }
	t.Cleanup(func() { newSecretProvider = original })
}

func useFakeConfig(t *testing.T, provider configProvider, initErr error) {
	t.Helper()
	original := newConfigProvider
	newConfigProvider = func(context.Context, string) (configProvider, error) {
		return provider, initErr
	}
	t.Cleanup(func() { newConfigProvider = original })
}

func stubSlack(t *testing.T) *[]slackCall {
	t.Helper()
	original := postSlack
	calls := &[]slackCall{}
	postSlack = func(token, channel string, msg slack.Message, _ ...slack.Option) error {
		*calls = append(*calls, slackCall{token: token, channel: channel, msg: msg})
		return nil
	}
	t.Cleanup(func() { postSlack = original })
	return calls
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
	useFakeSecrets(t, secrets)
	slackCalls := stubSlack(t)

	err := handler(events.CloudwatchLogsEvent{})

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
	useFakeSecrets(t, secrets)
	slackCalls := stubSlack(t)

	err := handler(events.CloudwatchLogsEvent{})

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
	useFakeSecrets(t, &fakeSecretProvider{})
	slackCalls := stubSlack(t)

	err := handler(events.CloudwatchLogsEvent{})

	require.Error(t, err)
	assert.ErrorContains(t, err, "one or more subscribers")
	assert.Empty(t, *slackCalls)
}

func TestHandler_TokenSecretFailure(t *testing.T) {
	errToken := errors.New("token secret unavailable")
	useFakeConfig(t, slackSubscriber("C1234567890"), nil)
	secrets := &fakeSecretProvider{errs: map[string]error{secret_slack_token: errToken}}
	useFakeSecrets(t, secrets)
	slackCalls := stubSlack(t)

	err := handler(events.CloudwatchLogsEvent{})

	require.Error(t, err)
	assert.ErrorIs(t, err, errToken)
	assert.ErrorContains(t, err, "get slack token secret")
	assert.Equal(t, []string{secret_slack_token}, secrets.calls)
	assert.Empty(t, *slackCalls)
}

func TestHandler_DoesNotLogTokenValue(t *testing.T) {
	t.Setenv("LOG_LEVEL", "DEBUG")
	useFakeConfig(t, slackSubscriber("C1234567890"), nil)
	secrets := &fakeSecretProvider{values: map[string]string{
		secret_slack_token: "xoxb-super-secret-token",
	}}
	useFakeSecrets(t, secrets)
	slackCalls := stubSlack(t)
	logs := captureLogOutput(t)

	// Invalid base64 fails at the parse step, so no Slack call is made.
	err := handler(events.CloudwatchLogsEvent{
		AWSLogs: events.CloudwatchLogsRawData{Data: "not-base64"},
	})

	require.Error(t, err)
	output := logs.String()
	assert.NotContains(t, output, "xoxb-super-secret-token")
	assert.Contains(t, output, "failed_to_parse_event")
	assert.Empty(t, *slackCalls)
}

func TestHandler_EKSFixture(t *testing.T) {
	useFakeConfig(t, slackSubscriber("C-config-channel"), nil)
	useFakeSecrets(t, &fakeSecretProvider{values: map[string]string{
		secret_slack_token: "xoxb-test",
	}})
	slackCalls := stubSlack(t)

	data, err := os.ReadFile("../../testdata/eks_audit.json")
	require.NoError(t, err)
	var event events.CloudwatchLogsEvent
	require.NoError(t, json.Unmarshal(data, &event))

	parsed, err := event.AWSLogs.Parse()
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(parsed.LogStream, cloudwatch_eks_audit_log_prefix))
	assert.Equal(t, "/aws/eks/example-eks/cluster", parsed.LogGroup)

	require.NoError(t, handler(event))
	require.Len(t, *slackCalls, 1)
	assert.Equal(t, "C-config-channel", (*slackCalls)[0].channel)
	assert.NotEmpty(t, (*slackCalls)[0].msg.Blocks.BlockSet)
}

func TestHandler_PostsMessageWithConfigChannel(t *testing.T) {
	useFakeConfig(t, slackSubscriber("C-config-channel"), nil)
	secrets := &fakeSecretProvider{values: map[string]string{
		secret_slack_token: "xoxb-test",
	}}
	useFakeSecrets(t, secrets)
	slackCalls := stubSlack(t)

	require.NoError(t, handler(testEvent(t)))

	require.Len(t, *slackCalls, 1)
	assert.Equal(t, "xoxb-test", (*slackCalls)[0].token)
	assert.Equal(t, "C-config-channel", (*slackCalls)[0].channel)
	assert.NotEmpty(t, (*slackCalls)[0].msg.Blocks.BlockSet)
	// The channel ID comes from the subscriber config, not Secrets Manager.
	assert.Equal(t, []string{secret_slack_token}, secrets.calls)
}
