package emails

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hillview.tv/coreAPI/mailer/courier"
)

// variants are every email this service sends, with sample values.
var variants = map[string]Email{
	"newsletter-upload": withTo(NewsletterUpload(sampleUpload, "A new video is up on HillviewTV."), "test@example.com"),
	"new-upload-alert":  NewUploadAlert("test@example.com", "Sam Rivera", "Spring Musical 2026", "00000000-0000-0000-0000-000000000000"),
}

// TestVariants sends each email through courier.Send to a fake Courier and checks the
// request. With HV_VARIANTS_DIR set it writes each captured body there as tv-<name>.json
// (plus name and app), for test sends.
func TestVariants(t *testing.T) {
	var got []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	dir := os.Getenv("HV_VARIANTS_DIR")
	for name, e := range variants {
		if _, err := courier.Send(srv.URL, "k", Build(e)); err != nil {
			t.Fatal(err)
		}
		var body map[string]any
		if err := json.Unmarshal(got, &body); err != nil {
			t.Fatal(err)
		}
		data, _ := body["data"].(map[string]any)
		if body["template"] != "generic" || body["from"] != "notifications@hillview.tv" || data["title"] == "" || data["logo_url"] == nil || data["dark_brand_color"] == nil {
			t.Errorf("%s: %s", name, got)
		}
		if b, _ := data["body"].(string); strings.Contains(b, "\n") || !strings.HasPrefix(b, "<p") {
			t.Errorf("%s: body must be HTML paragraphs: %q", name, b)
		}
		if data["action_button_url"] == nil || data["preheader"] == nil {
			t.Errorf("%s: wants one button and a preheader", name)
		}
		if dir == "" {
			continue
		}
		body["name"], body["app"] = name, "hillview"
		out, _ := json.MarshalIndent(body, "", "  ")
		if err := os.WriteFile(filepath.Join(dir, "tv-"+name+".json"), append(out, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	alert := Build(NewUploadAlert("a@b.c", "Sam <Student>", "Spring Musical & Finale", "u"))
	if alert.Group != "" || alert.Data["hide_unsubscribe"] != true || !strings.Contains(alert.Data["body"].(string), "Sam &lt;Student&gt;") || !strings.Contains(alert.Data["body"].(string), "Spring Musical &amp; Finale") {
		t.Errorf("the alert is transactional with escaped input: %+v", alert)
	}
}

func TestBrandLetsDataWin(t *testing.T) {
	d := Brand(map[string]any{"company_name": "X"})
	if d["company_name"] != "X" || d["logo_alt"] != "HillviewTV" {
		t.Errorf("%v", d)
	}
}

// sampleUpload is a real public video (hillview.tv, Dec 2026).
var sampleUpload = Upload{
	Title:       "Song's Dream - Midsummer's Night Dream- November 5, 2026",
	Description: "Join us for Hillview Drama's Love Song and adaptation of Midsummer's Night Dream by William Hairston.",
	Image:       "https://image.mux.com/mEHDvqBI8qlyBLxSnCaUyUrLUofdsE00QegOm4z7zeUo/thumbnail.jpg?time=3367.715069&width=1280&height=720",
	URL:         "https://hillview.tv/watch?v=c8df7edb-e77f-11f1-a931-00155d0a1f01",
}

func withTo(e Email, to string) Email { e.To = to; return e }

func TestNewsletterUpload(t *testing.T) {
	u := sampleUpload
	u.Title = `Tom & "Jerry" <live>`
	u.Description = "  First line here.\nSecond line."
	m := Build(NewsletterUpload(u, "pre"))
	body := m.Data["body"].(string)
	for _, want := range []string{
		`src="https://image.mux.com/mEHDvqBI8qlyBLxSnCaUyUrLUofdsE00QegOm4z7zeUo/thumbnail.jpg?height=582&amp;time=3367.715069&amp;width=1036"`,
		`width="518" height="291"`,
		`alt="Tom &amp; &#34;Jerry&#34; &lt;live&gt;"`,
		`<a href="https://hillview.tv/watch?v=c8df7edb-e77f-11f1-a931-00155d0a1f01">`,
		`<p style="margin:16px 0 0;">First line here.</p>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %s:\n%s", want, body)
		}
	}
	if strings.Contains(body, "Second line") || m.Group != "newsletter" || m.Data["hide_unsubscribe"] != nil || m.Data["action_button_text"] != "Watch" || m.Data["title"] != u.Title {
		t.Errorf("mail = %+v", m)
	}
	if got := Build(NewsletterUpload(Upload{Title: "x", Image: "https://cdn.example.com/a.png", URL: "u"}, "p")).Data["body"].(string); !strings.Contains(got, `src="https://cdn.example.com/a.png" width="518" alt`) || strings.Contains(got, "<p style=\"margin:16px") {
		t.Errorf("non-Mux image, no description: %s", got)
	}
}

func TestFirstLine(t *testing.T) {
	long := strings.Repeat("word ", 50)
	if got := FirstLine(long, 40); len([]rune(got)) > 41 || !strings.HasSuffix(got, "…") || strings.Contains(got, " …") {
		t.Errorf("%q", got)
	}
	if FirstLine(" a\r\nb", 10) != "a" {
		t.Error("first line")
	}
}
