// Implementasi Storage S3-compatible (Cloudflare R2) dengan SigV4 yang
// ditulis tangan (tanpa AWS SDK — permukaan dependensi lebih kecil; R2
// memakai API S3 standar). Presigned PUT membatasi Content-Type &
// Content-Length lewat header yang ditandatangani, sesuai syarat Rizky v2 §4.
package media

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// S3Storage berbicara ke endpoint S3-compatible (R2).
// Endpoint contoh: https://<account-id>.r2.cloudflarestorage.com
type S3Storage struct {
	endpoint   string // tanpa trailing slash
	bucket     string
	accessKey  string
	secretKey  string
	region     string // R2 memakai "auto"
	publicBase string // URL publik aset (custom domain R2) bila ada
}

func NewS3Storage(endpoint, bucket, accessKey, secretKey, region, publicBase string) *S3Storage {
	if region == "" {
		region = "auto"
	}
	return &S3Storage{
		endpoint:   strings.TrimSuffix(endpoint, "/"),
		bucket:     bucket,
		accessKey:  accessKey,
		secretKey:  secretKey,
		region:     region,
		publicBase: strings.TrimSuffix(publicBase, "/"),
	}
}

func (s *S3Storage) objectURL(key string) string {
	return s.endpoint + "/" + s.bucket + "/" + encodeKey(key)
}

// encodeKey meng-encode tiap segmen path (slash dipertahankan).
func encodeKey(key string) string {
	parts := strings.Split(key, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func hmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

func (s *S3Storage) signingKey(date string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+s.secretKey), date)
	kRegion := hmacSHA256(kDate, s.region)
	kService := hmacSHA256(kRegion, "s3")
	return hmacSHA256(kService, "aws4_request")
}

// signRequest menandatangani request HTTP (header-based SigV4) dan
// mengembalikannya siap dikirim. body dibaca untuk hash payload; pemanggil
// harus memasang ulang body bila perlu (di sini body selalu []byte).
func (s *S3Storage) signRequest(req *http.Request, body []byte, payloadHash string) {
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	signedHeaders := []string{"host", "x-amz-content-sha256", "x-amz-date"}
	if ct := req.Header.Get("Content-Type"); ct != "" {
		signedHeaders = append(signedHeaders, "content-type")
	}
	if cl := req.Header.Get("Content-Length"); cl != "" {
		signedHeaders = append(signedHeaders, "content-length")
	}
	sort.Strings(signedHeaders)

	var canonHeaders strings.Builder
	for _, h := range signedHeaders {
		var v string
		if h == "host" {
			v = req.URL.Host
		} else {
			v = strings.TrimSpace(req.Header.Get(h))
		}
		canonHeaders.WriteString(h + ":" + v + "\n")
	}
	canonReq := strings.Join([]string{
		req.Method,
		req.URL.EscapedPath(),
		req.URL.RawQuery,
		canonHeaders.String(),
		strings.Join(signedHeaders, ";"),
		payloadHash,
	}, "\n")
	scope := date + "/" + s.region + "/s3/aws4_request"
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonReq))
	sig := hex.EncodeToString(hmacSHA256(s.signingKey(date), stringToSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+s.accessKey+"/"+scope+
		", SignedHeaders="+strings.Join(signedHeaders, ";")+", Signature="+sig)
}

func (s *S3Storage) doSigned(ctx context.Context, method, key string, body []byte, contentType string, extraHeaders map[string]string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, s.objectURL(key), strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Content-Length", strconv.Itoa(len(body)))
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	s.signRequest(req, body, sha256Hex(body))
	return httpClient.Do(req)
}

func (s *S3Storage) Put(ctx context.Context, key string, r io.Reader, contentType string) error {
	body, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	resp, err := s.doSigned(ctx, http.MethodPut, key, body, contentType, nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("R2 PUT %s: status %d: %s", key, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func (s *S3Storage) Get(ctx context.Context, key string) (io.ReadCloser, string, error) {
	resp, err := s.doSigned(ctx, http.MethodGet, key, nil, "", nil)
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode == http.StatusNotFound {
		_ = resp.Body.Close()
		return nil, "", fmt.Errorf("objek %s tidak ditemukan", key)
	}
	if resp.StatusCode/100 != 2 {
		_ = resp.Body.Close()
		return nil, "", fmt.Errorf("R2 GET %s: status %d", key, resp.StatusCode)
	}
	return resp.Body, resp.Header.Get("Content-Type"), nil
}

func (s *S3Storage) Delete(ctx context.Context, key string) error {
	resp, err := s.doSigned(ctx, http.MethodDelete, key, nil, "", nil)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("R2 DELETE %s: status %d", key, resp.StatusCode)
	}
	return nil
}

func (s *S3Storage) Exists(ctx context.Context, key string) (bool, error) {
	_, _, err := s.Head(ctx, key)
	if err != nil {
		if strings.Contains(err.Error(), "404") {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (s *S3Storage) Head(ctx context.Context, key string) (int64, string, error) {
	resp, err := s.doSigned(ctx, http.MethodHead, key, nil, "", nil)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return 0, "", fmt.Errorf("objek %s tidak ditemukan (404)", key)
	}
	if resp.StatusCode/100 != 2 {
		return 0, "", fmt.Errorf("R2 HEAD %s: status %d", key, resp.StatusCode)
	}
	size, _ := strconv.ParseInt(resp.Header.Get("Content-Length"), 10, 64)
	return size, resp.Header.Get("Content-Type"), nil
}

func (s *S3Storage) Copy(ctx context.Context, srcKey, dstKey string) error {
	extra := map[string]string{
		"x-amz-copy-source": "/" + s.bucket + "/" + encodeKey(srcKey),
	}
	resp, err := s.doSigned(ctx, http.MethodPut, dstKey, nil, "", extra)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("R2 COPY %s -> %s: status %d: %s", srcKey, dstKey, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

// PresignPut membuat URL PUT presigned (query-based SigV4) dengan
// Content-Type & Content-Length yang ditandatangani — klien tidak bisa
// mengubah tipe/ukuran tanpa membatalkan signature.
func (s *S3Storage) PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (string, map[string]string, error) {
	now := time.Now().UTC()
	amzDate := now.Format("20060102T150405Z")
	date := now.Format("20060102")
	expires := int(ttl.Seconds())
	if expires <= 0 {
		expires = 600
	}
	scope := date + "/" + s.region + "/s3/aws4_request"
	credential := s.accessKey + "/" + scope
	signedHeaders := "content-length;content-type;host"

	q := url.Values{}
	q.Set("X-Amz-Algorithm", "AWS4-HMAC-SHA256")
	q.Set("X-Amz-Credential", credential)
	q.Set("X-Amz-Date", amzDate)
	q.Set("X-Amz-Expires", strconv.Itoa(expires))
	q.Set("X-Amz-SignedHeaders", signedHeaders)

	u, err := url.Parse(s.objectURL(key))
	if err != nil {
		return "", nil, err
	}
	// Canonical request memakai query terurut (kecuali signature).
	qSorted := url.Values{}
	for k, vs := range q {
		for _, v := range vs {
			qSorted.Add(k, v)
		}
	}
	canonQuery := qSorted.Encode()
	canonHeaders := "content-length:" + strconv.FormatInt(size, 10) + "\n" +
		"content-type:" + contentType + "\n" +
		"host:" + u.Host + "\n"
	canonReq := strings.Join([]string{
		"PUT",
		u.EscapedPath(),
		canonQuery,
		canonHeaders,
		signedHeaders,
		"UNSIGNED-PAYLOAD",
	}, "\n")
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + sha256Hex([]byte(canonReq))
	sig := hex.EncodeToString(hmacSHA256(s.signingKey(date), stringToSign))
	q.Set("X-Amz-Signature", sig)
	u.RawQuery = q.Encode()
	return u.String(), map[string]string{
		"Content-Type":   contentType,
		"Content-Length": strconv.FormatInt(size, 10),
	}, nil
}

func (s *S3Storage) PublicURL(key string) string {
	if s.publicBase == "" {
		return ""
	}
	return s.publicBase + "/" + encodeKey(key)
}
