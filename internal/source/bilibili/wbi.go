package bilibili

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Bilibili's public web API signs a subset of read requests with WBI. The
// signing material is public and rotates regularly.
var wbiMixTab = [64]int{
	46, 47, 18, 2, 53, 8, 23, 32, 15, 50, 10, 31, 58, 3, 45, 35,
	27, 43, 5, 49, 33, 9, 42, 19, 29, 28, 14, 39, 12, 38, 41, 13,
	37, 48, 7, 16, 24, 55, 40, 61, 26, 17, 0, 1, 60, 51, 30, 4,
	22, 25, 54, 21, 56, 59, 6, 63, 57, 62, 11, 36, 20, 34, 44, 52,
}

type wbiKeys struct {
	ImgKey string
	SubKey string
}

func fetchWBIKeys(ctx context.Context, client *http.Client, headers http.Header) (wbiKeys, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.bilibili.com/x/web-interface/nav", nil)
	if err != nil {
		return wbiKeys{}, err
	}
	copyHeaders(request.Header, headers)
	response, err := client.Do(request)
	if err != nil {
		return wbiKeys{}, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return wbiKeys{}, err
	}
	var payload struct {
		Data struct {
			WBIImg struct {
				ImgURL string `json:"img_url"`
				SubURL string `json:"sub_url"`
			} `json:"wbi_img"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return wbiKeys{}, err
	}
	img := fileKey(payload.Data.WBIImg.ImgURL)
	sub := fileKey(payload.Data.WBIImg.SubURL)
	if img == "" || sub == "" {
		return wbiKeys{}, errors.New("missing WBI keys")
	}
	return wbiKeys{ImgKey: img, SubKey: sub}, nil
}

func fileKey(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	name := parsed.Path
	if index := strings.LastIndex(name, "/"); index >= 0 {
		name = name[index+1:]
	}
	if index := strings.Index(name, "."); index >= 0 {
		name = name[:index]
	}
	return name
}

func (keys wbiKeys) sign(values url.Values) url.Values {
	values.Set("wts", strconv.FormatInt(time.Now().Unix(), 10))
	// url.Values.Encode sorts keys lexicographically as required.
	query := values.Encode()
	mixin := make([]byte, 0, 32)
	raw := keys.ImgKey + keys.SubKey
	for _, index := range wbiMixTab {
		if index < len(raw) {
			mixin = append(mixin, raw[index])
		}
	}
	sum := md5.Sum([]byte(query + string(mixin[:min(32, len(mixin))])))
	values.Set("w_rid", hex.EncodeToString(sum[:]))
	return values
}

func signedDanmuInfoURL(roomID int64, keys wbiKeys) string {
	values := url.Values{}
	values.Set("id", strconv.FormatInt(roomID, 10))
	values.Set("type", "0")
	values = keys.sign(values)
	return fmt.Sprintf("https://api.live.bilibili.com/xlive/web-room/v1/index/getDanmuInfo?%s", values.Encode())
}

func copyHeaders(target, source http.Header) {
	for key, values := range source {
		for _, value := range values {
			target.Add(key, value)
		}
	}
}

type buvidCredential struct {
	Buvid3 string
	Buvid4 string
}

func fetchBuvidCredential(ctx context.Context, client *http.Client, headers http.Header) buvidCredential {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.bilibili.com/x/frontend/finger/spi", nil)
	if err != nil {
		return buvidCredential{}
	}
	copyHeaders(request.Header, headers)
	response, err := client.Do(request)
	if err != nil {
		return buvidCredential{}
	}
	defer response.Body.Close()
	var body struct {
		Data struct {
			B3 string `json:"b_3"`
			B4 string `json:"b_4"`
		} `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&body) != nil {
		return buvidCredential{}
	}
	return buvidCredential{Buvid3: body.Data.B3, Buvid4: body.Data.B4}
}

func withCookie(cookie string, additions map[string]string) string {
	parts := []string{}
	seen := map[string]bool{}
	for _, part := range strings.Split(cookie, ";") {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		name := trimmed
		if index := strings.Index(trimmed, "="); index >= 0 {
			name = trimmed[:index]
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		parts = append(parts, trimmed)
	}
	names := make([]string, 0, len(additions))
	for name := range additions {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if seen[name] || additions[name] == "" {
			continue
		}
		parts = append(parts, name+"="+additions[name])
	}
	return strings.Join(parts, "; ")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
