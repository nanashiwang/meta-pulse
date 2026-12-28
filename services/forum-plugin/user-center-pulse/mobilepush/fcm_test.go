package mobilepush

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestQuietChinaTime(t *testing.T) {
	for hour := 0; hour < 24; hour++ {
		at := time.Date(2026, 12, 28, hour-8, 0, 0, 0, time.UTC).Unix()
		if quiet(at, -1, -1) || !quiet(at, 8, 8) || quiet(at, 23, 7) != (hour >= 23 || hour < 7) || quiet(at, 9, 15) != (hour >= 9 && hour < 15) {
			t.Fatalf("unexpected quiet result at hour %d", hour)
		}
	}
}

func TestDisabledAndUnsafeConfiguration(t *testing.T) {
	t.Setenv("METAR_MOBILE_PUSH_ENABLED", "")
	svc := Start(t.Context())
	if ok, err := svc.Enabled(t.Context(), "12"); ok || err != nil {
		t.Fatal("default must be off")
	}
	if _, err := svc.Apply(t.Context(), "12", "request-id", Command{}); !errors.Is(err, errUnavailable) {
		t.Fatal("disabled write")
	}
	for _, dsn := range []string{"", "user@tcp(127.0.0.1:1)/", "user@tcp(127.0.0.1:1)/fixture?tls=skip-verify", "user@tcp(127.0.0.1:1)/fixture?tls=preferred"} {
		if db, err := pool(dsn); err == nil || db != nil {
			t.Fatal("accepted unsafe connection")
		}
	}
	if projectID.MatchString("bad.example/path") || bearer.MatchString("bad\r\nexample") {
		t.Fatal("untrusted request framing")
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }

func TestFCMPrivateAllowlist(t *testing.T) {
	for _, tc := range []struct {
		platform string
		room     int64
		data     map[string]string
	}{
		{"android", 9007199254740993, map[string]string{"kind": "chat", "room_id": "9007199254740993"}},
		{"ios", 0, map[string]string{"kind": "notification", "notification_id": "9007199254740995"}},
	} {
		client := fcmClient()
		if client.Transport.(*http.Transport).Proxy != nil || client.Timeout == 0 {
			t.Fatal("unsafe client")
		}
		d := delivery{candidate: candidate{device: 45, room: tc.room, seq: 9007199254740995}, platform: tc.platform, token: "synthetic-device-registration"}
		client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "https://fcm.googleapis.com/v1/projects/test-project/messages:send" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer synthetic-access" || r.Header.Get("Content-Type") != "application/json" {
				t.Fatal("wrong trusted destination or authorization")
			}
			var body struct {
				Message map[string]json.RawMessage `json:"message"`
			}
			decoder := json.NewDecoder(r.Body)
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&body); err != nil {
				t.Fatal("invalid body")
			}
			m := body.Message
			var fields map[string]string
			var token string
			if len(m) != 4 || json.Unmarshal(m["token"], &token) != nil || token != d.token || json.Unmarshal(m["data"], &fields) != nil || !reflect.DeepEqual(fields, tc.data) {
				t.Fatal("data is not an opaque hint")
			}
			if string(m["notification"]) != `{"body":"你有新提醒，打开应用查看。","title":"METAR"}` {
				t.Fatal("non-generic notification")
			}
			if tc.platform == "ios" && !strings.Contains(string(m["apns"]), `"apns-expiration":"0"`) || tc.platform == "android" && !strings.Contains(string(m["android"]), `"ttl":"0s"`) {
				t.Fatal("must not queue stale delivery")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{}`))}, nil
		})
		if got := fcmSender(client, "test-project", "synthetic-access")(t.Context(), d); got != (outcome{}) {
			t.Fatal("stub delivery failed")
		}
	}
}

func TestFCMFailuresAreClassifiedWithoutEchoing(t *testing.T) {
	const unregistered = `{"error":{"details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`
	d := delivery{candidate: candidate{seq: 3}, platform: "ios", token: "synthetic-device-registration", attempt: 1}
	for _, tc := range []struct {
		code int
		body string
		want outcome
	}{
		{403, strings.Replace(unregistered, "UNREGISTERED", "SENDER_ID_MISMATCH", 1), outcome{}},
		{404, unregistered, outcome{invalidToken: true}},
		{404, `{"error":{"message":"UNREGISTERED"}}`, outcome{unavailable: true}},
		{401, unregistered, outcome{unavailable: true, retryAfter: 90 * time.Second}},
		{429, "", outcome{unavailable: true, retryAfter: 90 * time.Second}},
		{503, "", outcome{unavailable: true, retryAfter: 90 * time.Second}},
		{400, "invalid", outcome{}},
		{307, "redirect", outcome{unavailable: true}},
		{200, strings.Repeat("a", 16385), outcome{unavailable: true}},
		{0, "", outcome{unavailable: true}},
	} {
		calls := 0
		client := fcmClient()
		client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			if tc.code == 0 {
				return nil, errors.New("synthetic transport diagnostic")
			}
			return &http.Response{StatusCode: tc.code, Header: http.Header{"Retry-After": {"90"}, "Location": {"https://elsewhere.invalid"}}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		})
		got := fcmSender(client, "test-project", "synthetic-access")(context.Background(), d)
		if got != tc.want || calls != 1 {
			t.Fatalf("incorrect outcome or retried/redirected code %d", tc.code)
		}
	}
}
