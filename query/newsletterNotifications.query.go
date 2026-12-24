package query

import (
	"database/sql"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/go-sql-driver/mysql"
	"github.com/hillview.tv/coreAPI/db"
	"github.com/hillview.tv/coreAPI/notify"
)

// NewsletterStore is notify.Store on hillviewtv: newsletter (the video API
// writes it after the double opt-in) and newsletter_notifications
// (migrations/2026-12-24-newsletter-notifications.sql).
type NewsletterStore struct{ DB *sql.DB }

func (s NewsletterStore) Subscribers() ([]string, error) {
	q, args, err := notify.SubscribersSQL()
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to list subscribers: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		if e != "" {
			out = append(out, e)
		}
	}
	return out, rows.Err()
}

func (s NewsletterStore) Record(r notify.Record) (*notify.Record, error) {
	q, args, err := sq.Insert("newsletter_notifications").Columns("kind", "target_id", "sent_by", "sent_at", "recipients").
		Values(string(r.Kind), r.TargetID, r.SentBy, r.SentAt.UTC().Format("2006-01-02 15:04:05"), r.Recipients).ToSql()
	if err != nil {
		return nil, err
	}
	if _, err := s.DB.Exec(q, args...); err != nil {
		var me *mysql.MySQLError
		if errors.As(err, &me) && me.Number == db.ErDupEntry {
			prev, gerr := s.Get(r.Kind, r.TargetID)
			if gerr != nil {
				return nil, gerr
			}
			return prev, notify.ErrAlreadySent
		}
		return nil, fmt.Errorf("failed to record notification: %w", err)
	}
	return &r, nil
}

func (s NewsletterStore) Get(kind notify.Kind, id int) (*notify.Record, error) {
	q, args, err := sq.Select("kind", "target_id", "sent_by", "sent_at", "recipients").From("newsletter_notifications").
		Where(sq.Eq{"kind": string(kind), "target_id": id}).ToSql()
	if err != nil {
		return nil, err
	}
	var r notify.Record
	var k string
	var at any // time.Time with parseTime in the DSN, else bytes
	err = s.DB.QueryRow(q, args...).Scan(&k, &r.TargetID, &r.SentBy, &at, &r.Recipients)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read notification: %w", err)
	}
	r.Kind = notify.Kind(k)
	switch v := at.(type) {
	case time.Time:
		r.SentAt = v.UTC()
	case []byte:
		if r.SentAt, err = time.Parse("2006-01-02 15:04:05", string(v)); err != nil {
			return nil, fmt.Errorf("notification sent_at %q: %w", v, err)
		}
	}
	return &r, nil
}
