// Package emails builds every HillviewTV email for Courier's org template `generic`: the
// content (title, body HTML, one button), the brand (Brand) and the /v1/send body (Build).
// It reads no environment, so its tests write the variants the test sends use.
package emails

import (
	"html"

	"github.com/hillview.tv/coreAPI/mailer/courier"
)

// From is the sender of every HillviewTV email.
const (
	FromEmail = "notifications@hillview.tv"
	FromName  = "HillviewTV"
)

// Email is one email's content for the generic template: Title is required; Body is HTML
// (escape anything a user typed); Button is the one primary action.
type Email struct {
	To          string
	Group       string // a Courier unsubscribe group, "" for transactional mail
	Preheader   string
	Title       string
	Subtitle    string
	Body        string
	ButtonText  string
	ButtonURL   string
	NoUnsubLink bool // hide_unsubscribe: not a subscription (e.g. a confirm link)
}

// Build is the /v1/send body for e.
func Build(e Email) courier.Mail {
	data := Brand(map[string]any{"title": e.Title, "body": e.Body})
	for k, v := range map[string]string{"preheader": e.Preheader, "subtitle": e.Subtitle, "action_button_text": e.ButtonText, "action_button_url": e.ButtonURL} {
		if v != "" {
			data[k] = v
		}
	}
	if e.NoUnsubLink {
		data["hide_unsubscribe"] = true
	}
	return courier.Mail{From: FromEmail, FromName: FromName, To: e.To, Template: courier.GenericTemplate, Group: e.Group, Data: data}
}

// NewUploadAlert tells an admin a student uploaded a video, which waits in drafts for their
// approval (transactional, no unsubscribe link). uploader and title are user input: escaped here.
func NewUploadAlert(to, uploader, title, videoUUID string) Email {
	who := html.EscapeString(uploader)
	return Email{
		To:         to,
		Preheader:  uploader + " uploaded a video. It stays in drafts until you approve it.",
		Title:      "New video to review",
		Body:       "<p><b>" + who + "</b> uploaded <b>" + html.EscapeString(title) + "</b> to HillviewTV. It stays in drafts until you approve it.</p>",
		ButtonText: "Review video",
		ButtonURL:  "https://team.hillview.tv/team/dashboard/videos?inspect=" + videoUUID,
		// A staff alert, not a subscription: no unsubscribe link.
		NoUnsubLink: true,
	}
}
