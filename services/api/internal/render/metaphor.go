package render

import (
	"fmt"
	"html/template"
	"strings"
	"time"
	"unicode"
)

// ---------- Tema unggulan bermetafora obyek (diferensiasi tema v2 G9) ----------
//
// Tiga tema katalog menjadi tema KONSEP dengan gramar obyeknya sendiri
// (pola pasar di research/theme-differentiation-v2.md §4/§6-G9):
// Piringan Hitam = album vinyl, Surat Gading = amplop bersegel lilin,
// Senja Kota = paspor perjalanan. Mekanismenya MENYATU dengan renderer
// yang ada — BUKAN renderer terpisah, BUKAN tipe section baru:
//   - Penanda: token tema `metaphor` (skema design-token; SATU tema per
//     metafora, diisi migrasi 00021). Tema tanpa token: nol markup,
//     nol kelas, nol aturan khusus yang terpicu — perilaku warisan.
//   - Obyek ritual cover digambar Go di sini (SVG sebaris, warna dari
//     variabel tema seperti ornamen/karakter) dan menggantikan
//     karakter pada cover tema metafora; cabang struktur cover G2
//     (warisan/penuh/belah/lengkung) tetap yang membungkusnya.
//   - Ritual buka menumpang momen Buka Undangan yang ada: skrip
//     pembuka menambahkan kelas .closed ke cover, dan CSS ritual
//     bertransisi dari keadaan itu (segel pecah, jarum turun, stempel
//     masuk) selama tirai terangkat. Preset gerak tetap menang:
//     Hening mematikan animasi & transisi ritual (keadaan akhir
//     tercapai seketika, tetap bisa dibuka), reduced-motion mematikan
//     semuanya lewat aturan global template.
//   - Sentuhan section (tracklist/tiket, flap amplop digital, stempel
//     & titik jalur) murni CSS di template di bawah pemilih
//     html[data-metaphor="..."] — tidak ada markup section baru.
//   - Animasi tak-hingga satu-satunya adalah putaran cakram; ia
//     memakai kelas .ritual-anim yang dijeda IntersectionObserver
//     yang sama seperti karakter (berhenti di luar layar), jadi
//     anggaran gerak serentak tidak bertambah di luar cover.

// Metaphor mengembalikan metafora obyek tema (allowlist renderer —
// lapis kedua di atas enum skema): piringan | amplop | paspor.
// Nilai lain (termasuk kosong) mengembalikan "" = tema biasa.
func (v *renderView) Metaphor() string {
	switch v.Token.Metaphor {
	case "piringan", "amplop", "paspor":
		return v.Token.Metaphor
	}
	return ""
}

// OpenLabel mengembalikan label tombol pembuka cover. Pada tema
// metafora labelnya adalah kata kerja ritualnya (memutar piringan,
// membuka amplop, membuka paspor); tema biasa tetap "Buka Undangan".
func (v *renderView) OpenLabel() string {
	switch v.Metaphor() {
	case "piringan":
		return "Putar Piringan"
	case "amplop":
		return "Buka Amplop"
	case "paspor":
		return "Buka Paspor"
	}
	return "Buka Undangan"
}

// coupleInitials mengembalikan monogram dua huruf dari nama mempelai
// (huruf pertama nama pengantin wanita + pria, kapital). Hanya HURUF
// yang lolos (rune non-huruf dibuang) — hasil fungsi ini aman disisipkan
// ke SVG template.HTML di bawah tanpa jalur injeksi teks pengguna.
func coupleInitials(bride, groom string) string {
	first := func(s string) string {
		for _, r := range s {
			if unicode.IsLetter(r) {
				return string(unicode.ToUpper(r))
			}
		}
		return ""
	}
	return first(bride) + first(groom)
}

// stampDate mengembalikan tanggal acara utama dalam format stempel
// paspor ("20 JUN 2027"; bulan disingkat huruf besar Bahasa Indonesia).
// Kosong bila tidak ada acara/ tanggal tidak sah — stempel tampil
// tanpa baris tanggal. Hanya digit, huruf, dan spasi yang dihasilkan.
func (v *renderView) stampDate() string {
	ev := v.PrimaryEvent()
	if ev == nil || ev.Date == "" {
		return ""
	}
	t, err := time.Parse("2006-01-02", ev.Date)
	if err != nil {
		return ""
	}
	bln := []string{"", "JAN", "FEB", "MAR", "APR", "MEI", "JUN", "JUL", "AGU", "SEP", "OKT", "NOV", "DES"}
	return fmt.Sprintf("%02d %s %d", t.Day(), bln[int(t.Month())], t.Year())
}

// MetaphorHero menggambar obyek ritual cover tema metafora sebagai
// satu blok HTML ("" untuk tema biasa). Dipanggil template di posisi
// yang biasanya ditempati karakter cover — obyek ritual ADALAH
// pahlawan visual cover tema ini. Semua teks di dalam SVG berasal
// dari coupleInitials / stampDate (karakter aman terkurasi di atas).
func (v *renderView) MetaphorHero() template.HTML {
	switch v.Metaphor() {
	case "piringan":
		return template.HTML(`<div class="ritual ritual-piringan" aria-hidden="true">` + vinylSVG(coupleInitials(v.Data.BrideName, v.Data.GroomName)) + `</div>`)
	case "amplop":
		return template.HTML(`<div class="ritual ritual-amplop" aria-hidden="true">` + envelopeSVG(coupleInitials(v.Data.BrideName, v.Data.GroomName)) + `</div>`)
	case "paspor":
		return template.HTML(`<div class="ritual ritual-paspor" aria-hidden="true">` + passportSVG() +
			`<div class="passport-stamp"><span>Tiba</span>` + stampDateHTML(v.stampDate()) + `</div></div>`)
	}
	return ""
}

// stampDateHTML membungkus baris tanggal stempel ("" bila tak ada
// tanggal — stempel hanya memuat kata TIBA).
func stampDateHTML(d string) string {
	if d == "" {
		return ""
	}
	return `<b>` + d + `</b>`
}

// vinylSVG menggambar cakram piringan hitam: grup .disc-spin berputar
// pelan (alur konsentris + label aksen bermonogram), jarum .tonearm
// terangkat; saat cover ditutup (.closed) jarum berayun turun ke alur.
// Warna vinil tetap gelap pekat (obyeknya memang hitam — sama seperti
// ornamen memakai var(--c-accent), label & jarum mengikuti tema).
func vinylSVG(initials string) string {
	var b strings.Builder
	b.WriteString(`<svg viewBox="0 0 280 260" role="img" aria-hidden="true" focusable="false">`)
	// Grup berputar: badan cakram + alur + label + monogram.
	b.WriteString(`<g class="disc-spin ritual-anim">`)
	b.WriteString(`<circle cx="128" cy="130" r="118" fill="#211D1A"/><circle cx="128" cy="130" r="118" fill="none" stroke="#000" stroke-width="2"/>`)
	for _, gr := range []struct {
		r  int
		op string
	}{{106, ".16"}, {94, ".10"}, {82, ".16"}, {70, ".10"}, {58, ".14"}} {
		fmt.Fprintf(&b, `<circle cx="128" cy="130" r="%d" fill="none" stroke="#FFF" stroke-opacity="%s" stroke-width="5"/>`, gr.r, gr.op)
	}
	b.WriteString(`<circle cx="128" cy="130" r="43" fill="var(--c-accent)"/><circle cx="128" cy="130" r="43" fill="none" stroke="var(--c-accent-text)" stroke-opacity=".4" stroke-width="1.5"/><circle cx="128" cy="130" r="34" fill="none" stroke="var(--c-accent-text)" stroke-opacity=".3" stroke-width="1"/>`)
	if initials != "" {
		fmt.Fprintf(&b, `<text x="128" y="130" dy=".36em" text-anchor="middle" font-family="var(--f-display)" font-size="27" letter-spacing="2" fill="var(--c-accent-text)">%s</text>`, initials)
	}
	b.WriteString(`</g>`)
	// Poros tengah (di luar grup putar agar tetap tajam).
	b.WriteString(`<circle cx="128" cy="130" r="5" fill="#0D0B09" stroke="#FFF" stroke-opacity=".3"/>`)
	// Lengan jarum: digambar pada posisi MEMUTAR; CSS mengangkatnya
	// (rotate negatif) selama cover terkunci dan menurunkannya saat
	// .closed — ritual "jarum mulai memutar piringan".
	b.WriteString(`<g class="tonearm"><circle cx="252" cy="30" r="13" fill="#2C2721" stroke="var(--c-accent)" stroke-width="2"/><path d="M252 30 L196 74" stroke="#D8CFC2" stroke-width="7" stroke-linecap="round"/><path d="M196 74 L186 84" stroke="var(--c-accent)" stroke-width="6" stroke-linecap="round"/><circle cx="252" cy="30" r="4" fill="var(--c-accent)"/></g>`)
	b.WriteString(`</svg>`)
	return b.String()
}

// envelopeSVG menggambar amplop bersegel lilin: badan amplop, surat di
// dalamnya (.env-letter, tersembunyi di balik kantung depan), flap atas
// (.env-flap), dan segel lilin dua belahan + monogram (.env-seal).
// Saat .closed: segel pecah & memudar, flap terbalik ke belakang,
// surat terangkat keluar — semua transisi CSS di template.
func envelopeSVG(initials string) string {
	var b strings.Builder
	b.WriteString(`<svg viewBox="0 0 300 240" role="img" aria-hidden="true" focusable="false">`)
	// Badan belakang amplop.
	b.WriteString(`<rect x="20" y="50" width="260" height="170" rx="8" fill="var(--c-surface)" stroke="var(--c-accent)" stroke-width="1.5"/>`)
	// Surat: kertas bg tema + garis teks + monogram script. Keadaan
	// awalnya diturunkan CSS (translateY) hingga tersembunyi di balik
	// flap & kantung; yang mengintip di celah keduanya terbaca sebagai
	// kertas di dalam amplop (konvensi ilustrasi amplop berlapis).
	b.WriteString(`<g class="env-letter"><rect x="60" y="46" width="180" height="120" rx="6" fill="var(--c-bg)" stroke="var(--c-accent)" stroke-opacity=".45"/>`)
	if initials != "" {
		fmt.Fprintf(&b, `<text x="150" y="92" text-anchor="middle" font-family="var(--f-script)" font-size="32" fill="var(--c-accent)">%s</text>`, initials)
	}
	b.WriteString(`<path d="M82 106 H218 M82 122 H218 M100 138 H200" stroke="var(--c-muted)" stroke-width="3" stroke-linecap="round" opacity=".65"/></g>`)
	// Kantung depan (sisi + bawah) menutupi bagian bawah surat; puncak
	// V-nya bertemu ujung flap di titik segel (150,140).
	b.WriteString(`<path d="M20 92 L150 140 L280 92 L280 212 Q280 220 272 220 L28 220 Q20 220 20 212 Z" fill="var(--c-surface)" stroke="var(--c-accent)" stroke-width="1.5"/>`)
	// Flap atas (segitiga dari tepi atas ke titik segel).
	b.WriteString(`<path class="env-flap" d="M20 58 Q20 50 28 50 L272 50 Q280 50 280 58 L150 140 Z" fill="var(--c-surface)" stroke="var(--c-accent)" stroke-width="1.5"/>`)
	// Segel lilin: dua belahan lingkaran + inti (cincin & monogram).
	b.WriteString(`<g class="env-seal">`)
	b.WriteString(`<path class="seal-l" d="M150 102 A26 26 0 0 0 150 154 Z" fill="var(--c-accent)"/>`)
	b.WriteString(`<path class="seal-r" d="M150 102 A26 26 0 0 1 150 154 Z" fill="var(--c-accent)"/>`)
	b.WriteString(`<g class="seal-core"><circle cx="150" cy="128" r="18.5" fill="none" stroke="var(--c-accent-text)" stroke-width="1.2" opacity=".85"/>`)
	if initials != "" {
		fmt.Fprintf(&b, `<text x="150" y="128" dy=".36em" text-anchor="middle" font-family="var(--f-display)" font-size="16" letter-spacing="1" fill="var(--c-accent-text)">%s</text>`, initials)
	}
	b.WriteString(`</g></g></svg>`)
	return b.String()
}

// passportSVG menggambar buku paspor: halaman yang mengintip di
// belakang sampul aksen, emblem bintang dalam lingkaran, kata PASPOR,
// dan simbol chip e-paspor. Grup .passport-book sedikit berputar &
// terangkat saat .closed (halaman "terbuka"); stempelnya adalah
// elemen HTML terpisah (.passport-stamp) agar bisa menghantam masuk
// menimpa sudut buku.
func passportSVG() string {
	var b strings.Builder
	b.WriteString(`<svg viewBox="0 0 200 264" role="img" aria-hidden="true" focusable="false">`)
	b.WriteString(`<g class="passport-book">`)
	// Halaman di belakang sampul (mengintip kanan & bawah).
	b.WriteString(`<rect x="16" y="12" width="176" height="250" rx="10" fill="var(--c-surface)" stroke="var(--c-accent)" stroke-opacity=".45"/>`)
	b.WriteString(`<path d="M36 52 H172 M36 78 H172 M36 104 H172" stroke="var(--c-muted)" stroke-width="3" stroke-linecap="round" opacity=".5"/>`)
	// Sampul.
	b.WriteString(`<rect x="4" y="2" width="176" height="252" rx="10" fill="var(--c-accent)"/><rect x="4" y="2" width="176" height="252" rx="10" fill="none" stroke="var(--c-accent-text)" stroke-opacity=".35" stroke-width="1.5"/>`)
	// Emblem: lingkaran + bintang lima.
	b.WriteString(`<circle cx="92" cy="88" r="35" fill="none" stroke="var(--c-accent-text)" stroke-width="2"/><circle cx="92" cy="88" r="29" fill="none" stroke="var(--c-accent-text)" stroke-width="1" opacity=".6"/>`)
	b.WriteString(`<path d="M92 70 L97.3 82.6 L110.9 83.4 L100.4 92.2 L103.9 105.4 L92 98.4 L80.1 105.4 L83.6 92.2 L73.1 83.4 L86.7 82.6 Z" fill="var(--c-accent-text)"/>`)
	// Kata & negara.
	b.WriteString(`<text x="92" y="162" text-anchor="middle" font-family="var(--f-display)" font-size="24" font-weight="600" letter-spacing="6" fill="var(--c-accent-text)">PASPOR</text>`)
	b.WriteString(`<text x="92" y="184" text-anchor="middle" font-family="var(--f-body)" font-size="10" letter-spacing="2.5" fill="var(--c-accent-text)" opacity=".85">REPUBLIK INDONESIA</text>`)
	// Simbol chip e-paspor + garis emas.
	b.WriteString(`<rect x="77" y="202" width="30" height="19" rx="3" fill="none" stroke="var(--c-accent-text)" stroke-width="1.6"/><circle cx="92" cy="211.5" r="4.6" fill="none" stroke="var(--c-accent-text)" stroke-width="1.6"/>`)
	b.WriteString(`<path d="M30 236 H154" stroke="var(--c-accent-text)" stroke-width="1.4" opacity=".5"/>`)
	b.WriteString(`</g></svg>`)
	return b.String()
}
