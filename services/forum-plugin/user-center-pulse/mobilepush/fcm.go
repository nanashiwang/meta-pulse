package mobilepush

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"time"
)

var projectID = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)

// The sole destination is Google's FCM HTTP v1 service. No client-selected
// URL, proxy, redirects, cookies, or credentials from forum requests.
func fcmClient() *http.Client {
	return &http.Client{
		Timeout:       5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			DialContext:            (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
			TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
			TLSHandshakeTimeout:    2 * time.Second,
			ResponseHeaderTimeout:  4 * time.Second,
			MaxResponseHeaderBytes: 32 << 10,
			MaxConnsPerHost:        1,
			MaxIdleConns:           1,
			IdleConnTimeout:        45 * time.Second,
		},
	}
}

// Construct from a closed set of fields, not from a serialized source row.
// Non-storing deliveries avoid a queued lock-screen alert after quiet hours,
// revocation or an account switch. Navigation still requires a live session.
func payload(d delivery) ([]byte, error) {
	if d.seq <= 0 || d.room < 0 || d.token == "" {
		return nil, errUnavailable
	}
	data := map[string]string{"kind": "notification", "notification_id": strconv.FormatInt(d.seq, 10)}
	if d.room > 0 {
		data = map[string]string{"kind": "chat", "room_id": strconv.FormatInt(d.room, 10)}
	}
	message := map[string]any{
		"token":        d.token,
		"notification": map[string]string{"title": "METAR", "body": "你有新提醒，打开应用查看。"},
		"data":         data,
	}
	switch d.platform {
	case "android":
		message["android"] = map[string]any{"ttl": "0s", "priority": "HIGH", "notification": map[string]string{"tag": "metar-" + data["kind"]}}
	case "ios":
		message["apns"] = map[string]any{
			"headers": map[string]string{"apns-expiration": "0", "apns-push-type": "alert", "apns-priority": "10", "apns-collapse-id": "metar-" + data["kind"]},
			"payload": map[string]any{"aps": map[string]string{"sound": "default"}},
		}
	default:
		return nil, errUnavailable
	}
	return json.Marshal(map[string]any{"message": message})
}

func fcmSender(client *http.Client, project, access string) sendFunc {
	return func(ctx context.Context, d delivery) outcome {
		body, err := payload(d)
		if err != nil || !projectID.MatchString(project) || access == "" {
			return outcome{unavailable: true}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://fcm.googleapis.com/v1/projects/"+project+"/messages:send", bytes.NewReader(body))
		if err != nil {
			return outcome{unavailable: true}
		}
		req.Header.Set("Authorization", "Bearer "+access)
		req.Header.Set("Content-Type", "application/json")
		res, err := client.Do(req)
		if err != nil {
			return outcome{unavailable: true}
		}
		defer res.Body.Close()
		body, err = io.ReadAll(io.LimitReader(res.Body, 16385))
		if err != nil || len(body) > 16384 {
			return outcome{unavailable: true}
		}
		switch res.StatusCode {
		case http.StatusOK:
			return outcome{}
		case http.StatusNotFound:
			// A 404 alone can also mean a bad project. Only this exact
			// typed FCM response invalidates a registration.
			if fcmCode(body) == "UNREGISTERED" {
				return outcome{invalidToken: true}
			}
		case http.StatusForbidden:
			// A registration from a different Firebase project is a device
			// error; it must not trip the global service-identity backoff.
			if fcmCode(body) == "SENDER_ID_MISMATCH" {
				return outcome{}
			}
		case http.StatusBadRequest:
			// Malformed registrations must not block other devices; a 400
			// alone does not prove token invalidity. Do not replay it.
			return outcome{}
		}
		if res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 429 || res.StatusCode >= 500 {
			delay := 15 * time.Second << min(d.attempt, 3)
			if res.StatusCode == 429 {
				delay = max(delay, time.Minute)
			}
			header := res.Header.Get("Retry-After")
			if seconds, err := strconv.ParseUint(header, 10, 32); err == nil {
				delay = max(delay, time.Duration(seconds)*time.Second)
			} else if until, err := http.ParseTime(header); err == nil {
				delay = max(delay, time.Until(until))
			}
			return outcome{unavailable: true, retryAfter: min(delay, time.Hour)}
		}
		return outcome{unavailable: true}
	}
}

// Ignore free-form diagnostics: they can echo caller-supplied values.
func fcmCode(body []byte) string {
	var reply struct {
		Error struct {
			Details []struct {
				Type string `json:"@type"`
				Code string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &reply) == nil {
		for _, detail := range reply.Error.Details {
			if detail.Type == "type.googleapis.com/google.firebase.fcm.v1.FcmError" {
				return detail.Code
			}
		}
	}
	return ""
}
