// Package media mengatur penyimpanan berkas undangan (foto, video, audio)
// di atas interface Storage: implementasi local-disk untuk dev dan S3/R2
// untuk production (Cloudflare R2, S3-compatible).
//
// Alur upload yang aman (Rizky security-review-v2 §4):
//
//	reserve -> presigned PUT (langsung ke storage) -> confirm
//
// Reservasi kuota terjadi di DB dalam transaksi SEBELUM URL presigned
// diterbitkan (atomik, bukan cek-lalu-sisip). Confirm memvalidasi magic bytes
// + ukuran dari objek yang benar-benar terunggah, lalu memindahkan staging
// ke kunci final. Objek staging yang tidak dikonfirmasi disapu <=24 jam
// (job media_sweep).
package media

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Storage adalah abstraksi objek storage. Implementasi tidak boleh
// mempercayai nama file dari user: kunci objek selalu dibuat server.
type Storage interface {
	// Put menyimpan objek (dipakai snapshot HTML / OG image server-side).
	Put(ctx context.Context, key string, r io.Reader, contentType string) error
	// Get mengambil objek; mengembalikan body + content-type tersimpan.
	Get(ctx context.Context, key string) (io.ReadCloser, string, error)
	// Delete menghapus objek (idempoten: objek yang tidak ada bukan error).
	Delete(ctx context.Context, key string) error
	// Exists melaporkan apakah objek ada.
	Exists(ctx context.Context, key string) (bool, error)
	// PresignPut membuat URL upload langsung (PUT) yang kedaluwarsa.
	// Mengembalikan URL + header wajib yang harus dikirim klien.
	PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (url string, headers map[string]string, err error)
	// Head mengembalikan ukuran + content-type objek tanpa mengunduh isinya.
	Head(ctx context.Context, key string) (size int64, contentType string, err error)
	// Copy menyalin objek dalam storage yang sama (staging -> final).
	Copy(ctx context.Context, srcKey, dstKey string) error
	// PublicURL mengembalikan URL publik langsung bila ada (R2 public /
	// custom domain), atau "" bila objek hanya bisa disajikan via API.
	PublicURL(key string) string
}

// ---------- Local storage (dev) ----------

// LocalStorage menyimpan objek sebagai file di bawah root.
// Kunci objek divalidasi ketat: tidak ada "..", tidak ada absolut, dan
// selalu berada di bawah root (pagar path traversal).
type LocalStorage struct {
	root    string
	baseURL string // mis. http://localhost:8080 — dipakai PublicURL bila diisi
}

func NewLocalStorage(root, baseURL string) *LocalStorage {
	return &LocalStorage{root: root, baseURL: baseURL}
}

func (s *LocalStorage) safePath(key string) (string, error) {
	if key == "" || strings.Contains(key, "..") || filepath.IsAbs(key) {
		return "", fmt.Errorf("kunci objek tidak valid: %q", key)
	}
	clean := filepath.Clean(key)
	if clean == "." || strings.HasPrefix(clean, "..") {
		return "", fmt.Errorf("kunci objek tidak valid: %q", key)
	}
	return filepath.Join(s.root, clean), nil
}

func (s *LocalStorage) Put(ctx context.Context, key string, r io.Reader, contentType string) error {
	p, err := s.safePath(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return err
	}
	tmp := p + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, r); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.WriteFile(p+".content-type", []byte(contentType), 0o640); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, p)
}

func (s *LocalStorage) Get(ctx context.Context, key string) (io.ReadCloser, string, error) {
	p, err := s.safePath(key)
	if err != nil {
		return nil, "", err
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, "", err
	}
	ct := ""
	if b, err := os.ReadFile(p + ".content-type"); err == nil {
		ct = strings.TrimSpace(string(b))
	}
	return f, ct, nil
}

func (s *LocalStorage) Delete(ctx context.Context, key string) error {
	p, err := s.safePath(key)
	if err != nil {
		return err
	}
	_ = os.Remove(p + ".content-type")
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (s *LocalStorage) Exists(ctx context.Context, key string) (bool, error) {
	p, err := s.safePath(key)
	if err != nil {
		return false, err
	}
	_, err = os.Stat(p)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

// PresignPut local: tidak ada presigned URL sungguhan — upload dilakukan
// lewat endpoint API /v1/media/{id}/upload (multipart). Handler media
// memakai nilai ini untuk membedakan jalur.
func (s *LocalStorage) PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (string, map[string]string, error) {
	return "", map[string]string{"X-Storage-Driver": "local"}, nil
}

func (s *LocalStorage) Head(ctx context.Context, key string) (int64, string, error) {
	p, err := s.safePath(key)
	if err != nil {
		return 0, "", err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return 0, "", err
	}
	ct := ""
	if b, err := os.ReadFile(p + ".content-type"); err == nil {
		ct = strings.TrimSpace(string(b))
	}
	return fi.Size(), ct, nil
}

func (s *LocalStorage) Copy(ctx context.Context, srcKey, dstKey string) error {
	src, err := s.safePath(srcKey)
	if err != nil {
		return err
	}
	dst, err := s.safePath(dstKey)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if b, err := os.ReadFile(src + ".content-type"); err == nil {
		_ = os.WriteFile(dst+".content-type", b, 0o640)
	}
	return nil
}

func (s *LocalStorage) PublicURL(key string) string {
	if s.baseURL == "" {
		return ""
	}
	return strings.TrimSuffix(s.baseURL, "/") + "/media/" + key
}

// ---------- HTTP client bersama (R2) ----------

var httpClient = &http.Client{Timeout: 60 * time.Second}
