package notify

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hillview.tv/coreAPI/mailer/courier"
	"github.com/hillview.tv/coreAPI/mailer/emails"
)

type fakeStore struct {
	subs    []string
	records map[string]*Record
}

func (f *fakeStore) Subscribers() ([]string, error) { return f.subs, nil }
func (f *fakeStore) Get(k Kind, id int) (*Record, error) {
	return f.records[fmt.Sprint(k, id)], nil
}
func (f *fakeStore) Record(r Record) (*Record, error) {
	key := fmt.Sprint(r.Kind, r.TargetID)
	if prev := f.records[key]; prev != nil {
		return prev, ErrAlreadySent
	}
	f.records[key] = &r
	return &r, nil
}

func subscribers(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("s%d@example.com", i)
	}
	return out
}

var video = Target{Kind: Video, ID: 7, Key: "uuid-7", Status: PublicStatus,
	Upload: emails.Upload{Title: "Spring Musical", Description: "Opening night.", Image: "https://image.mux.com/abc/thumbnail.jpg?time=3&width=1280&height=720", URL: "https://hillview.tv/watch?v=uuid-7"}}

func status(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

func TestBegin(t *testing.T) {
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	s := &fakeStore{subs: subscribers(119), records: map[string]*Record{}}
	for _, c := range []struct {
		name string
		auth int
		t    Target
		want int
	}{
		{"student", 2, video, 403},
		{"staff, not admin", 5, video, 403},
		{"unlisted", AdminAuthentication, Target{Kind: Video, ID: 8, Status: 3}, 409},
		{"draft", AdminAuthentication, Target{Kind: Video, ID: 9, Status: 2}, 409},
	} {
		if _, _, err := Begin(s, c.t, 1, c.auth, now); status(err) != c.want {
			t.Errorf("%s: %v, want %d", c.name, err, c.want)
		}
	}
	if len(s.records) != 0 {
		t.Fatalf("refusals recorded: %v", s.records)
	}
	rec, to, err := Begin(s, video, 42, AdminAuthentication, now)
	if err != nil || rec.Recipients != 119 || rec.SentBy != 42 || !rec.SentAt.Equal(now) || len(to) != 119 {
		t.Fatalf("admin: %+v %d %v", rec, len(to), err)
	}
	_, _, err = Begin(s, video, 43, AdminAuthentication, now.Add(time.Hour))
	var e *Error
	if !errors.As(err, &e) || e.Status != 409 || e.Record == nil || e.Record.SentBy != 42 {
		t.Fatalf("second notify: %v", err)
	}
}

// The recipients are exactly the subscribed rows.
func TestSubscribersSQL(t *testing.T) {
	q, args, err := SubscribersSQL()
	if err != nil || q != "SELECT email FROM newsletter WHERE subscribed = ? ORDER BY id" || len(args) != 1 || args[0] != true {
		t.Fatalf("%q %v %v", q, args, err)
	}
}

type call struct {
	to  []string
	key string
}

func TestDeliverChunksWithKeys(t *testing.T) {
	var calls []call
	var slept []time.Duration
	send := func(m courier.Mail, key string) (*courier.Response, error) {
		calls = append(calls, call{append([]string(nil), m.To...), key})
		if m.Template != "generic" || m.Group != "newsletter" || m.Data["title"] != "Spring Musical" {
			t.Errorf("mail = %+v", m)
		}
		return &courier.Response{StatusCode: 202}, nil
	}
	to := subscribers(119)
	res := Deliver(context.Background(), send, video, to, func(d time.Duration) { slept = append(slept, d) })
	if res.Chunks != 3 || res.Failed != 0 || len(calls) != 3 || len(slept) != 2 {
		t.Fatalf("res %+v, %d calls, slept %v", res, len(calls), slept)
	}
	var got []string
	for i, c := range calls {
		if c.key != fmt.Sprintf("hv-notify-uuid-7-%d", i) || len(c.to) > ChunkSize {
			t.Errorf("call %d: key %s, %d recipients", i, c.key, len(c.to))
		}
		got = append(got, c.to...)
	}
	if strings.Join(got, ",") != strings.Join(to, ",") {
		t.Error("every subscriber exactly once, in order")
	}
}

func TestDeliverRetriesRateLimitWithTheSameKey(t *testing.T) {
	var keys []string
	n := 0
	send := func(m courier.Mail, key string) (*courier.Response, error) {
		keys = append(keys, key)
		n++
		switch n {
		case 1:
			return &courier.Response{StatusCode: http.StatusTooManyRequests}, nil
		case 2:
			return nil, errors.New("timeout")
		}
		return &courier.Response{StatusCode: 202}, nil
	}
	res := Deliver(context.Background(), send, video, subscribers(10), func(time.Duration) {})
	if res.Failed != 0 || strings.Join(keys, ",") != "hv-notify-uuid-7-0,hv-notify-uuid-7-0,hv-notify-uuid-7-0" {
		t.Fatalf("res %+v keys %v", res, keys)
	}
}

func TestDeliverReportsRefusalsAndGoesOn(t *testing.T) {
	n := 0
	send := func(m courier.Mail, key string) (*courier.Response, error) {
		n++
		if n == 1 {
			return &courier.Response{StatusCode: 404, Body: "unknown_template"}, nil
		}
		return &courier.Response{StatusCode: 422, Body: "suppressed"}, nil
	}
	res := Deliver(context.Background(), send, video, subscribers(60), func(time.Duration) {})
	if n != 2 || res.Failed != 1 || len(res.Errors) != 1 {
		t.Fatalf("n %d res %+v", n, res)
	}
}

func TestPlaylistKey(t *testing.T) {
	if k := IdempotencyKey(Target{Kind: Playlist, Key: "drama-2026"}, 1); k != "hv-notify-playlist-drama-2026-1" {
		t.Error(k)
	}
}
