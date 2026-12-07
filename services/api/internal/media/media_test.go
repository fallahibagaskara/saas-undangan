package media

import "testing"

func TestSniffContentType(t *testing.T) {
	pad := func(b []byte) []byte {
		for len(b) < 16 {
			b = append(b, 0)
		}
		return b
	}
	cases := []struct {
		name string
		head []byte
		want string
	}{
		{"png", pad([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}), "image/png"},
		{"jpeg", pad([]byte{0xFF, 0xD8, 0xFF, 0xE0}), "image/jpeg"},
		{"gif", pad([]byte("GIF89a")), "image/gif"},
		{"webp", pad([]byte("RIFF\x00\x00\x00\x00WEBP")), "image/webp"},
		{"webm", pad([]byte{0x1A, 0x45, 0xDF, 0xA3}), "video/webm"},
		{"mp4", pad([]byte("\x00\x00\x00\x18ftypisom")), "video/mp4"},
		{"mov", pad([]byte("\x00\x00\x00\x14ftypqt  ")), "video/quicktime"},
		{"mp3-id3", pad([]byte("ID3\x03\x00")), "audio/mpeg"},
		{"svg-ditolak", pad([]byte("<svg xmlns=")), ""},
		{"acak", pad([]byte("bukan-media-sama-sekali")), ""},
		{"pendek", []byte{0x89, 'P'}, ""},
	}
	for _, c := range cases {
		if got := SniffContentType(c.head); got != c.want {
			t.Errorf("%s: SniffContentType = %q, harap %q", c.name, got, c.want)
		}
	}
}

func TestParseLimits(t *testing.T) {
	// Kunci kanonik video_assets (migrasi 00007).
	lim := ParseLimits([]byte(`{"gallery_assets":50,"video_assets":0,"invitations":1,"active_months":12,"dual_language":false,"live_stream_embed":false,"wa_blast_quota":25}`))
	if lim.GalleryAssets == nil || *lim.GalleryAssets != 50 {
		t.Errorf("gallery_assets: %v", lim.GalleryAssets)
	}
	if lim.VideoAssets == nil || *lim.VideoAssets != 0 {
		t.Errorf("video_assets T1 harus 0: %v", lim.VideoAssets)
	}
	if lim.Invitations == nil || *lim.Invitations != 1 {
		t.Errorf("invitations: %v", lim.Invitations)
	}
	if lim.ActiveMonths == nil || *lim.ActiveMonths != 12 {
		t.Errorf("active_months: %v", lim.ActiveMonths)
	}
	if lim.DualLanguage {
		t.Error("dual_language T1 harus false")
	}
	// Fallback kunci lama gallery_videos.
	lim = ParseLimits([]byte(`{"gallery_videos":3}`))
	if lim.VideoAssets == nil || *lim.VideoAssets != 3 {
		t.Errorf("fallback gallery_videos: %v", lim.VideoAssets)
	}
	// Tanpa batas galeri (null) + selamanya (active_months null).
	lim = ParseLimits([]byte(`{"gallery_assets":null,"video_assets":3,"active_months":null,"dual_language":true,"live_stream_embed":true}`))
	if lim.GalleryAssets != nil {
		t.Errorf("gallery_assets null harus nil (tanpa batas): %v", lim.GalleryAssets)
	}
	if lim.ActiveMonths != nil {
		t.Errorf("active_months null harus nil (selamanya): %v", lim.ActiveMonths)
	}
	if !lim.DualLanguage || !lim.LiveStreamEmbed {
		t.Error("flag T3 harus true")
	}
	// JSON rusak -> fail-closed video 0.
	lim = ParseLimits([]byte(`bukan json`))
	if lim.VideoAssets == nil || *lim.VideoAssets != 0 {
		t.Errorf("video fail-closed: %v", lim.VideoAssets)
	}
}
