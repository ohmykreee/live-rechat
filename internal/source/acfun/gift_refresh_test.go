package acfun

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestRefreshGiftCatalogReusesActiveSession(t *testing.T) {
	forms := make(chan url.Values, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if err := r.ParseForm(); err != nil {
			http.Error(w, "bad form", http.StatusBadRequest)
			return
		}
		forms <- r.PostForm
		_, _ = io.WriteString(w, `{"result":1,"data":{"giftList":[{"giftId":17,"giftName":"Soda","giftPrice":10,"payWalletType":1,"pngPicList":[{"url":"http://example.test/soda.png"}]}]}}`)
	}))
	defer server.Close()

	oldURL := giftListURL
	giftListURL = server.URL
	t.Cleanup(func() { giftListURL = oldURL })

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	source := New(Config{Method: methodAnonymous, Room: "123"}, logger)
	client := newAPIClient("_did=device", logger)
	client.did = "device"
	session := &giftCatalogSession{
		client:   client,
		authorID: "123",
		cred: credential{
			userID: 17, serviceToken: "token", tokenParam: tokenParamVisitor,
			deviceID: "device", cookie: "_did=device",
		},
		play: playInfo{liveID: "live-9"},
	}
	source.setGiftCatalogSession(session)
	runtime := &fakeRuntime{}
	if err := source.RefreshGiftCatalog(context.Background(), runtime); err != nil {
		t.Fatal(err)
	}
	form := <-forms
	if form.Get("visitorId") != "17" || form.Get("liveId") != "live-9" {
		t.Fatalf("unexpected gift list form: %v", form)
	}
	info, ok := source.gifts.get(17)
	if !ok || info.Name != "Soda" || info.Price != 1 || info.IconURL != "https://example.test/soda.png" {
		t.Fatalf("unexpected in-memory gift: %+v", info)
	}
	if runtime.saves != 1 || len(runtime.gifts) != 1 || runtime.gifts[0].Name != "Soda" {
		t.Fatalf("unexpected saved catalog: %+v", runtime.gifts)
	}
	if source.currentGiftCatalogSession() != session {
		t.Fatal("manual refresh replaced the active room session")
	}
}

func TestRefreshGiftCatalogKeepsCatalogOnFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"result":0,"error_msg":"busy"}`)
	}))
	defer server.Close()

	oldURL := giftListURL
	giftListURL = server.URL
	t.Cleanup(func() { giftListURL = oldURL })

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	source := New(Config{Method: methodAnonymous}, logger)
	source.gifts.set(map[int64]giftInfo{17: {ID: 17, Name: "Soda", Price: 1}})
	source.setGiftCatalogSession(&giftCatalogSession{
		client: newAPIClient("", logger), authorID: "123",
		cred: credential{userID: 17, serviceToken: "token", tokenParam: tokenParamVisitor},
		play: playInfo{liveID: "live-9"},
	})
	runtime := &fakeRuntime{}
	if err := source.RefreshGiftCatalog(context.Background(), runtime); err == nil {
		t.Fatal("expected the gift list request to fail")
	}
	if info, ok := source.gifts.get(17); !ok || info.Name != "Soda" {
		t.Fatalf("failed refresh changed the in-memory catalog: %+v", info)
	}
	if runtime.saves != 0 {
		t.Fatal("failed refresh saved a catalog")
	}
}
