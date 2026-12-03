package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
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

func stubSlack(t *testing.T) *[]slackCall {
	t.Helper()
	original := postSlack
	calls := &[]slackCall{}
	postSlack = func(token, channel string, msg slack.Message, opts ...slack.Option) error {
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

func TestHandler_TokenSecretFailure(t *testing.T) {
	errToken := errors.New("token secret unavailable")
	secrets := &fakeSecretProvider{
		errs: map[string]error{secret_slack_token: errToken},
	}
	useFakeSecrets(t, secrets)
	slackCalls := stubSlack(t)

	err := handler(events.CloudwatchLogsEvent{})

	require.Error(t, err)
	assert.ErrorIs(t, err, errToken)
	assert.ErrorContains(t, err, "get slack token secret")
	assert.Equal(t, []string{secret_slack_token}, secrets.calls)
	assert.Empty(t, *slackCalls)
}

func TestHandler_ChannelSecretFailure(t *testing.T) {
	errChannel := errors.New("channel secret unavailable")
	secrets := &fakeSecretProvider{
		values: map[string]string{secret_slack_token: "xoxb-test"},
		errs:   map[string]error{secret_slack_channel_id: errChannel},
	}
	useFakeSecrets(t, secrets)
	slackCalls := stubSlack(t)

	err := handler(events.CloudwatchLogsEvent{})

	require.Error(t, err)
	assert.ErrorIs(t, err, errChannel)
	assert.ErrorContains(t, err, "get slack channel ID secret")
	assert.Equal(t, []string{secret_slack_token, secret_slack_channel_id}, secrets.calls)
	assert.Empty(t, *slackCalls)
}

func TestHandler_DoesNotLogTokenValue(t *testing.T) {
	t.Setenv("LOG_LEVEL", "DEBUG")
	secrets := &fakeSecretProvider{
		values: map[string]string{
			secret_slack_token:      "xoxb-super-secret-token",
			secret_slack_channel_id: "C1234567890",
		},
	}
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
	assert.Contains(t, output, "token_present")
	assert.Contains(t, output, "C1234567890") // channel ID is not a secret
	assert.Empty(t, *slackCalls)
}

func TestHandler_PostsMessageWithFetchedSecrets(t *testing.T) {
	secrets := &fakeSecretProvider{
		values: map[string]string{
			secret_slack_token:      "xoxb-test",
			secret_slack_channel_id: "C1234567890",
		},
	}
	useFakeSecrets(t, secrets)
	slackCalls := stubSlack(t)

	data, err := os.ReadFile("../../testdata/ec2_sg.json")
	require.NoError(t, err)
	var event events.CloudwatchLogsEvent
	require.NoError(t, json.Unmarshal(data, &event))

	require.NoError(t, handler(event))
	require.Len(t, *slackCalls, 1)
	assert.Equal(t, "xoxb-test", (*slackCalls)[0].token)
	assert.Equal(t, "C1234567890", (*slackCalls)[0].channel)
	assert.NotEmpty(t, (*slackCalls)[0].msg.Blocks.BlockSet)
	assert.Equal(t, []string{secret_slack_token, secret_slack_channel_id}, secrets.calls)
}
