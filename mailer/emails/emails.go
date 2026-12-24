// Package emails builds every HillviewTV email for Courier's org template `generic`: the
// content (title, body HTML, one button), the brand (Brand) and the /v1/send body (Build).
// It reads no environment, so its tests write the variants the test sends use.
package emails

import (
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"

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
	return courier.Mail{From: FromEmail, FromName: FromName, To: []string{e.To}, Template: courier.GenericTemplate, Group: e.Group, Data: data}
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

// ImageWidth is the generic template's content width: images are shown at
// this width and requested at twice it for sharp screens.
const ImageWidth = 518

// Upload is a public video or playlist announced to newsletter subscribers:
// Title, Description (plain text, user input), Image (a Mux thumbnail or any
// image URL) and URL (the public page).
type Upload struct {
	Title, Description, Image, URL string
}

// NewsletterUpload announces u to the newsletter group (bulk: the unsubscribe
// footer stays): the title, one line of the description, the image linked to
// the page, one Watch button. To is set per send.
func NewsletterUpload(u Upload, preheader string) Email {
	img, h := imageAt2x(u.Image)
	height := ""
	if h > 0 {
		height = fmt.Sprintf(` height="%d"`, h)
	}
	body := `<p style="margin:0;"><a href="` + html.EscapeString(u.URL) + `"><img src="` + html.EscapeString(img) + `" width="` + strconv.Itoa(ImageWidth) + `"` + height +
		` alt="` + html.EscapeString(u.Title) + `" style="display:block;width:100%;max-width:` + strconv.Itoa(ImageWidth) + `px;height:auto;border:0;border-radius:8px;"></a></p>`
	if line := FirstLine(u.Description, 160); line != "" {
		body += `<p style="margin:16px 0 0;">` + html.EscapeString(line) + `</p>`
	}
	return Email{
		Group:      courier.NewsletterGroup,
		Preheader:  preheader,
		Title:      u.Title,
		Body:       body,
		ButtonText: "Watch",
		ButtonURL:  u.URL,
	}
}

// imageAt2x asks Mux for the thumbnail at twice ImageWidth (16:9), and
// answers its display height; other images are used as they are (height 0:
// the client keeps the aspect ratio).
func imageAt2x(src string) (string, int) {
	u, err := url.Parse(src)
	if err != nil || u.Host != "image.mux.com" {
		return src, 0
	}
	q := u.Query()
	q.Set("width", strconv.Itoa(2*ImageWidth))
	q.Set("height", strconv.Itoa(2*ImageWidth*9/16))
	u.RawQuery = q.Encode()
	return u.String(), ImageWidth * 9 / 16
}

// FirstLine is the first line of s, trimmed, cut at a word before max
// characters (with an ellipsis).
func FirstLine(s string, max int) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, "\r\n"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	cut := string(r[:max])
	if i := strings.LastIndex(cut, " "); i > max/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,.;:-") + "…"
}
