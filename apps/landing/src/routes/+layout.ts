// Landing = HTML statis penuh, tanpa ketergantungan JS.
// - prerender: semua rute di-render ke HTML saat build (SSG).
// - csr: false — tidak ada bundle JS klien yang dimuat sama sekali.
//   Interaksi (FAQ, menu HP) memakai <details> & checkbox hack (CSS murni),
//   sesuai kontrak PRD-v2 §5.1: "seluruh konten utama landing adalah HTML
//   statis hasil prerender (tanpa ketergantungan JS)".
export const prerender = true;
export const csr = false;
