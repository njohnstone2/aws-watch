package main

import (
	"context"
	"fmt"
	"strings"
)

const (
	discordTitleLimit       = 256
	discordDescriptionLimit = 4096
	discordFieldNameLimit   = 256
	discordFieldValueLimit  = 1024
	discordMaxFields        = 25
	discordAlertColor       = 15158332
)

// DiscordNotifier adapts a Notification to a Discord webhook embed.
type DiscordNotifier struct {
	doer       HTTPDoer
	webhookURL string
}

func (n *DiscordNotifier) Type() string { return "discord" }

func (n *DiscordNotifier) Send(ctx context.Context, dest Destination, ev Notification) error {
	if n.webhookURL == "" {
		return fmt.Errorf("discord webhook URL is empty")
	}
	return postJSON(ctx, httpDoerOrNew(n.doer), n.webhookURL, buildDiscordPayload(ev), nil)
}

type discordField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type discordEmbed struct {
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty"`
	Color       int            `json:"color"`
	Fields      []discordField `json:"fields"`
}

type discordWebhookPayload struct {
	Embeds []discordEmbed `json:"embeds"`
}

func discordTruncate(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max <= 3 {
		return string(runes[:max])
	}
	return string(runes[:max-3]) + "..."
}

func discordFieldValue(s string) string {
	if s == "" {
		return "N/A"
	}
	return discordTruncate(s, discordFieldValueLimit)
}

func buildDiscordPayload(n Notification) discordWebhookPayload {
	embed := discordEmbed{Color: discordAlertColor}
	if n.Kind == "eks" {
		embed.Title = fmt.Sprintf("EKS %s change detected in cluster `%s`", n.ObjectResource, n.ClusterName)
		embed.Fields = []discordField{
			{Name: "Service", Value: "EKS", Inline: true},
			{Name: "Action", Value: discordFieldValue(n.Action), Inline: true},
			{Name: "Cluster", Value: discordFieldValue(n.ClusterName), Inline: true},
			{Name: "Resource", Value: discordFieldValue(n.ObjectResource), Inline: true},
			{Name: "Name", Value: discordFieldValue(n.ObjectName), Inline: true},
			{Name: "Namespace", Value: discordFieldValue(n.Namespace), Inline: true},
			{Name: "Time", Value: discordFieldValue(n.Time.Format("2006-01-02 15:04:05")), Inline: true},
			{Name: "Source IP", Value: discordFieldValue(n.SourceIP), Inline: true},
			{Name: "UserAgent", Value: discordFieldValue(n.UserAgent)},
			{Name: "Username", Value: discordFieldValue(n.Actor)},
		}
		var sections []string
		if n.RequestObject != nil {
			sections = append(sections, fmt.Sprintf("**Request:**\n```%s```", jsonPretty(n.RequestObject, "  ")))
		}
		if n.ResponseObject != nil {
			sections = append(sections, fmt.Sprintf("**Response:**\n```%s```", jsonPretty(n.ResponseObject, "  ")))
		}
		embed.Description = discordTruncate(strings.Join(sections, "\n"), discordDescriptionLimit)
	} else {
		embed.Title = fmt.Sprintf("AWS configuration change detected in account '%s'", n.AccountID)
		embed.Fields = []discordField{
			{Name: "Service", Value: discordFieldValue(n.Source), Inline: true},
			{Name: "Action", Value: discordFieldValue(n.Action), Inline: true},
			{Name: "Region", Value: discordFieldValue(n.Region), Inline: true},
			{Name: "Time", Value: discordFieldValue(n.Time.Format("2006-01-02 15:04:05")), Inline: true},
			{Name: "Source IP", Value: discordFieldValue(n.SourceIP), Inline: true},
			{Name: "UserAgent", Value: discordFieldValue(n.UserAgent)},
			{Name: "User ARN", Value: discordFieldValue(n.Actor)},
		}
		if n.RequestParams != nil {
			embed.Description = "**Request Parameters:**\n```" +
				discordTruncate(jsonPretty(n.RequestParams, "  "), discordDescriptionLimit-32) + "```"
		}
	}

	embed.Title = discordTruncate(embed.Title, discordTitleLimit)
	if len(embed.Fields) > discordMaxFields {
		embed.Fields = embed.Fields[:discordMaxFields]
	}
	for i := range embed.Fields {
		embed.Fields[i].Name = discordTruncate(embed.Fields[i].Name, discordFieldNameLimit)
	}

	return discordWebhookPayload{Embeds: []discordEmbed{embed}}
}
