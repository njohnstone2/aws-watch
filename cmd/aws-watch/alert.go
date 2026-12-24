package main

import (
	"fmt"
	"strings"
	"time"
)

// AlertMessage is the canonical alert payload rendered from a Notification.
// Alerting adapters convert it into their own API shape.
type AlertMessage struct {
	Title   string
	Details string
	Dedup   string
	State   string
}

func buildAlertMessage(n Notification) AlertMessage {
	var lines []string
	var title, dedup string

	if n.Kind == "eks" {
		title = fmt.Sprintf("EKS %s change detected in cluster `%s`", n.ObjectResource, n.ClusterName)
		lines = []string{
			fmt.Sprintf("Service: %s", "EKS"),
			fmt.Sprintf("Action: %s", n.Action),
			fmt.Sprintf("Cluster: %s", n.ClusterName),
			fmt.Sprintf("Resource: %s", n.ObjectResource),
			fmt.Sprintf("Name: %s", n.ObjectName),
			fmt.Sprintf("Namespace: %s", n.Namespace),
			fmt.Sprintf("URI: %s", n.Resource),
			fmt.Sprintf("Time: %s", n.Time.Format("2006-01-02 15:04:05")),
			fmt.Sprintf("Source IP: %s", n.SourceIP),
			fmt.Sprintf("UserAgent: %s", n.UserAgent),
			fmt.Sprintf("Username: %s", valueOrNA(n.Actor)),
		}
		if n.RequestObject != nil {
			lines = append(lines, "Request:\n```"+jsonPretty(n.RequestObject, "  ")+"```")
		}
		if n.ResponseObject != nil {
			lines = append(lines, "Response:\n```"+jsonPretty(n.ResponseObject, "  ")+"```")
		}
		dedup = fmt.Sprintf("eks:%s:%s:%s:%s:%d", n.ClusterName, n.ObjectResource, n.ObjectName, n.Action, n.Time.Unix())
	} else {
		title = fmt.Sprintf("AWS configuration change detected in account '%s'", n.AccountID)
		lines = []string{
			fmt.Sprintf("Account: %s", n.AccountID),
			fmt.Sprintf("Service: %s", n.Source),
			fmt.Sprintf("Action: %s", n.Action),
			fmt.Sprintf("Region: %s", n.Region),
			fmt.Sprintf("Time: %s", n.Time.Format("2006-01-02 15:04:05")),
			fmt.Sprintf("Source IP: %s", n.SourceIP),
			fmt.Sprintf("UserAgent: %s", n.UserAgent),
			fmt.Sprintf("User ARN: %s", valueOrNA(n.Actor)),
		}
		if n.RequestParams != nil {
			lines = append(lines, "Request Parameters:\n```"+jsonPretty(n.RequestParams, "  ")+"```")
		}
		dedup = fmt.Sprintf("cloudtrail:%s:%s:%s:%s:%d", n.AccountID, n.Source, n.Action, n.Region, n.Time.Unix())
	}

	return AlertMessage{
		Title:   title,
		Details: strings.Join(lines, "\n"),
		Dedup:   dedup,
		State:   "alerting",
	}
}

func valueOrNA(s string) string {
	if s == "" {
		return "N/A"
	}
	return s
}

// alertTimestamp returns seconds since epoch, falling back to current time.
func alertTimestamp(t time.Time) int64 {
	if t.IsZero() {
		return time.Now().Unix()
	}
	return t.Unix()
}
