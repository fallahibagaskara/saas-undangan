package wa

// Template pesan WA Blast (PRD-v2 §5.8): 4 kategori yang sama dengan Viding
// (Send Invitation, RSVP Reminder, Event Reminder, Send QR Code), dua bahasa
// (ID/EN). Nama template di bawah ini adalah NAMA YANG DIAJUKAN ke Meta —
// template WAJIB disetujui Meta/BSP sebelum pengiriman nyata; sampai saat
// itu pengiriman hanya lewat stub (lihat docs/wa-blast-activation.md).
// Janji blast tidak dicetak di materi penjualan sebelum persetujuan ada.
//
// Parameter body selalu berurutan: nama tamu, nama mempelai, tanggal acara,
// tautan undangan personal. Tautan personal memuat token tamu — ia diteruskan
// ke provider sebagai parameter pesan, BUKAN dicatat di log (lihat LogStub).

import (
	"fmt"
	"strings"
)

// Category adalah kategori blast.
type Category string

const (
	CategoryInvitation    Category = "invitation"     // Kirim Undangan
	CategoryRSVPReminder  Category = "rsvp_reminder"  // Pengingat RSVP
	CategoryEventReminder Category = "event_reminder" // Pengingat Acara
	CategoryQRCode        Category = "qr_code"        // Kirim Kode QR
)

// Categories adalah daftar kategori blast yang diizinkan (urutan tampilan).
var Categories = []Category{
	CategoryInvitation, CategoryRSVPReminder, CategoryEventReminder, CategoryQRCode,
}

// Template adalah satu template terdaftar (nama + bahasa + isi).
type Template struct {
	Name     string // nama template di Meta, mis. undangan_invitation
	Language string // "id" | "en"
	Body     string // isi dengan placeholder {{nama}} {{mempelai}} {{tanggal}} {{link}}
}

// Vars adalah nilai yang mengisi placeholder template.
type Vars struct {
	GuestName  string // nama tamu
	CoupleName string // "Sela & Dimas"
	EventDate  string // "Sabtu, 20 Juni 2026" (boleh kosong bila acara belum diisi)
	InviteLink string // tautan personal ?t=<token>
}

var templates = map[Category]map[string]Template{
	CategoryInvitation: {
		"id": {
			Name: "undangan_invitation", Language: "id",
			Body: "Halo {{nama}}, {{mempelai}} mengundangmu ke pernikahan kami pada {{tanggal}}. Lihat undangan dan konfirmasi kehadiran di sini: {{link}}",
		},
		"en": {
			Name: "undangan_invitation", Language: "en",
			Body: "Hi {{nama}}, {{mempelai}} invite you to our wedding on {{tanggal}}. View the invitation and confirm your attendance here: {{link}}",
		},
	},
	CategoryRSVPReminder: {
		"id": {
			Name: "undangan_rsvp_reminder", Language: "id",
			Body: "Halo {{nama}}, pengingat dari {{mempelai}} — mohon konfirmasi kehadiranmu untuk {{tanggal}} di sini: {{link}}",
		},
		"en": {
			Name: "undangan_rsvp_reminder", Language: "en",
			Body: "Hi {{nama}}, a friendly reminder from {{mempelai}} — please confirm your attendance for {{tanggal}} here: {{link}}",
		},
	},
	CategoryEventReminder: {
		"id": {
			Name: "undangan_event_reminder", Language: "id",
			Body: "Halo {{nama}}, acara {{mempelai}} tinggal sebentar lagi — {{tanggal}}. Detail dan lokasi: {{link}}",
		},
		"en": {
			Name: "undangan_event_reminder", Language: "en",
			Body: "Hi {{nama}}, {{mempelai}}'s event is coming up soon — {{tanggal}}. Details and location: {{link}}",
		},
	},
	CategoryQRCode: {
		"id": {
			Name: "undangan_qr_code", Language: "id",
			Body: "Halo {{nama}}, ini kode QR check-in kamu untuk acara {{mempelai}} pada {{tanggal}}. Tunjukkan tautan ini di pintu masuk: {{link}}",
		},
		"en": {
			Name: "undangan_qr_code", Language: "en",
			Body: "Hi {{nama}}, here is your check-in QR code for {{mempelai}}'s event on {{tanggal}}. Show this link at the entrance: {{link}}",
		},
	},
}

// TemplateFor mengembalikan template kategori + bahasa tanpa mengisi
// variabel (dipakai saat membuat blast — nama template disimpan di baris
// blast, pengisian per tamu terjadi di worker saat kirim).
func TemplateFor(category Category, language string) (Template, error) {
	byLang, ok := templates[category]
	if !ok {
		return Template{}, fmt.Errorf("kategori blast tidak dikenal: %q", category)
	}
	tpl, ok := byLang[language]
	if !ok {
		return Template{}, fmt.Errorf("bahasa %q tidak tersedia untuk kategori %q", language, category)
	}
	return tpl, nil
}

// Render mengisi template kategori + bahasa dengan Vars, mengembalikan nama
// template, parameter body BERURUTAN (nama, mempelai, tanggal, tautan —
// urutan ini yang dikirim ke provider sebagai komponen template), dan isi
// hasil render (untuk pratinjau di dashboard; bukan untuk log).
func Render(category Category, language string, v Vars) (Template, []string, string, error) {
	tpl, err := TemplateFor(category, language)
	if err != nil {
		return Template{}, nil, "", err
	}
	if strings.TrimSpace(v.GuestName) == "" {
		return Template{}, nil, "", fmt.Errorf("nama tamu wajib diisi")
	}
	if strings.TrimSpace(v.InviteLink) == "" {
		return Template{}, nil, "", fmt.Errorf("tautan undangan wajib diisi")
	}
	params := []string{v.GuestName, v.CoupleName, v.EventDate, v.InviteLink}
	body := tpl.Body
	body = strings.ReplaceAll(body, "{{nama}}", v.GuestName)
	body = strings.ReplaceAll(body, "{{mempelai}}", v.CoupleName)
	body = strings.ReplaceAll(body, "{{tanggal}}", v.EventDate)
	body = strings.ReplaceAll(body, "{{link}}", v.InviteLink)
	return tpl, params, body, nil
}

// ValidCategory memeriksa kategori blast.
func ValidCategory(c string) bool {
	for _, k := range Categories {
		if string(k) == c {
			return true
		}
	}
	return false
}
