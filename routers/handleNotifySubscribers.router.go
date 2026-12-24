package routers

// Newsletter upload alerts (run 98): an admin announces a public video or
// playlist to the newsletter's subscribers, once.
//
//	GET  /admin/video/{query}/notify     {notification (or null), subscribers}
//	POST /admin/video/{query}/notify     records it, answers it, sends in the background
//	(the same under /admin/playlist/{query}/notify)
//
// 403 for anyone but admins, 409 for a video that isn't public or was
// already announced. Logic and rules live in package notify.

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/mux"
	"github.com/hillview.tv/coreAPI/db"
	"github.com/hillview.tv/coreAPI/env"
	"github.com/hillview.tv/coreAPI/mailer/courier"
	"github.com/hillview.tv/coreAPI/mailer/emails"
	"github.com/hillview.tv/coreAPI/middleware"
	"github.com/hillview.tv/coreAPI/notify"
	"github.com/hillview.tv/coreAPI/query"
	"github.com/hillview.tv/coreAPI/responder"
	"github.com/hillview.tv/coreAPI/telemetry"
)

func refOf(r *http.Request) (*int, *string) {
	q := mux.Vars(r)["query"]
	if id, err := strconv.Atoi(q); err == nil {
		return &id, nil
	}
	return nil, &q
}

// notifyTarget loads {query} as a video or a playlist; nil after an answer.
func notifyTarget(w http.ResponseWriter, r *http.Request, kind notify.Kind) *notify.Target {
	id, ident := refOf(r)
	switch kind {
	case notify.Video:
		v, err := query.GetVideo(db.DB, query.GetVideoRequest{ID: id, Identifier: ident})
		if err != nil {
			responder.SendError(w, "failed to get video", http.StatusInternalServerError, err)
			return nil
		}
		if v == nil {
			responder.SendError(w, "video not found", http.StatusNotFound)
			return nil
		}
		t := &notify.Target{Kind: kind, ID: v.ID, Key: v.UUID,
			Upload: emails.Upload{Title: v.Title, Description: v.Description, Image: v.Thumbnail, URL: "https://hillview.tv/watch?v=" + v.UUID}}
		if v.Status != nil {
			t.Status = v.Status.ID
		}
		return t
	default:
		p, err := query.GetPlaylist(db.DB, query.GetPlaylistRequest{ID: id, Identifier: ident})
		if err != nil {
			responder.SendError(w, "failed to get playlist", http.StatusInternalServerError, err)
			return nil
		}
		if p == nil {
			responder.SendError(w, "playlist not found", http.StatusNotFound)
			return nil
		}
		return &notify.Target{Kind: kind, ID: p.ID, Key: p.Route, Status: p.Status.ID,
			Upload: emails.Upload{Title: p.Name, Description: p.Description, Image: p.BannerImage, URL: "https://hillview.tv/playlist/" + p.Route}}
	}
}

func notifyAdmin(w http.ResponseWriter, r *http.Request) (userID int, ok bool) {
	u := middleware.WithUserModelValue(r.Context())
	if u == nil {
		responder.SendError(w, "failed to get user from context", http.StatusInternalServerError)
		return 0, false
	}
	if u.Authentication.ID != notify.AdminAuthentication {
		responder.SendError(w, "only admins can notify subscribers", http.StatusForbidden)
		return 0, false
	}
	return u.ID, true
}

func handleNotifyState(kind notify.Kind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := notifyAdmin(w, r); !ok {
			return
		}
		t := notifyTarget(w, r, kind)
		if t == nil {
			return
		}
		s := query.NewsletterStore{DB: db.DB}
		rec, err := s.Get(kind, t.ID)
		if err != nil {
			responder.SendError(w, "failed to read notification", http.StatusInternalServerError, err)
			return
		}
		subs, err := s.Subscribers()
		if err != nil {
			responder.SendError(w, "failed to count subscribers", http.StatusInternalServerError, err)
			return
		}
		responder.New(w, map[string]any{"notification": rec, "subscribers": len(subs), "public": t.Status == notify.PublicStatus})
	}
}

func handleNotify(kind notify.Kind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := middleware.WithUserModelValue(r.Context())
		if u == nil {
			responder.SendError(w, "failed to get user from context", http.StatusInternalServerError)
			return
		}
		t := notifyTarget(w, r, kind)
		if t == nil {
			return
		}
		rec, to, err := notify.Begin(query.NewsletterStore{DB: db.DB}, *t, u.ID, u.Authentication.ID, time.Now())
		var refused *notify.Error
		if errors.As(err, &refused) {
			msg := refused.Msg
			if refused.Record != nil {
				msg += " on " + refused.Record.SentAt.Format(time.RFC3339) + " (" + strconv.Itoa(refused.Record.Recipients) + " subscribers)"
			}
			responder.SendError(w, msg, refused.Status)
			return
		}
		if err != nil {
			responder.SendError(w, "failed to start the notification", http.StatusInternalServerError, err)
			return
		}
		target := *t
		telemetry.Go(context.Background(), "newsletter.notify", func(ctx context.Context) {
			send := func(m courier.Mail, key string) (*courier.Response, error) {
				return courier.SendIdempotent(courier.RESTBase(env.CourierSendGridURL), env.CourierKey, m, key)
			}
			res := notify.Deliver(ctx, send, target, to, time.Sleep)
			data := map[string]any{"kind": string(target.Kind), "target_id": target.ID, "recipients": len(to), "chunks": res.Chunks, "failed": res.Failed}
			if res.Failed > 0 {
				telemetry.Error(ctx, "newsletter.notify_failed", errors.Join(res.Errors...), data)
				return
			}
			log.Printf("newsletter.notify_sent: %v", data) // telemetry/ is identical across the APIs: no Info helper
		})
		responder.New(w, map[string]any{"notification": rec, "subscribers": len(to)})
	}
}

var (
	HandleGetVideoNotify    = handleNotifyState(notify.Video)
	HandleNotifyVideo       = handleNotify(notify.Video)
	HandleGetPlaylistNotify = handleNotifyState(notify.Playlist)
	HandleNotifyPlaylist    = handleNotify(notify.Playlist)
)
