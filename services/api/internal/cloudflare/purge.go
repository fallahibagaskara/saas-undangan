// Package cloudflare membungkus Cloudflare Purge API untuk invalidasi
// cache edge undangan (PRD-v2 §5.6, Lampiran A Rizky).
//
// Aturan: setiap publish/unpublish/suspend/hapus/ganti slug memicu purge
// URL eksplisit. Bila token/zone tidak dikonfigurasi (dev), Purge menjadi
// no-op yang dicatat ke log — publish tetap jalan karena snapshot di storage
// adalah sumber kebenaran dan Cache-Control publik dibatasi max-age=300.
// Di production, token & zone wajib diisi (diperiksa saat start server).
package cloudflare

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"
)

// Purger mem-purge URL lewat Cloudflare API v4.
type Purger struct {
	APIToken string
	ZoneID   string
	Logger   *slog.Logger
	client   *http.Client
}

func NewPurger(apiToken, zoneID string, logger *slog.Logger) *Purger {
	if logger == nil {
		logger = slog.Default()
	}
	return &Purger{
		APIToken: apiToken, ZoneID: zoneID, Logger: logger,
		client: &http.Client{Timeout: 15 * time.Second},
	}
}

// Configured melaporkan apakah purge benar-benar akan memanggil API.
func (p *Purger) Configured() bool {
	return p != nil && p.APIToken != "" && p.ZoneID != ""
}

// Purge mem-purge daftar URL. Kosong = tidak ada yang dilakukan.
// Bila tidak dikonfigurasi, dicatat sebagai peringatan (bukan error) agar
// dev tidak terblokir; pemanggil tetap mencatat ke audit.
func (p *Purger) Purge(ctx context.Context, urls []string) error {
	if len(urls) == 0 {
		return nil
	}
	if !p.Configured() {
		p.Logger.WarnContext(ctx, "purge cloudflare dilewati (CF_API_TOKEN/CF_ZONE_ID kosong)", slog.Any("urls", urls))
		return nil
	}
	body, _ := json.Marshal(map[string]any{"files": urls})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://api.cloudflare.com/client/v4/zones/"+p.ZoneID+"/purge_cache",
		bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.APIToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("purge cloudflare: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("purge cloudflare: status %d: %s", resp.StatusCode, string(respBody))
	}
	var parsed struct {
		Success bool `json:"success"`
	}
	if err := json.Unmarshal(respBody, &parsed); err == nil && !parsed.Success {
		return fmt.Errorf("purge cloudflare ditolak: %s", string(respBody))
	}
	p.Logger.InfoContext(ctx, "purge cloudflare berhasil", slog.Any("urls", urls))
	return nil
}
