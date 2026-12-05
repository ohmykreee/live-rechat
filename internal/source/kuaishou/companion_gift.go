package kuaishou

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ohmykreee/live-rechat/internal/domain"
)

const companionGiftMaxBytes = 32 << 20

type companionGiftPayload struct {
	Gifts []struct {
		ID        uint64 `json:"id"`
		Name      string `json:"name"`
		UnitPrice int    `json:"unitPrice"`
		Pictures  []struct {
			URL string `json:"url"`
		} `json:"picUrl"`
	} `json:"gifts"`
}

// companionGiftItems reads the gift list cached by the live companion itself.
// The log only names gifts that were actually sent; this file provides the
// complete catalog and unit prices without calling a platform API.
func companionGiftItems() ([]domain.GiftItem, error) {
	appData, err := companionAppData()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(appData, "KwaiLive", "gift", "gift_list.json")
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, errors.New("直播伴侣还没有缓存礼物列表")
		}
		return nil, fmt.Errorf("无法读取直播伴侣礼物列表：%w", err)
	}
	if info.Size() > companionGiftMaxBytes {
		return nil, errors.New("直播伴侣礼物列表过大，已跳过")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("无法读取直播伴侣礼物列表：%w", err)
	}
	var payload companionGiftPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, fmt.Errorf("直播伴侣礼物列表格式异常：%w", err)
	}
	items := make([]domain.GiftItem, 0, len(payload.Gifts))
	for _, gift := range payload.Gifts {
		name := strings.TrimSpace(gift.Name)
		if gift.ID == 0 || name == "" {
			continue
		}
		icon := ""
		if len(gift.Pictures) > 0 {
			icon = strings.ReplaceAll(strings.TrimSpace(gift.Pictures[0].URL), "http://", "https://")
		}
		items = append(items, domain.GiftItem{
			Platform: domain.PlatformKuaishou,
			SourceID: "gift:" + fmt.Sprintf("%d", gift.ID),
			Name:     name,
			Price:    float64(gift.UnitPrice) / 10,
			Currency: "CNY",
			IconURL:  icon,
			Metadata: map[string]any{"gift_id": gift.ID, "unit_price": gift.UnitPrice, "source": "companion"},
		})
	}
	return items, nil
}
