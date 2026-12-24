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
	"new-upload-alert": NewUploadAlert("test@example.com", "Sam Rivera", "Spring Musical 2026", "00000000-0000-0000-0000-000000000000"),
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
		if b, _ := data["body"].(string); strings.Contains(b, "\n") || !strings.HasPrefix(b, "<p>") {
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
