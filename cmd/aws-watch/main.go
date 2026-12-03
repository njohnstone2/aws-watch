package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	log "github.com/sirupsen/logrus"
	"github.com/slack-go/slack"
)

const (
	secret_slack_token      = "slack_token"
	secret_slack_channel_id = "slack_channel_id"
)

type secretProvider interface {
	GetAwsSecret(name string) (string, error)
}

var (
	newSecretProvider = func(region string) secretProvider {
		return NewSecretsClient(region)
	}
	postSlack = slackPost
)

func handler(request events.CloudwatchLogsEvent) error {
	setLogger()
	LOG_LEVEL := os.Getenv("LOG_LEVEL")
	AWS_REGION := os.Getenv("REGION")

	log.WithFields(log.Fields{
		"data":       request.AWSLogs.Data,
		"log_level":  LOG_LEVEL,
		"aws_region": AWS_REGION,
	}).Info("inputs")

	// fetch secrets
	secretsClient := newSecretProvider(AWS_REGION)

	slackToken, err := secretsClient.GetAwsSecret(secret_slack_token)
	if err != nil {
		log.WithError(err).Error("failed_to_get_slack_token")
		return fmt.Errorf("get slack token secret: %w", err)
	}

	slackChannelId, err := secretsClient.GetAwsSecret(secret_slack_channel_id)
	if err != nil {
		log.WithError(err).Error("failed_to_get_slack_channel_id")
		return fmt.Errorf("get slack channel ID secret: %w", err)
	}

	log.WithFields(log.Fields{
		"token_present": slackToken != "",
		"channel_id":    slackChannelId,
	}).Debug("secrets")

	parsed, err := request.AWSLogs.Parse()
	if err != nil {
		log.WithError(err).Error("failed_to_parse_event")
		return err
	}

	log.WithField("count", len(parsed.LogEvents)).Info("events_received")
	if len(parsed.LogEvents) > 0 {
		for _, v := range parsed.LogEvents {
			log.WithField("data", v.Message).Debug("parsed_message")

			var event CloudtrailEvent
			err := json.Unmarshal([]byte(v.Message), &event)
			if err != nil {
				log.WithError(err).Error("failed_to_unmarshal_event")
				return err
			}

			msg := buildMessage(event)
			pErr := postSlack(slackToken, slackChannelId, msg)
			if pErr != nil {
				log.WithError(pErr).Error("failed_post_to_slack")
				return pErr
			}
		}
	}

	return nil
}

func main() {
	lambda.Start(handler)
}

func setLogger() {
	log.SetFormatter(&log.JSONFormatter{})
	loglevel := os.Getenv("LOG_LEVEL")

	switch strings.ToUpper(loglevel) {
	case "TRACE":
		log.SetLevel(log.TraceLevel)
	case "DEBUG":
		log.SetLevel(log.DebugLevel)
	case "INFO":
		log.SetLevel(log.InfoLevel)
	case "WARN":
		log.SetLevel(log.WarnLevel)
	case "ERROR":
		log.SetLevel(log.ErrorLevel)
	case "FATAL":
		log.SetLevel(log.FatalLevel)
	case "PANIC":
		log.SetLevel(log.PanicLevel)
	default:
		log.SetLevel(log.InfoLevel)
	}
}

func slackPost(token, channelId string, msg slack.Message, opts ...slack.Option) error {
	api := slack.New(token, opts...)
	channelID, timestamp, err := api.PostMessage(
		channelId,
		slack.MsgOptionBlocks(msg.Blocks.BlockSet...),
		slack.MsgOptionAsUser(true),
	)
	if err != nil {
		return err
	}
	log.WithFields(log.Fields{
		"channel_id": channelID,
		"timestamp":  timestamp,
	}).Info("Message successfully sent to channel")

	return nil
}
