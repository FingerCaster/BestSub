package subconv

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/bestruirui/bestsub/internal/config"
	"github.com/bestruirui/bestsub/internal/core/mihomo"
	"github.com/bestruirui/bestsub/internal/database/op"
	"github.com/bestruirui/bestsub/internal/models/setting"
	"github.com/enfein/mieru/v3/pkg/log"
)

func ConvertData(raw string, target string, configURL string) string {
	subconvURL := resolveSubconvURL(op.GetSettingStr(setting.SUBCONV_URL))
	client := mihomo.Default(op.GetSettingBool(setting.SUBCONV_URL_PROXY))
	if client == nil {
		log.Warnf("failed to create http client")
		return ""
	}
	defer client.Release()

	if target == "" {
		target = "auto"
	}

	tempPath, cleanup, err := writeSubscriptionTempFile(raw)
	if err != nil {
		log.Warnf("failed to write temp subscription file: %v", err)
		return ""
	}
	defer cleanup()

	reqURL, err := url.Parse(subconvURL)
	if err != nil {
		log.Warnf("failed to parse subconverter url: %v", err)
		return ""
	}

	query := reqURL.Query()
	query.Set("target", target)
	query.Set("url", tempPath)
	if configURL != "" {
		query.Set("config", configURL)
	}
	reqURL.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, reqURL.String(), nil)
	if err != nil {
		log.Warnf("failed to create request: %v", err)
		return ""
	}

	resp, err := client.Do(req)
	if err != nil {
		log.Warnf("failed to do request: %v", err)
		return ""
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Warnf("failed to read response body: %v", err)
		return ""
	}
	if resp.StatusCode != http.StatusOK {
		log.Warnf("subconverter returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		return ""
	}

	return string(body)
}

func writeSubscriptionTempFile(raw string) (string, func(), error) {
	dataPath := filepath.Dir(config.Base().Database.Path)
	tempDir := filepath.Join(dataPath, "subconv")
	if err := os.MkdirAll(tempDir, 0o755); err != nil {
		return "", nil, err
	}

	file, err := os.CreateTemp(tempDir, "share-*.yaml")
	if err != nil {
		return "", nil, err
	}
	if _, err := file.WriteString(raw); err != nil {
		file.Close()
		_ = os.Remove(file.Name())
		return "", nil, err
	}
	if err := file.Close(); err != nil {
		_ = os.Remove(file.Name())
		return "", nil, err
	}

	return file.Name(), func() {
		_ = os.Remove(file.Name())
	}, nil
}

func resolveSubconvURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return setting.DefaultSubconvURL
	}
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return setting.DefaultSubconvURL
	}

	path := strings.TrimRight(parsed.Path, "/")
	switch {
	case path == "", path == "/":
		parsed.Path = "/sub"
	case strings.HasSuffix(path, "/sub"):
		parsed.Path = path
	case strings.HasSuffix(path, "/minisubconvert"):
		parsed.Path = strings.TrimSuffix(path, "/minisubconvert") + "/sub"
	default:
		parsed.Path = path + "/sub"
	}

	return parsed.String()
}
