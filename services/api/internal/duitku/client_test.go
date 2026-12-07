package duitku

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCallbackSignatureVector(t *testing.T) {
	// Vektor dihitung ulang independen dari rumus dokumen Duitku:
	// MD5(merchantCode + amount + merchantOrderId + merchantKey).
	got := CallbackSignature("D1234", "149000", "SU-20261207-abcdef012345", "kunci-rahasia")
	sum := md5.Sum([]byte("D1234" + "149000" + "SU-20261207-abcdef012345" + "kunci-rahasia"))
	want := hex.EncodeToString(sum[:])
	if got != want {
		t.Fatalf("callback signature: got %s want %s", got, want)
	}
	if !VerifyCallbackSignature("D1234", "149000", "SU-20261207-abcdef012345", "kunci-rahasia", got) {
		t.Fatal("signature yang benar harus lolos verifikasi")
	}
	if VerifyCallbackSignature("D1234", "149000", "SU-20261207-abcdef012345", "kunci-rahasia", "0"+got[1:]) {
		t.Fatal("satu hex berbeda harus ditolak")
	}
	if VerifyCallbackSignature("D1234", "149001", "SU-20261207-abcdef012345", "kunci-rahasia", got) {
		t.Fatal("amount berbeda harus ditolak")
	}
	if !VerifyCallbackSignature("D1234", "149000", "SU-20261207-abcdef012345", "kunci-rahasia", strings.ToUpper(got)) {
		t.Fatal("signature huruf besar adalah nilai hex yang sama — harus diterima")
	}
	if VerifyCallbackSignature("D1234", "149000", "SU-20261207-abcdef012345", "kunci-rahasia", "bukan-signature") {
		t.Fatal("string bukan-hex harus ditolak")
	}
}

func TestPopSignatureVector(t *testing.T) {
	got := popSignature("D1234", "1705318245000", "kunci-rahasia")
	sum := sha256.Sum256([]byte("D1234" + "1705318245000" + "kunci-rahasia"))
	want := hex.EncodeToString(sum[:])
	if got != want {
		t.Fatalf("pop signature: got %s want %s", got, want)
	}
	if len(got) != 64 {
		t.Fatalf("SHA256 hex harus 64 karakter: %d", len(got))
	}
}

func TestStatusSignatureVector(t *testing.T) {
	got := statusSignature("D1234", "SU-20261207-abcdef012345", "kunci-rahasia")
	sum := md5.Sum([]byte("D1234" + "SU-20261207-abcdef012345" + "kunci-rahasia"))
	if got != hex.EncodeToString(sum[:]) {
		t.Fatalf("status signature: got %s want %s", got, hex.EncodeToString(sum[:]))
	}
}

func TestParseStrictAmount(t *testing.T) {
	ok := map[string]int64{"0": 0, "149000": 149000, "007": 7, "999999999999": 999999999999}
	for s, want := range ok {
		if got, err := ParseStrictAmount(s); err != nil || got != want {
			t.Fatalf("ParseStrictAmount(%q): got %d err %v, want %d", s, got, err, want)
		}
	}
	bad := []string{"", "300000.00", " 300000", "300000 ", "+300000", "-5", "300.000", "1e5", "149000\n", "9999999999999999999999"}
	for _, s := range bad {
		if got, err := ParseStrictAmount(s); err == nil {
			t.Fatalf("ParseStrictAmount(%q): harus ditolak, dapat %d", s, got)
		}
	}
}

func TestGetTransactionStatusMapping(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in map[string]any
		_ = json.NewDecoder(r.Body).Decode(&in)
		code := "00"
		switch in["merchantOrderId"] {
		case "ORDER-PENDING":
			code = "01"
		case "ORDER-FAILED":
			code = "02"
		case "ORDER-UNKNOWN":
			code = "99"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"merchantOrderId": in["merchantOrderId"],
			"reference":       "REF-1",
			"amount":          149000,
			"statusCode":      code,
			"statusMessage":   "test",
		})
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "D1234", "kunci-rahasia", nil)
	c.Now = func() time.Time { return time.UnixMilli(1705318245000) }
	ctx := context.Background()

	st, err := c.GetTransactionStatus(ctx, "ORDER-OK")
	if err != nil || st.Status != TxSuccess || st.Amount != 149000 {
		t.Fatalf("00 harus TxSuccess: %+v err %v", st, err)
	}
	st, err = c.GetTransactionStatus(ctx, "ORDER-PENDING")
	if err != nil || st.Status != TxPending {
		t.Fatalf("01 harus TxPending: %+v err %v", st, err)
	}
	st, err = c.GetTransactionStatus(ctx, "ORDER-FAILED")
	if err != nil || st.Status != TxFailed {
		t.Fatalf("02 harus TxFailed: %+v err %v", st, err)
	}
	if _, err := c.GetTransactionStatus(ctx, "ORDER-UNKNOWN"); err == nil {
		t.Fatal("statusCode tak dikenal harus error (bukan sukses/gagal)")
	}
}

func TestCreateInvoiceRejectsBadPaymentURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-duitku-signature") == "" || r.Header.Get("x-duitku-timestamp") == "" {
			t.Error("header signature/timestamp wajib ada di POP createInvoice")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"statusCode": "00", "statusMessage": "OK",
			"reference": "REF-1", "paymentUrl": "http://tidak-aman.example/bayar",
		})
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "D1234", "kunci-rahasia", nil)
	_, err := c.CreateInvoice(context.Background(), CreateInvoiceRequest{
		PaymentAmount: 149000, MerchantOrderID: "SU-1", ProductDetails: "Paket Tingkat 1",
		CallbackURL: "https://contoh.invalid/callback", ReturnURL: "https://contoh.invalid/kembali",
	})
	if err == nil {
		t.Fatal("paymentUrl http (bukan https) harus ditolak")
	}
}
