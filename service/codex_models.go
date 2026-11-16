package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
	"wechat-robot-admin-backend/vars"
)

const (
	defaultSub2APIModelsURL = "https://sub2api.dagongren.tech/v1/models"
	defaultCodexChatModel   = "grok-latest"
)

// CodexChatModel is a chat-model option for the admin panel dropdown.
type CodexChatModel struct {
	ID string `json:"id"`
}

type CodexChatModelList struct {
	Models       []CodexChatModel `json:"models"`
	DefaultModel string           `json:"default_model"`
}

func isMediaModelID(id string) bool {
	n := strings.ToLower(strings.TrimSpace(id))
	if n == "" {
		return true
	}
	if strings.Contains(n, "imagine") || strings.Contains(n, "image-quality") || strings.Contains(n, "image-generation") || strings.Contains(n, "image-gen") {
		return true
	}
	if strings.Contains(n, "-video") || strings.HasPrefix(n, "video-") || strings.HasSuffix(n, "-image") {
		return true
	}
	return false
}

func filterChatModelIDs(ids []string) []CodexChatModel {
	out := make([]CodexChatModel, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] || isMediaModelID(id) {
			continue
		}
		seen[id] = true
		out = append(out, CodexChatModel{ID: id})
	}
	return out
}

func extractModelIDs(body []byte) []string {
	var parsed struct {
		IDs    []string `json:"ids"`
		Models []struct {
			ID string `json:"id"`
		} `json:"models"`
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		var arr []struct {
			ID string `json:"id"`
		}
		if err2 := json.Unmarshal(body, &arr); err2 != nil {
			return nil
		}
		ids := make([]string, 0, len(arr))
		for _, m := range arr {
			ids = append(ids, m.ID)
		}
		return ids
	}
	ids := append([]string{}, parsed.IDs...)
	for _, m := range parsed.Models {
		ids = append(ids, m.ID)
	}
	for _, m := range parsed.Data {
		ids = append(ids, m.ID)
	}
	return ids
}

func getJSON(ctx context.Context, url string, header http.Header) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("invalid catalog url")
	}
	for k, vs := range header {
		for _, v := range vs {
			req.Header.Add(k, v)
		}
	}
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("catalog request failed")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("catalog read failed")
	}
	return body, resp.StatusCode, nil
}

// modelsURLFromBase turns a panel API base URL into a /models endpoint.
// Only http and https are allowed. The URL is never logged together with a key.
func modelsURLFromBase(base string) (string, error) {
	raw := strings.TrimSpace(base)
	if raw == "" {
		return "", fmt.Errorf("API 地址不能为空")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("API 地址无效")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("API 地址必须是 http 或 https")
	}
	u.RawQuery = ""
	u.Fragment = ""
	path := strings.TrimRight(u.Path, "/")
	if !strings.HasSuffix(path, "/models") {
		path += "/models"
	}
	u.Path = path
	return u.String(), nil
}

func fetchPanelCatalog(ctx context.Context, baseURL, apiKey string) (CodexChatModelList, error) {
	result := CodexChatModelList{DefaultModel: defaultCodexChatModel, Models: []CodexChatModel{}}
	modelsURL, err := modelsURLFromBase(baseURL)
	if err != nil {
		return result, err
	}
	header := make(http.Header)
	header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	body, status, err := getJSON(ctx, modelsURL, header)
	if err != nil {
		return result, err
	}
	if status < 200 || status >= 300 {
		return result, fmt.Errorf("从 API 地址拉取模型失败（状态 %d）", status)
	}
	result.Models = filterChatModelIDs(extractModelIDs(body))
	if len(result.Models) == 0 {
		return result, fmt.Errorf("该 API 地址没有返回可用的聊天模型")
	}
	return result, nil
}

// ListCodexChatModels returns live text/code models for the Codex CLI
// dropdown. When the panel supplies an API base URL and key, those
// credentials are used so the list matches the account being edited.
// Otherwise it falls back to the host bridge catalog. The key is never
// written into the result or error strings.
func ListCodexChatModels(ctx context.Context, baseURL, apiKey string) (CodexChatModelList, error) {
	result := CodexChatModelList{DefaultModel: defaultCodexChatModel, Models: []CodexChatModel{}}

	if strings.TrimSpace(baseURL) != "" && strings.TrimSpace(apiKey) != "" {
		return fetchPanelCatalog(ctx, baseURL, apiKey)
	}

	bridge := strings.TrimSpace(vars.CodexBridgeURL)
	if bridge == "" {
		bridge = strings.TrimSpace(os.Getenv("CODEX_BRIDGE_URL"))
	}
	if bridge == "" {
		bridge = "http://127.0.0.1:18100"
	}
	body, status, err := getJSON(ctx, strings.TrimRight(bridge, "/")+"/v1/codex/models", nil)
	if err == nil && status >= 200 && status < 300 {
		result.Models = filterChatModelIDs(extractModelIDs(body))
		if len(result.Models) > 0 {
			return result, nil
		}
	}

	key := strings.TrimSpace(os.Getenv("SUB2API_API_KEY"))
	if key == "" {
		if err != nil {
			return result, fmt.Errorf("codex model catalog unavailable (bridge unreachable and no local catalog key)")
		}
		return result, fmt.Errorf("codex model catalog unavailable (status %d)", status)
	}
	catalogURL := strings.TrimSpace(os.Getenv("SUB2API_MODELS_URL"))
	if catalogURL == "" {
		catalogURL = defaultSub2APIModelsURL
	}
	header := make(http.Header)
	header.Set("Authorization", "Bearer "+key)
	body, status, err = getJSON(ctx, catalogURL, header)
	if err != nil {
		return result, err
	}
	if status < 200 || status >= 300 {
		return result, fmt.Errorf("codex model catalog unexpected status %d", status)
	}
	result.Models = filterChatModelIDs(extractModelIDs(body))
	return result, nil
}
