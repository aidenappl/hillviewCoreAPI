// Package notify announces a public video or playlist to the newsletter's
// subscribers, once, when an admin asks (POST .../notify in the team
// dashboard). Nothing sends automatically. Begin checks and records the
// notification; Deliver sends it to Courier in chunks, in the background.
// It reads no environment: the handlers pass the store and the sender.
package notify

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/hillview.tv/coreAPI/mailer/courier"
	"github.com/hillview.tv/coreAPI/mailer/emails"
)

// Kind is what is announced.
type Kind string

const (
	Video    Kind = "video"
	Playlist Kind = "playlist"
)

// AdminAuthentication is the users.authentication id of admins: the same
// role the new-upload alert mails.
const AdminAuthentication = 3

// PublicStatus is the status id of a public video or playlist (what
// hillview.tv lists).
const PublicStatus = 1

// ChunkSize is the recipients per /v1/send. Courier takes up to 1000, but
// the app may send 120 a minute, counted per recipient, so chunks stay well
// under that and ChunkGap apart.
const (
	ChunkSize  = 50
	ChunkGap   = 65 * time.Second
	MaxRetries = 5
)

// Target is the video or playlist to announce.
type Target struct {
	Kind   Kind
	ID     int
	Key    string // the video's uuid, or the playlist's route: in the idempotency keys
	Status int
	Upload emails.Upload
}

// Record is a notification that went (or is going) out.
type Record struct {
	Kind       Kind      `json:"kind"`
	TargetID   int       `json:"target_id"`
	SentBy     int       `json:"sent_by"`
	SentAt     time.Time `json:"sent_at"`
	Recipients int       `json:"recipients"`
}

// ErrAlreadySent: the target was notified before (Record says when).
var ErrAlreadySent = errors.New("subscribers were already notified")

// Store is the database side (query.NewsletterStore).
type Store interface {
	// Subscribers is every subscribed newsletter address (SubscribersSQL).
	Subscribers() ([]string, error)
	// Record stores the notification; a second one for the same target
	// answers the first and ErrAlreadySent.
	Record(r Record) (*Record, error)
	// Get is the target's notification, or nil.
	Get(kind Kind, id int) (*Record, error)
}

// SubscribersSQL selects the recipients: exactly the subscribed rows of
// hillviewtv.newsletter (rows exist only after the double opt-in).
func SubscribersSQL() (string, []any, error) {
	return sq.Select("email").From("newsletter").Where(sq.Eq{"subscribed": true}).OrderBy("id").ToSql()
}

// Error is a refusal with its HTTP status.
type Error struct {
	Status int
	Msg    string
	Record *Record
}

func (e *Error) Error() string { return e.Msg }

// Begin checks that the user is an admin and the target public, and records
// the notification with its recipients. The caller then runs Deliver.
func Begin(s Store, t Target, userID, userAuthentication int, now time.Time) (*Record, []string, error) {
	if userAuthentication != AdminAuthentication {
		return nil, nil, &Error{Status: http.StatusForbidden, Msg: "only admins can notify subscribers"}
	}
	if t.Status != PublicStatus {
		return nil, nil, &Error{Status: http.StatusConflict, Msg: "only a public " + string(t.Kind) + " can be announced"}
	}
	if prev, err := s.Get(t.Kind, t.ID); err != nil {
		return nil, nil, err
	} else if prev != nil {
		return nil, nil, &Error{Status: http.StatusConflict, Msg: ErrAlreadySent.Error(), Record: prev}
	}
	to, err := s.Subscribers()
	if err != nil {
		return nil, nil, err
	}
	rec, err := s.Record(Record{Kind: t.Kind, TargetID: t.ID, SentBy: userID, SentAt: now.UTC(), Recipients: len(to)})
	if errors.Is(err, ErrAlreadySent) {
		return nil, nil, &Error{Status: http.StatusConflict, Msg: ErrAlreadySent.Error(), Record: rec}
	}
	if err != nil {
		return nil, nil, err
	}
	return rec, to, nil
}

// Sender sends one /v1/send with an idempotency key (courier.SendIdempotent).
type Sender func(m courier.Mail, idemKey string) (*courier.Response, error)

// Result is what Deliver did.
type Result struct {
	Chunks, Failed int
	Errors         []error
}

// IdempotencyKey is chunk i's key: a retry of the same chunk never sends twice.
func IdempotencyKey(t Target, i int) string {
	if t.Kind == Video {
		return fmt.Sprintf("hv-notify-%s-%d", t.Key, i)
	}
	return fmt.Sprintf("hv-notify-%s-%s-%d", t.Kind, t.Key, i)
}

// Mail is the email for t, without recipients.
func Mail(t Target) courier.Mail {
	pre := "A new video is up on HillviewTV."
	if t.Kind == Playlist {
		pre = "A new playlist is up on HillviewTV."
	}
	return emails.Build(emails.NewsletterUpload(t.Upload, pre))
}

// Deliver sends Mail(t) to `to` in ChunkSize chunks, ChunkGap apart. A
// chunk Courier refuses for its rate (429) or that fails in transport is
// retried with the same key up to MaxRetries times; other refusals are
// reported and the next chunk goes on. sleep is time.Sleep outside tests.
func Deliver(ctx context.Context, send Sender, t Target, to []string, sleep func(time.Duration)) Result {
	var res Result
	m := Mail(t)
	for i := 0; i*ChunkSize < len(to); i++ {
		if i > 0 {
			sleep(ChunkGap)
		}
		chunk := to[i*ChunkSize : min((i+1)*ChunkSize, len(to))]
		m.To = chunk
		key := IdempotencyKey(t, i)
		res.Chunks++
		var last error
		for try := 0; try <= MaxRetries; try++ {
			if ctx.Err() != nil {
				last = ctx.Err()
				break
			}
			if try > 0 {
				sleep(ChunkGap)
			}
			var retry bool
			retry, last = attempt(send, m, key, i)
			if !retry {
				break
			}
		}
		if last != nil {
			res.Failed++
			res.Errors = append(res.Errors, last)
		}
	}
	return res
}

// attempt sends one chunk: whether a retry may succeed, and the error.
func attempt(send Sender, m courier.Mail, key string, i int) (bool, error) {
	r, err := send(m, key)
	switch {
	case err != nil:
		return true, fmt.Errorf("chunk %d: %w", i, err)
	case r.StatusCode == http.StatusTooManyRequests:
		return true, fmt.Errorf("chunk %d: rate limited: %s", i, r.Body)
	case r.StatusCode >= 300 && r.StatusCode != http.StatusUnprocessableEntity:
		// 422 is `suppressed`: every address in the chunk unsubscribed.
		return false, fmt.Errorf("chunk %d: status %d: %s", i, r.StatusCode, r.Body)
	}
	return false, nil
}
