package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/ohmykreee/live-rechat/internal/app"
	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/store"
)

type undoEnvelope struct {
	OK       bool           `json:"ok"`
	Mapping  domain.Mapping `json:"mapping"`
	Updated  int            `json:"updated"`
	Deleted  int            `json:"deleted"`
	Created  int            `json:"created"`
	Restored int            `json:"restored"`
	Undo     *app.UndoToken `json:"undo"`
}

func seedServerMapping(t *testing.T, application *app.App, key string) domain.Mapping {
	t.Helper()
	mapping, _, err := application.Repo().EnsureMapping(context.Background(), store.MappingInput{
		Platform: domain.PlatformBilibili, Kind: domain.KindGift, SourceKey: key, Descriptor: "礼物",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return mapping
}

func postUndo(t *testing.T, baseURL, token string) (int, map[string]any) {
	t.Helper()
	raw, _ := json.Marshal(map[string]string{"token": token})
	response, err := http.Post(baseURL+"/api/undo", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, _ := io.ReadAll(response.Body)
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("undo response is not json: %s", body)
	}
	return response.StatusCode, payload
}

func undoErrorCode(payload map[string]any) string {
	value, _ := payload["error"].(map[string]any)
	code, _ := value["code"].(string)
	return code
}

func TestUndoUpdateEndpoint(t *testing.T) {
	ts, application := newTestServer(t)
	ctx := context.Background()
	original := seedServerMapping(t, application, "api-undo-update")

	var first undoEnvelope
	doJSON(t, http.MethodPatch, ts.URL+"/api/mappings/"+original.ID, map[string]any{
		"name":          "第一次",
		"color":         original.Color,
		"text_template": original.TextTemplate,
	}, &first)
	if !first.OK || first.Mapping.Name != "第一次" || first.Undo == nil || first.Undo.Token == "" {
		t.Fatalf("unexpected update response: %+v", first)
	}
	status, payload := postUndo(t, ts.URL, first.Undo.Token)
	if status != http.StatusOK || payload["restored"] != float64(1) {
		t.Fatalf("unexpected undo response: %d %+v", status, payload)
	}
	got, err := application.Repo().GetByID(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != original.Name {
		t.Fatalf("undo did not restore the original name: %q", got.Name)
	}
	status, payload = postUndo(t, ts.URL, first.Undo.Token)
	if status != http.StatusGone || undoErrorCode(payload) != "undo_unavailable" {
		t.Fatalf("second undo should be unavailable: %d %+v", status, payload)
	}
}

func TestUndoLatestWriteWinsAcrossUsers(t *testing.T) {
	ts, application := newTestServer(t)
	ctx := context.Background()
	original := seedServerMapping(t, application, "api-undo-latest")

	var first undoEnvelope
	doJSON(t, http.MethodPatch, ts.URL+"/api/mappings/"+original.ID, map[string]any{
		"name":          "第一个人的修改",
		"color":         original.Color,
		"text_template": original.TextTemplate,
	}, &first)
	var second undoEnvelope
	doJSON(t, http.MethodPatch, ts.URL+"/api/mappings/"+original.ID, map[string]any{
		"name":          "第二个人的修改",
		"color":         original.Color,
		"text_template": original.TextTemplate,
	}, &second)
	if first.Undo == nil || second.Undo == nil {
		t.Fatal("both writes should return an undo token")
	}
	status, payload := postUndo(t, ts.URL, first.Undo.Token)
	if status != http.StatusConflict || undoErrorCode(payload) != "undo_superseded" {
		t.Fatalf("the first user's token must be rejected: %d %+v", status, payload)
	}
	got, err := application.Repo().GetByID(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "第二个人的修改" {
		t.Fatalf("stale undo changed the row: %q", got.Name)
	}
	status, payload = postUndo(t, ts.URL, second.Undo.Token)
	if status != http.StatusOK {
		t.Fatalf("the second user's token should undo its own write: %d %+v", status, payload)
	}
	got, err = application.Repo().GetByID(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "第一个人的修改" {
		t.Fatalf("the newest undo restored the wrong state: %q", got.Name)
	}
}

func TestUndoDeleteEndpointAndConflict(t *testing.T) {
	ts, application := newTestServer(t)
	ctx := context.Background()
	original := seedServerMapping(t, application, "api-undo-delete")

	var deleted undoEnvelope
	doJSON(t, http.MethodDelete, ts.URL+"/api/mappings/"+original.ID, nil, &deleted)
	if deleted.Undo == nil {
		t.Fatal("delete should return an undo token")
	}
	if _, err := application.Repo().GetByID(ctx, original.ID); !store.IsNotFound(err) {
		t.Fatalf("deleted mapping should be missing, got %v", err)
	}
	// A live event recreates the style before the user clicks undo. The undo
	// must refuse to overwrite that newer row.
	recreated := seedServerMapping(t, application, "api-undo-delete")
	if recreated.ID != original.ID {
		t.Fatalf("expected the same deterministic id, got %s", recreated.ID)
	}
	status, payload := postUndo(t, ts.URL, deleted.Undo.Token)
	if status != http.StatusConflict || undoErrorCode(payload) != "undo_conflict" {
		t.Fatalf("expected a conflict, got %d %+v", status, payload)
	}
	got, err := application.Repo().GetByID(ctx, original.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != recreated.Name {
		t.Fatalf("conflicting undo overwrote the recreated style: %+v", got)
	}
}

func TestUndoBatchAndImport(t *testing.T) {
	ts, application := newTestServer(t)
	ctx := context.Background()
	first := seedServerMapping(t, application, "api-undo-batch-a")
	second := seedServerMapping(t, application, "api-undo-batch-b")

	name := "批量名称"
	var batch undoEnvelope
	doJSON(t, http.MethodPatch, ts.URL+"/api/mappings", map[string]any{
		"ids":  []string{first.ID, second.ID},
		"name": name,
	}, &batch)
	if batch.Updated != 2 || batch.Undo == nil {
		t.Fatalf("unexpected batch response: %+v", batch)
	}
	if status, payload := postUndo(t, ts.URL, batch.Undo.Token); status != http.StatusOK {
		t.Fatalf("batch undo failed: %d %+v", status, payload)
	}
	got, err := application.Repo().GetByID(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != first.Name {
		t.Fatalf("batch undo restored %q", got.Name)
	}

	var imported undoEnvelope
	doJSON(t, http.MethodPost, ts.URL+"/api/mappings/import", map[string]any{
		"mappings": []map[string]any{
			{
				"id": first.ID, "platform": first.Platform, "kind": first.Kind, "source_key": first.SourceKey,
				"name": "导入名称", "color": "#123456", "text_template": "导入模板",
			},
			{
				"id": "map_api_undo_new", "platform": domain.PlatformBilibili, "kind": domain.KindGift, "source_key": "api-undo-import-new",
				"name": "新增样式", "color": "#654321", "text_template": "新增模板",
			},
		},
	}, &imported)
	if imported.Created != 1 || imported.Updated != 1 || imported.Undo == nil {
		t.Fatalf("unexpected import response: %+v", imported)
	}
	if status, payload := postUndo(t, ts.URL, imported.Undo.Token); status != http.StatusOK {
		t.Fatalf("import undo failed: %d %+v", status, payload)
	}
	got, err = application.Repo().GetByID(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != first.Name {
		t.Fatalf("import undo did not restore the updated style: %q", got.Name)
	}
	if _, err := application.Repo().GetByID(ctx, "map_api_undo_new"); !store.IsNotFound(err) {
		t.Fatalf("import undo should remove the created style, got %v", err)
	}
}

func TestUndoRejectsMissingToken(t *testing.T) {
	ts, _ := newTestServer(t)
	status, payload := postUndo(t, ts.URL, " ")
	if status != http.StatusBadRequest || undoErrorCode(payload) != "missing_token" {
		t.Fatalf("unexpected missing-token response: %d %+v", status, payload)
	}
}

func TestUndoRejectsUnknownToken(t *testing.T) {
	ts, _ := newTestServer(t)
	status, payload := postUndo(t, ts.URL, strings.Repeat("a", 32))
	if status != http.StatusGone || undoErrorCode(payload) != "undo_unavailable" {
		t.Fatalf("unexpected unknown-token response: %d %+v", status, payload)
	}
}
