package main

import (
	"context"
	"encoding/json"
	"fmt"

	log "github.com/sirupsen/logrus"
	"github.com/slack-go/slack"
)

// SlackNotifier adapts a Notification to Slack Block Kit.
type SlackNotifier struct {
	newSlack func(token string) slackPoster
	token    string
}

func (n *SlackNotifier) Type() string { return "slack" }

func (n *SlackNotifier) Send(ctx context.Context, dest Destination, ev Notification) error {
	return postToSlack(ctx, n.newSlack(n.token), dest.ChannelID, buildSlackMessage(ev))
}

func buildMessage(e Event) slack.Message {
	return buildSlackMessage(NormalizeEvent(e))
}

func buildCloudTrailMessage(e CloudtrailEvent) slack.Message {
	return buildSlackMessage(NormalizeEvent(Event{EventSource: e.EventSource, Cloudtrail: &e}))
}

func buildEKSMessage(e EKSEvent) slack.Message {
	return buildSlackMessage(NormalizeEvent(Event{EventSource: "EKS", EKS: &e}))
}

func buildSlackMessage(n Notification) slack.Message {
	if n.Kind == "eks" {
		return buildSlackEKSMessage(n)
	}
	return buildSlackCloudTrailMessage(n)
}

func buildSlackEKSMessage(n Notification) slack.Message {
	headerText := slack.NewTextBlockObject("plain_text", fmt.Sprintf("EKS %s change detected in cluster `%s`", n.ObjectResource, n.ClusterName), false, false)
	headerSection := slack.NewHeaderBlock(headerText, slack.HeaderBlockOptionBlockID("test_block"))

	username := n.Actor
	if username == "" {
		username = "N/A"
	}

	fields := []*slack.TextBlockObject{
		slack.NewTextBlockObject("mrkdwn", "*Service:*\nEKS", false, false),
		slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*Time:*\n%s", n.Time.Format("2006-01-02 15:04:05")), false, false),
		slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*Source IP:*\n%s", n.SourceIP), false, false),
		slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*UserAgent:*\n%s", n.UserAgent), false, false),
		slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*Action:*\n%s", n.Action), false, false),
		slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*Username:*\n%s", username), false, false),
	}
	fieldsSection := slack.NewSectionBlock(nil, fields, nil)

	uriText := slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*Request URI:*\n```%s```", n.Resource), false, false)
	msg := slack.NewBlockMessage(headerSection, fieldsSection, slack.NewSectionBlock(uriText, nil, nil))

	if n.RequestObject != nil {
		reqObj := toJsonString(n.RequestObject)
		log.WithField("data", reqObj).Debug("request_object")
		reqText := slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*Request:*\n```%v```", reqObj), false, false)
		msg.Blocks.BlockSet = append(msg.Blocks.BlockSet, slack.NewSectionBlock(reqText, nil, nil))
	}
	if n.ResponseObject != nil {
		responseObject := toJsonString(n.ResponseObject)
		log.WithField("data", responseObject).Debug("response_object")
		responseText := slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*Response:*\n```%v```", responseObject), false, false)
		msg.Blocks.BlockSet = append(msg.Blocks.BlockSet, slack.NewSectionBlock(responseText, nil, nil))
	}
	return msg
}

func buildSlackCloudTrailMessage(n Notification) slack.Message {
	headerText := slack.NewTextBlockObject("plain_text", fmt.Sprintf("AWS configuration change detected in account '%s'", n.AccountID), false, false)
	headerSection := slack.NewHeaderBlock(headerText, slack.HeaderBlockOptionBlockID("test_block"))

	reqParams := toJsonString(n.RequestParams)
	log.WithField("data", reqParams).Debug("request_parameters")

	fields := []*slack.TextBlockObject{
		slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*Service:*\n%s", n.Source), false, false),
		slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*Time:*\n%s", n.Time.Format("2006-01-02 15:04:05")), false, false),
		slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*Source IP:*\n%s", n.SourceIP), false, false),
		slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*UserAgent:*\n%s", n.UserAgent), false, false),
		slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*Region:*\n%s", n.Region), false, false),
		slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*Action:*\n%s", n.Action), false, false),
	}
	fieldsSection := slack.NewSectionBlock(nil, fields, nil)

	actor := n.Actor
	if actor == "" {
		actor = "N/A"
	}
	identityText := slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*User ARN:*\n```%s```", actor), false, false)
	detailsText := slack.NewTextBlockObject("mrkdwn", fmt.Sprintf("*Request Parameters:*\n```%v```", reqParams), false, false)

	return slack.NewBlockMessage(
		headerSection,
		fieldsSection,
		slack.NewSectionBlock(identityText, nil, nil),
		slack.NewSectionBlock(detailsText, nil, nil),
	)
}

func toJsonString(data interface{}) string {
	b, err := json.MarshalIndent(data, "", "    ")
	if err != nil {
		log.WithError(err).Error("failed_to_parse_params")
	}
	return string(b)
}
