package invitations

import (
	"strings"
	"testing"
)

func TestParseGuestCSVWithHeader(t *testing.T) {
	rows, failures, err := ParseGuestCSV("nama,telepon,grup\nBudi Santoso,081234567890,Keluarga\nSari,,Teman\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(failures) != 0 {
		t.Fatalf("tidak boleh ada kegagalan: %+v", failures)
	}
	if len(rows) != 2 {
		t.Fatalf("harap 2 baris, dapat %d", len(rows))
	}
	if rows[0].Name != "Budi Santoso" || rows[0].Phone != "081234567890" || rows[0].Group != "Keluarga" {
		t.Fatalf("baris 1 salah: %+v", rows[0])
	}
	if rows[0].Row != 2 || rows[1].Row != 3 {
		t.Fatalf("nomor baris harus mengikuti berkas (header = baris 1): %+v", rows)
	}
	if rows[1].Phone != "" || rows[1].Group != "Teman" {
		t.Fatalf("baris 2 salah: %+v", rows[1])
	}
}

func TestParseGuestCSVEnglishHeaderReordered(t *testing.T) {
	rows, _, err := ParseGuestCSV("group,name,whatsapp\nKeluarga,Andi,0812\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Name != "Andi" || rows[0].Phone != "0812" || rows[0].Group != "Keluarga" {
		t.Fatalf("pemetaan header EN salah: %+v", rows)
	}
}

func TestParseGuestCSVPositionalNoHeader(t *testing.T) {
	rows, failures, err := ParseGuestCSV("Andi,0812,Keluarga\nBunga,,\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(failures) != 0 || len(rows) != 2 {
		t.Fatalf("harap 2 baris valid: rows=%+v failures=%+v", rows, failures)
	}
	if rows[0].Row != 1 || rows[1].Row != 2 {
		t.Fatalf("tanpa header nomor baris mulai dari 1: %+v", rows)
	}
}

func TestParseGuestCSVRowFailures(t *testing.T) {
	long := strings.Repeat("a", 121)
	content := "nama,telepon,grup\n" +
		",0812,Keluarga\n" + // nama kosong -> gagal baris 2
		long + ",,\n" + // nama > 120 -> gagal baris 3
		"Valid Name,0812,Keluarga\n" + // valid baris 4
		"\n" + // baris kosong -> dilewati diam-diam
		"Nama Layar," + strings.Repeat("1", 31) + ",\n" // telepon > 30 -> gagal baris 6
	rows, failures, err := ParseGuestCSV(content)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Name != "Valid Name" {
		t.Fatalf("hanya 1 baris valid yang diharapkan: %+v", rows)
	}
	if len(failures) != 3 {
		t.Fatalf("harap 3 kegagalan, dapat %+v", failures)
	}
	if failures[0].Row != 2 || failures[1].Row != 3 || failures[2].Row != 6 {
		t.Fatalf("nomor baris kegagalan salah: %+v", failures)
	}
}

func TestParseGuestCSVEmptyAndInvalid(t *testing.T) {
	if _, _, err := ParseGuestCSV("   \n"); err == nil {
		t.Fatal("berkas kosong harus error")
	}
	if _, _, err := ParseGuestCSV("nama\n\"belum ditutup"); err == nil {
		t.Fatal("CSV rusak harus error")
	}
}

func TestParseGuestCSVBOMAndQuoted(t *testing.T) {
	rows, _, err := ParseGuestCSV("\ufeffnama,telepon,grup\n\"Hartono, Keluarga Besar\",0812,Keluarga\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Name != "Hartono, Keluarga Besar" {
		t.Fatalf("BOM/kutip salah: %+v", rows)
	}
}

func TestParseGuestCSVVariantColumn(t *testing.T) {
	// Header memuat kolom varian opsional: baris boleh mengisinya atau
	// mengosongkannya (kosong = basis).
	rows, failures, err := ParseGuestCSV("nama,telepon,grup,varian\nBudi,0812,Keluarga,keluarga\nSari,,Teman,\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(failures) != 0 || len(rows) != 2 {
		t.Fatalf("harap 2 baris valid tanpa kegagalan: rows=%+v failures=%+v", rows, failures)
	}
	if rows[0].VariantKey != "keluarga" {
		t.Fatalf("kolom varian harus terbaca: %+v", rows[0])
	}
	if rows[1].VariantKey != "" {
		t.Fatalf("varian kosong harus tetap kosong (basis): %+v", rows[1])
	}
	// Header EN "variant" juga dikenali, urutan bebas.
	rows, _, err = ParseGuestCSV("variant,name\nteman,Andi\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].VariantKey != "teman" || rows[0].Name != "Andi" {
		t.Fatalf("pemetaan header variant EN salah: %+v", rows)
	}
	// Tanpa header: kolom posisi ke-4 = varian.
	rows, _, err = ParseGuestCSV("Andi,0812,Keluarga,keluarga\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].VariantKey != "keluarga" {
		t.Fatalf("varian posisional kolom ke-4 salah: %+v", rows)
	}
	// Kunci varian > 30 karakter -> kegagalan per baris.
	_, failures, err = ParseGuestCSV("nama,varian\nAndi," + strings.Repeat("k", 31) + "\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(failures) != 1 || failures[0].Row != 2 {
		t.Fatalf("kunci varian panjang harus gagal di baris 2: %+v", failures)
	}
}

func TestValidateRegistryInput(t *testing.T) {
	price := int64(750000)
	ok, err := validateRegistryInput(RegistryItemInput{
		Name: "  Air Fryer ", EstimatedPrice: &price,
		StoreURL: "https://tokopedia.example/item", Note: "putih",
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok.Name != "Air Fryer" {
		t.Fatalf("nama harus di-trim: %q", ok.Name)
	}
	if _, err := validateRegistryInput(RegistryItemInput{Name: "X", StoreURL: "http://toko.example"}); err == nil {
		t.Fatal("URL http:// harus ditolak (wajib https)")
	}
	if _, err := validateRegistryInput(RegistryItemInput{Name: "X", StoreURL: "javascript:alert(1)"}); err == nil {
		t.Fatal("skema javascript: harus ditolak")
	}
	neg := int64(-5)
	if _, err := validateRegistryInput(RegistryItemInput{Name: "X", EstimatedPrice: &neg}); err == nil {
		t.Fatal("harga negatif harus ditolak")
	}
	if _, err := validateRegistryInput(RegistryItemInput{Name: " "}); err == nil {
		t.Fatal("nama kosong harus ditolak")
	}
}
