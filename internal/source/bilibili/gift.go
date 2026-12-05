package bilibili

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ohmykreee/live-rechat/internal/domain"
	"github.com/ohmykreee/live-rechat/internal/source"
)

type giftCatalogResponse struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    struct {
		GiftConfig struct {
			BaseConfig struct {
				List []struct {
					ID       int64   `json:"id"`
					Name     string  `json:"name"`
					Price    float64 `json:"price"`
					CoinType string  `json:"coin_type"`
					ImgBasic string  `json:"img_basic"`
				} `json:"list"`
			} `json:"base_config"`
		} `json:"gift_config"`
	} `json:"data"`
}

// loadGiftCatalog fetches the room gift panel once when the startup check asks
// for it. A failed fetch must not block the live connection.
func (s *Source) loadGiftCatalog(ctx context.Context, client *http.Client, roomID int64, rt source.Runtime) {
	if !rt.NeedsGiftCatalog(domain.PlatformBilibili) {
		return
	}
	items, err := s.fetchGiftCatalog(ctx, client, roomID)
	if err != nil {
		s.logger.Warn("bilibili gift catalog fetch failed", "error", err)
		return
	}
	if len(items) == 0 {
		s.logger.Warn("bilibili gift catalog empty")
		return
	}
	if err := rt.SaveGiftCatalog(domain.PlatformBilibili, items); err != nil {
		s.logger.Warn("bilibili gift catalog save failed", "error", err)
		return
	}
	s.logger.Info("bilibili gift catalog updated", "count", len(items))
}

func (s *Source) fetchGiftCatalog(ctx context.Context, client *http.Client, roomID int64) ([]domain.GiftItem, error) {
	endpoint, err := url.Parse("https://api.live.bilibili.com/xlive/web-room/v1/giftPanel/roomGiftList")
	if err != nil {
		return nil, err
	}
	query := endpoint.Query()
	query.Set("platform", "pc")
	query.Set("room_id", strconv.FormatInt(roomID, 10))
	endpoint.RawQuery = query.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.String(), nil)
	if err != nil {
		return nil, err
	}
	headers := s.httpHeaders()
	headers.Set("Referer", fmt.Sprintf("https://live.bilibili.com/%d", roomID))
	for key, values := range headers {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("gift catalog returned status %d", response.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(response.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	return parseGiftCatalog(raw)
}

func parseGiftCatalog(raw []byte) ([]domain.GiftItem, error) {
	var payload giftCatalogResponse
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, err
	}
	if payload.Code != 0 {
		message := strings.TrimSpace(payload.Message)
		if message == "" {
			message = fmt.Sprintf("error code %d", payload.Code)
		}
		return nil, fmt.Errorf("%s", message)
	}
	out := make([]domain.GiftItem, 0, len(payload.Data.GiftConfig.BaseConfig.List))
	for _, entry := range payload.Data.GiftConfig.BaseConfig.List {
		name := strings.TrimSpace(entry.Name)
		if entry.ID <= 0 || name == "" {
			continue
		}
		price := entry.Price
		if entry.CoinType != "gold" {
			price = 0
		} else {
			price /= 1000
		}
		out = append(out, domain.GiftItem{
			Platform: domain.PlatformBilibili,
			SourceID: "gift:" + strconv.FormatInt(entry.ID, 10),
			Name:     name,
			Price:    price,
			Currency: "CNY",
			IconURL:  entry.ImgBasic,
			Metadata: map[string]any{"gift_id": entry.ID, "coin_type": entry.CoinType},
		})
	}
	return out, nil
}
