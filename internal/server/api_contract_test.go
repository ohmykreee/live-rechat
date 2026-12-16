package server

import (
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

func TestRestartSourceAcceptsEveryDocumentedPlatform(t *testing.T) {
	ts, _ := newTestServer(t)
	for _, id := range []string{"bilibili", "kuaishou", "acfun", "youtube", "twitch", "demo"} {
		t.Run(id, func(t *testing.T) {
			request, err := http.NewRequest(http.MethodPost, ts.URL+"/api/sources/"+id+"/restart", nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			body, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusOK {
				t.Fatalf("restart %s: status=%d body=%s", id, response.StatusCode, body)
			}
			var status struct {
				ID string `json:"id"`
			}
			if err := json.Unmarshal(body, &status); err != nil {
				t.Fatalf("decode restart status: %v; body=%s", err, body)
			}
			if status.ID != id {
				t.Fatalf("restart response id = %q, want %q", status.ID, id)
			}
		})
	}
}

func TestMappingListLimitOutsideRangeFallsBackToDefault(t *testing.T) {
	ts, _ := newTestServer(t)
	var page struct {
		Limit int              `json:"limit"`
		Items []domain.Mapping `json:"items"`
		Total int              `json:"total"`
	}
	getJSON(t, ts.URL+"/api/mappings?limit=501", &page)
	if page.Limit != 100 {
		t.Fatalf("out-of-range limit was reported as %d, want the default 100", page.Limit)
	}
	if len(page.Items) > 100 {
		t.Fatalf("out-of-range limit returned %d items", len(page.Items))
	}
}
