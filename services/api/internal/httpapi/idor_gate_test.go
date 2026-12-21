package httpapi

// Gerbang anti-IDOR sistematis (pra-launch, pasangan snapshot OpenAPI).
//
// Masalah yang ditutup: isolasi tenant selama ini dijaga per-fitur dan
// dites tersebar di flow test masing-masing sprint. Endpoint baru yang
// lupa cek kepemilikan bisa lolos tanpa ada test yang merah.
//
// Cara kerja gerbang ini, dua lapis:
//
//  1. TestIDORGateCoverage (tanpa DB, selalu jalan di CI): menginventarisasi
//     SEMUA operasi dari spec OpenAPI tergenerate. Operasi yang WAJIB punya
//     kasus lintas-tenant adalah operasi dengan parameter path {…} ATAU
//     body yang memuat properti *_id/*_ids (referensi sumber daya di body,
//     mis. media-reserve invitation_id, createInvitation order_id).
//     Operasi wajib tanpa kasus di idorCases() = test GAGAL menyebut
//     operationId-nya. Satu-satunya jalan keluar adalah idorAllowlist
//     dengan alasan tertulis — hanya untuk operasi yang memang bukan
//     sumber daya tenant (saat ini kosong: endpoint admin pun punya kasus,
//     tenant customer harus ditolak gerbang peran 403).
//
//  2. TestIDORGateCrossTenant (DB scratch, env SAAS_TEST_DSN_* seperti
//     flow test lain): tenant B yang login sah menyerang sumber daya
//     tenant A di setiap kasus. Penolakan harus PERSIS status yang
//     diharapkan (404 seragam untuk sumber daya tenant — tidak membocorkan
//     keberadaan; 403 untuk gerbang peran admin), body tidak boleh memuat
//     penanda data A, dan sesudah semua serangan data A diverifikasi
//     utuh (tidak ada mutasi yang lolos diam-diam).
//
// Menambah endpoint baru berparameter ID? Tambah satu entri di idorCases()
// (serangan B terhadap A + status penolakan yang diharapkan). Lupa =
// TestIDORGateCoverage merah di CI sebelum merge.
//
// Rute chi di luar OpenAPI (upload media multipart, publik slug,
// callback Duitku) tidak terinventarisasi spec; yang menyentuh sumber
// daya tenant didaftarkan manual sebagai kasus berawalan "chi:".

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/riverqueue/river"

	dbembed "github.com/fallahibagaskara/saas-undangan/services/api/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/audit"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/auth"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/blast"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/config"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/db/sqlc"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/duitku"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/jobs"
	"github.com/fallahibagaskara/saas-undangan/services/api/internal/payments"
)

// ---------- inventarisasi operasi dari spec ----------

type specOperation struct {
	ID          string
	Method      string
	Path        string
	PathParams  []string
	BodyIDProps []string
}

// needsIDORCase: operasi menyentuh sumber daya yang diidentifikasi klien
// (parameter path atau referensi *_id di body) sehingga kepemilikan
// wajib dibuktikan lintas-tenant.
func (op specOperation) needsIDORCase() bool {
	return len(op.PathParams) > 0 || len(op.BodyIDProps) > 0
}

var bodyIDPropRe = regexp.MustCompile(`(_ids?|Ids?|ID)$`)

// specOperations membaca spec OpenAPI tergenerate (sumber yang sama
// dengan snapshot docs/openapi.json) dan mendaftar semua operasinya.
func specOperations(t *testing.T) []specOperation {
	t.Helper()
	_, doc := currentOpenAPISpec(t)
	schemas, _ := doc["components"].(map[string]any)["schemas"].(map[string]any)
	paths, _ := doc["paths"].(map[string]any)

	var ops []specOperation
	for path, rawMethods := range paths {
		methods, _ := rawMethods.(map[string]any)
		for method, rawOp := range methods {
			if method == "parameters" {
				continue
			}
			opMap, _ := rawOp.(map[string]any)
			op := specOperation{
				ID:     fmt.Sprint(opMap["operationId"]),
				Method: strings.ToUpper(method),
				Path:   path,
			}
			if params, ok := opMap["parameters"].([]any); ok {
				for _, rawParam := range params {
					param, _ := rawParam.(map[string]any)
					if param["in"] == "path" {
						op.PathParams = append(op.PathParams, fmt.Sprint(param["name"]))
					}
				}
			}
			// Properti *_id di skema body (transitif lewat $ref/items).
			props := map[string]bool{}
			if rb, ok := opMap["requestBody"].(map[string]any); ok {
				if content, ok := rb["content"].(map[string]any); ok {
					if jsonContent, ok := content["application/json"].(map[string]any); ok {
						collectSchemaProps(jsonContent["schema"], schemas, props, 0)
					}
				}
			}
			for prop := range props {
				if bodyIDPropRe.MatchString(prop) {
					op.BodyIDProps = append(op.BodyIDProps, prop)
				}
			}
			sort.Strings(op.PathParams)
			sort.Strings(op.BodyIDProps)
			ops = append(ops, op)
		}
	}
	sort.Slice(ops, func(i, j int) bool { return ops[i].ID < ops[j].ID })
	return ops
}

func collectSchemaProps(schema any, schemas map[string]any, props map[string]bool, depth int) {
	if depth > 8 {
		return
	}
	m, ok := schema.(map[string]any)
	if !ok {
		return
	}
	if ref, ok := m["$ref"].(string); ok {
		name := ref[strings.LastIndex(ref, "/")+1:]
		collectSchemaProps(schemas[name], schemas, props, depth+1)
		return
	}
	if properties, ok := m["properties"].(map[string]any); ok {
		for name, sub := range properties {
			props[name] = true
			collectSchemaProps(sub, schemas, props, depth+1)
		}
	}
	collectSchemaProps(m["items"], schemas, props, depth+1)
	collectSchemaProps(m["additionalProperties"], schemas, props, depth+1)
	for _, key := range []string{"allOf", "anyOf", "oneOf"} {
		if subs, ok := m[key].([]any); ok {
			for _, sub := range subs {
				collectSchemaProps(sub, schemas, props, depth+1)
			}
		}
	}
}

// idorAllowlist: operationId -> alasan operasi ini TIDAK butuh kasus
// lintas-tenant. Hanya untuk operasi yang memang bukan sumber daya
// tenant. Saat ini KOSONG — endpoint admin tetap berkasus (customer
// ditolak 403), endpoint publik/usher tidak berparameter ID sehingga
// tidak masuk kewajiban inventarisasi.
var idorAllowlist = map[string]string{}

// ---------- kasus serangan lintas-tenant ----------

type idorFixture struct {
	t      *testing.T
	ownerA *flowClient
	ownerB *flowClient
	anon   *flowClient

	invA, slugA, orderA, userA string
	guestA, qrTokenA           string
	variantA, giftA, wishA     string
	blastA, mediaA             string
	usherTokenA, usherPINA     string
	dataA                      any // body PUT data A yang valid
	sectionsA                  any // body PUT sections A yang valid
	variantDataA               any
	variantSectionsA           any

	invB, guestB, qrTokenB, variantB string

	markers []string // penanda data A yang tidak boleh muncul di body penolakan
}

type idorCase struct {
	op   string // operationId, atau "chi:METHOD /path" untuk rute di luar spec
	want int    // status penolakan persis yang diharapkan
	run  func(f *idorFixture) (int, []byte)
}

// idorCases adalah tabel serangan tenant B -> sumber daya tenant A.
// Body serangan dibuat VALID (lolos validasi huma) agar yang diuji
// benar-benar gerbang kepemilikan, bukan validasi bentuk.
func idorCases() []idorCase {
	inv := func(f *idorFixture) string { return "/v1/invitations/" + f.invA }
	b := func(f *idorFixture, method, path string, body any) (int, []byte) {
		return f.ownerB.do(method, path, body)
	}
	return []idorCase{
		// --- undangan inti ---
		{op: "getInvitation", want: 404, run: func(f *idorFixture) (int, []byte) { return b(f, "GET", inv(f), nil) }},
		{op: "updateInvitationMeta", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "PUT", inv(f), map[string]any{"title": "Dibobol B", "slug": "dibobol-b-" + f.slugA})
		}},
		{op: "patchInvitationMeta", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "PATCH", inv(f), map[string]any{"title": "Dibobol B"})
		}},
		{op: "getInvitationData", want: 404, run: func(f *idorFixture) (int, []byte) { return b(f, "GET", inv(f)+"/data", nil) }},
		{op: "updateInvitationData", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "PUT", inv(f)+"/data", f.dataA)
		}},
		{op: "getInvitationSections", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "GET", inv(f)+"/sections", nil)
		}},
		{op: "updateInvitationSections", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "PUT", inv(f)+"/sections", f.sectionsA)
		}},
		{op: "publishInvitation", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/publish", map[string]any{})
		}},
		{op: "suspendInvitation", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/suspend", map[string]any{})
		}},
		{op: "unpublishInvitation", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/unpublish", map[string]any{})
		}},
		{op: "resumeInvitation", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/resume", map[string]any{})
		}},
		{op: "previewInvitation", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/preview", map[string]any{})
		}},
		{op: "listInvitationVersions", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "GET", inv(f)+"/versions", nil)
		}},
		{op: "rollbackInvitation", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/versions/1/rollback", map[string]any{})
		}},
		{op: "listInvitationMedia", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "GET", inv(f)+"/media", nil)
		}},

		// --- tamu, QR, check-in, PIN usher ---
		{op: "createGuest", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/guests", map[string]any{"name": "Tamu Selundupan B"})
		}},
		{op: "listGuests", want: 404, run: func(f *idorFixture) (int, []byte) { return b(f, "GET", inv(f)+"/guests", nil) }},
		{op: "importGuests", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/guests/import", map[string]any{"content": "nama\nSelundupan\n"})
		}},
		{op: "reissueGuestToken", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/guests/"+f.guestA+"/reissue", map[string]any{})
		}},
		{op: "generateGuestQR", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/guests/"+f.guestA+"/qr", nil)
		}},
		{op: "getGuestQR", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "GET", inv(f)+"/guests/"+f.guestA+"/qr", nil)
		}},
		{op: "assignGuestVariant", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/guests/"+f.guestA+"/variant", map[string]any{"variant_id": f.variantA})
		}},
		{op: "checkinGuest", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/checkin", map[string]any{"qr_token": f.qrTokenA})
		}},
		{op: "listCheckins", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "GET", inv(f)+"/checkins", nil)
		}},
		{op: "getUsherPINStatus", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "GET", inv(f)+"/usher-pin", nil)
		}},
		{op: "createUsherPIN", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/usher-pin", nil)
		}},
		{op: "disableUsherPIN", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "DELETE", inv(f)+"/usher-pin", nil)
		}},

		// --- RSVP, ucapan, gift registry ---
		{op: "listRSVPs", want: 404, run: func(f *idorFixture) (int, []byte) { return b(f, "GET", inv(f)+"/rsvps", nil) }},
		{op: "listWishes", want: 404, run: func(f *idorFixture) (int, []byte) { return b(f, "GET", inv(f)+"/wishes", nil) }},
		{op: "moderateWish", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/wishes/"+f.wishA+"/moderate", map[string]any{"visible": false})
		}},
		{op: "createGiftRegistryItem", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/gift-registry", map[string]any{"name": "Barang Selundupan B"})
		}},
		{op: "listGiftRegistryItems", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "GET", inv(f)+"/gift-registry", nil)
		}},
		{op: "updateGiftRegistryItem", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "PUT", inv(f)+"/gift-registry/"+f.giftA, map[string]any{"name": "Dibobol B"})
		}},
		{op: "deleteGiftRegistryItem", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "DELETE", inv(f)+"/gift-registry/"+f.giftA, nil)
		}},

		// --- varian (Split Invitation) ---
		{op: "createInvitationVariant", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/variants", map[string]any{"key": "selundupan", "name": "Selundupan B"})
		}},
		{op: "listInvitationVariants", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "GET", inv(f)+"/variants", nil)
		}},
		{op: "updateInvitationVariant", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "PUT", inv(f)+"/variants/"+f.variantA, map[string]any{"name": "Dibobol B", "is_default": false})
		}},
		{op: "deleteInvitationVariant", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "DELETE", inv(f)+"/variants/"+f.variantA, nil)
		}},
		{op: "getInvitationVariantSections", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "GET", inv(f)+"/variants/"+f.variantA+"/sections", nil)
		}},
		{op: "updateInvitationVariantSections", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "PUT", inv(f)+"/variants/"+f.variantA+"/sections", f.variantSectionsA)
		}},
		{op: "previewInvitationVariant", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/variants/"+f.variantA+"/preview", map[string]any{})
		}},
		{op: "getInvitationVariantData", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "GET", inv(f)+"/variants/"+f.variantA+"/data", nil)
		}},
		{op: "updateInvitationVariantData", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "PUT", inv(f)+"/variants/"+f.variantA+"/data", f.variantDataA)
		}},

		// --- WA Blast ---
		{op: "createBlast", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", inv(f)+"/blast", map[string]any{"category": "invitation", "language": "id"})
		}},
		{op: "listBlasts", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "GET", inv(f)+"/blasts", nil)
		}},
		{op: "getBlast", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "GET", inv(f)+"/blasts/"+f.blastA, nil)
		}},

		// --- referensi *_id di body (tanpa parameter path) ---
		{op: "createInvitation", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", "/v1/invitations", map[string]any{"order_id": f.orderA})
		}},
		{op: "media-reserve", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", "/v1/media", map[string]any{
				"invitation_id": f.invA, "content_type": "image/png", "size_bytes": 1024,
			})
		}},
		{op: "media-confirm", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", "/v1/media/"+f.mediaA+"/confirm", map[string]any{})
		}},

		// --- order ---
		{op: "get-order", want: 404, run: func(f *idorFixture) (int, []byte) {
			return b(f, "GET", "/v1/orders/"+f.orderA, nil)
		}},

		// --- admin: tenant customer harus ditolak gerbang peran ---
		{op: "admin-get-user", want: 403, run: func(f *idorFixture) (int, []byte) {
			return b(f, "GET", "/v1/admin/users/"+f.userA, nil)
		}},
		{op: "admin-wa-unsuspend", want: 403, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", "/v1/admin/users/"+f.userA+"/wa-unsuspend", map[string]any{})
		}},
		{op: "admin-request-order-action", want: 403, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", "/v1/admin/orders/"+f.orderA+"/request-action",
				map[string]any{"kind": "refund", "reason": "serangan B"})
		}},
		{op: "admin-decide-order-action", want: 403, run: func(f *idorFixture) (int, []byte) {
			return b(f, "POST", "/v1/admin/order-actions/"+uuid.NewString()+"/decide",
				map[string]any{"approve": true})
		}},

		// --- rute chi di luar OpenAPI yang menyentuh sumber daya tenant ---
		// Upload chi: aset tenant lain ditolak "aset tidak ditemukan"
		// dengan 400 (konvensi handler multipart existing, pesan sama
		// seperti aset yang memang tidak ada — bukan oracle keberadaan).
		{op: "chi:POST /v1/media/{id}/upload", want: 400, run: func(f *idorFixture) (int, []byte) {
			return f.ownerB.doMultipart("/v1/media/"+f.mediaA+"/upload", png1x1)
		}},
	}
}

// TestIDORGateCoverage: setiap operasi wajib (parameter path / *_id di
// body) harus berkasus atau ter-allowlist beralasan. Tanpa DB.
func TestIDORGateCoverage(t *testing.T) {
	ops := specOperations(t)
	byID := map[string]specOperation{}
	required := 0
	for _, op := range ops {
		byID[op.ID] = op
		if op.needsIDORCase() {
			required++
		}
	}

	covered := map[string]bool{}
	for _, c := range idorCases() {
		if covered[c.op] {
			t.Errorf("kasus IDOR duplikat untuk %q", c.op)
		}
		covered[c.op] = true
		if strings.HasPrefix(c.op, "chi:") {
			continue // rute chi manual, bukan dari spec
		}
		if _, ok := byID[c.op]; !ok {
			t.Errorf("kasus IDOR %q tidak ada di spec OpenAPI — operationId berubah/dihapus? Perbarui idorCases()", c.op)
		}
	}

	for opID, reason := range idorAllowlist {
		op, ok := byID[opID]
		if !ok {
			t.Errorf("allowlist IDOR basi: %q tidak ada di spec", opID)
			continue
		}
		if !op.needsIDORCase() {
			t.Errorf("allowlist IDOR basi: %q tidak lagi wajib berkasus, hapus dari allowlist", opID)
		}
		if strings.TrimSpace(reason) == "" {
			t.Errorf("allowlist IDOR %q tanpa alasan", opID)
		}
		if covered[opID] {
			t.Errorf("operasi %q berkasus DAN ter-allowlist — pilih satu", opID)
		}
	}

	var missing []string
	for _, op := range ops {
		if !op.needsIDORCase() || covered[op.ID] {
			continue
		}
		if _, ok := idorAllowlist[op.ID]; ok {
			continue
		}
		missing = append(missing, fmt.Sprintf("%s (%s %s, path params %v, body id %v)",
			op.ID, op.Method, op.Path, op.PathParams, op.BodyIDProps))
	}
	if len(missing) > 0 {
		t.Fatalf("%d operasi berparameter ID tanpa kasus IDOR lintas-tenant:\n  %s\n"+
			"Tambah kasus serangan B->A di idorCases() (idor_gate_test.go), "+
			"atau allowlist beralasan bila memang bukan sumber daya tenant.",
			len(missing), strings.Join(missing, "\n  "))
	}
	t.Logf("inventarisasi OpenAPI: %d operasi, %d wajib kasus IDOR, %d berkasus, %d allowlist",
		len(ops), required, len(covered), len(idorAllowlist))
}

// ---------- eksekusi serangan lintas-tenant (DB scratch) ----------

// stripSectionIDs mengubah respons GET sections ({items:[{id,position,
// type,variant,enabled,config}]}) menjadi body PUT yang valid: skema
// PUT menolak properti id/position (422) sebelum gerbang kepemilikan,
// jadi keduanya harus dibuang agar serangan benar-benar menguji IDOR.
func stripSectionIDs(getResp any) []any {
	items, _ := getResp.(map[string]any)["items"].([]any)
	out := make([]any, 0, len(items))
	for _, item := range items {
		m, _ := item.(map[string]any)
		clean := map[string]any{}
		for k, v := range m {
			if k == "id" || k == "position" {
				continue
			}
			clean[k] = v
		}
		out = append(out, clean)
	}
	return out
}

// runAttack menjalankan satu kasus; 429 dari rate limiter umum
// (20/dtk burst 60 per IP, semua serangan dari IP test yang sama)
// diulang setelah jeda — request 429 ditolak sebelum handler, jadi
// pengulangan tidak mengubah makna serangan.
func runAttack(c idorCase, f *idorFixture) (int, []byte) {
	for attempt := 0; ; attempt++ {
		st, body := c.run(f)
		if st != 429 || attempt >= 40 {
			return st, body
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// doRetry seperti flowClient.do tetapi mengulang saat kena rate
// limiter umum 429 (lihat runAttack).
func (c *flowClient) doRetry(method, path string, body any) (int, []byte) {
	for attempt := 0; ; attempt++ {
		st, respBody := c.do(method, path, body)
		if st != 429 || attempt >= 40 {
			return st, respBody
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func doBearerRetry(t *testing.T, c *flowClient, method, path, token string, body any) (int, []byte) {
	t.Helper()
	for attempt := 0; ; attempt++ {
		st, respBody := doBearer(t, c, method, path, token, body)
		if st != 429 || attempt >= 40 {
			return st, respBody
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func TestIDORGateCrossTenant(t *testing.T) {
	migDSN := os.Getenv("SAAS_TEST_DSN_MIGRATE")
	apiDSN := os.Getenv("SAAS_TEST_DSN_API")
	workerDSN := os.Getenv("SAAS_TEST_DSN_WORKER")
	if migDSN == "" || apiDSN == "" || workerDSN == "" {
		t.Skip("SAAS_TEST_DSN_MIGRATE / SAAS_TEST_DSN_API / SAAS_TEST_DSN_WORKER tidak diisi — lewati gerbang IDOR DB")
	}
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	migPool, err := db.NewPool(ctx, migDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer migPool.Close()
	goose.SetBaseFS(dbembed.MigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	sqlDB := stdlib.OpenDBFromPool(migPool)
	if err := goose.UpContext(ctx, sqlDB, "migrations"); err != nil {
		t.Fatalf("goose up: %v", err)
	}
	_ = sqlDB.Close()
	if err := jobs.Migrate(ctx, migPool); err != nil {
		t.Fatalf("river migrate: %v", err)
	}
	apiPool, err := db.NewPool(ctx, apiDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer apiPool.Close()
	workerPool, err := db.NewPool(ctx, workerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer workerPool.Close()

	fake := &fakeDuitku{}
	fakeSrv := httptest.NewServer(fake)
	defer fakeSrv.Close()
	dc := duitku.NewClient(fakeSrv.URL, testMerchantCode, testMerchantKey, nil)
	auditW := audit.New(apiPool, logger)
	sysAuditW := audit.New(workerPool, logger)
	paySvc := payments.NewService(apiPool, workerPool, dc, auditW, sysAuditW, logger,
		"https://contoh.invalid/callback", "https://contoh.invalid/kembali")

	cfg := config.Config{
		Mode: "api", Env: "development",
		SessionCookieName: "__Host-sid",
		SessionTTL:        30 * 24 * time.Hour,
		OTPPepper:         "pepper-khusus-idor-test-1234567890",
		RateAuthPerSec:    10000, RateAuthBurst: 10000,
		StorageDriver:   "local",
		StorageLocalDir: t.TempDir(),
		PublicBaseURL:   "https://contoh.invalid",
	}
	prov := &captureTemplateProvider{}
	insertClient, err := jobs.NewInsertClient(apiPool)
	if err != nil {
		t.Fatal(err)
	}
	blastAPI := &blast.Service{
		Pool: apiPool, SystemPool: workerPool, Provider: prov,
		Logger: logger, Audit: auditW, BaseURL: cfg.PublicBaseURL,
		Enqueue: func(ctx context.Context, recipientID uuid.UUID) error {
			_, err := insertClient.Insert(ctx, jobs.WASendArgs{MessageID: recipientID},
				&river.InsertOpts{Queue: "wa", MaxAttempts: 5})
			return err
		},
	}
	otpSvc := auth.NewOTPService(sqlc.New(apiPool), &captureWA{}, cfg.OTPPepper, auditW)
	handler := New(cfg, apiPool, Deps{
		OTP: otpSvc, Mail: &captureMail{}, Audit: auditW,
		Payments: paySvc, SystemPool: workerPool, Blast: blastAPI,
	}, logger)
	ts := httptest.NewTLSServer(handler)
	defer ts.Close()

	fx := &payFixture{t: t, ts: ts, migPool: migPool, apiPool: apiPool, workerPool: workerPool, fake: fake, paySvc: paySvc, ctx: ctx}
	runTag := time.Now().Format("20060102150405") + fmt.Sprintf("%06d", time.Now().UnixNano()%1_000_000)
	phoneRun := int(time.Now().UnixNano() % 1_000_000)
	phone := func(seq int) string { return fmt.Sprintf("+62813%06d%03d", phoneRun, seq) }

	paidInvitation := func(c *flowClient, email string) (invID, slug, orderID string) {
		fx.register(c, email)
		ord := fx.createOrder(c, "tingkat-2")
		fake.setStatus(ord.publicCode, "00", ord.amount)
		st, body := fx.postForm("/v1/payments/callback",
			fx.callbackForm(ord.publicCode, fmt.Sprintf("%d", ord.amount), "00", "REF-"+ord.publicCode))
		expect(t, st, 200, "callback lunas", body)
		st, body = c.do("GET", "/v1/invitations", nil)
		expect(t, st, 200, "list invitations", body)
		var list struct {
			Items []struct {
				ID   string `json:"id"`
				Slug string `json:"slug"`
			} `json:"items"`
		}
		if err := json.Unmarshal(body, &list); err != nil || len(list.Items) != 1 {
			t.Fatalf("list invitations tidak valid: %v (%s)", err, body)
		}
		return list.Items[0].ID, list.Items[0].Slug, ord.id
	}
	createGuestQR := func(c *flowClient, invID, name, ph string) (string, string) {
		st, body := c.do("POST", "/v1/invitations/"+invID+"/guests", map[string]any{"name": name, "phone": ph})
		expect(t, st, 200, "buat tamu "+name, body)
		var g struct {
			GuestID string `json:"guest_id"`
		}
		if err := json.Unmarshal(body, &g); err != nil || g.GuestID == "" {
			t.Fatalf("respons tamu tidak valid: %v (%s)", err, body)
		}
		st, body = c.do("POST", "/v1/invitations/"+invID+"/guests/"+g.GuestID+"/qr", nil)
		expect(t, st, 200, "QR "+name, body)
		var qr struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(body, &qr); err != nil || qr.Token == "" {
			t.Fatalf("token QR tidak valid: %v (%s)", err, body)
		}
		return g.GuestID, qr.Token
	}
	createVariant := func(c *flowClient, invID, key, name string) string {
		st, body := c.do("POST", "/v1/invitations/"+invID+"/variants", map[string]any{"key": key, "name": name})
		expect(t, st, 200, "buat varian "+key, body)
		var out struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(body, &out); err != nil || out.ID == "" {
			t.Fatalf("respons varian tidak valid: %v (%s)", err, body)
		}
		return out.ID
	}
	getAny := func(c *flowClient, path string) any {
		st, body := c.do("GET", path, nil)
		expect(t, st, 200, "GET "+path, body)
		var out any
		if err := json.Unmarshal(body, &out); err != nil {
			t.Fatalf("GET %s bukan JSON: %v (%s)", path, err, body)
		}
		return out
	}

	// ---------- tenant A + seluruh sumber dayanya ----------
	f := &idorFixture{t: t}
	f.ownerA = newFlowClient(t, ts)
	emailA := "idor-a-" + runTag + "@qa.id"
	f.invA, f.slugA, f.orderA = paidInvitation(f.ownerA, emailA)
	if err := migPool.QueryRow(ctx, "SELECT id FROM users WHERE email = $1", emailA).Scan(&f.userA); err != nil {
		t.Fatal(err)
	}
	guestNameA := "TamuRahasiaA-" + runTag
	f.guestA, f.qrTokenA = createGuestQR(f.ownerA, f.invA, guestNameA, phone(1))
	f.variantA = createVariant(f.ownerA, f.invA, "keluarga", "Keluarga A")

	st, body := f.ownerA.do("PUT", "/v1/invitations/"+f.invA+"/data", map[string]any{
		"themeSlug": "arunika", "motionPreset": "lembut",
		"brideName": "RahasiaA", "groomName": "PasanganA",
		"closingText": "Penutup rahasia A.",
	})
	expect(t, st, 200, "put data A", body)
	f.dataA = getAny(f.ownerA, "/v1/invitations/"+f.invA+"/data")
	f.sectionsA = map[string]any{"sections": stripSectionIDs(getAny(f.ownerA, "/v1/invitations/"+f.invA+"/sections"))}
	st, body = f.ownerA.do("PUT", "/v1/invitations/"+f.invA+"/variants/"+f.variantA+"/data",
		map[string]any{"closingText": "Penutup varian A."})
	expect(t, st, 200, "put data varian A", body)
	f.variantDataA = getAny(f.ownerA, "/v1/invitations/"+f.invA+"/variants/"+f.variantA+"/data")
	f.variantSectionsA = map[string]any{"sections": stripSectionIDs(getAny(f.ownerA, "/v1/invitations/"+f.invA+"/variants/"+f.variantA+"/sections"))}

	giftNameA := "HadiahRahasiaA-" + runTag
	st, body = f.ownerA.do("POST", "/v1/invitations/"+f.invA+"/gift-registry", map[string]any{"name": giftNameA})
	expect(t, st, 200, "buat gift A", body)
	var giftOut struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(body, &giftOut); err != nil || giftOut.ID == "" {
		t.Fatalf("respons gift tidak valid: %v (%s)", err, body)
	}
	f.giftA = giftOut.ID

	wishMsgA := "UcapanRahasiaA-" + runTag
	if err := migPool.QueryRow(ctx,
		"INSERT INTO wishes (invitation_id, name, message) VALUES ($1, $2, $3) RETURNING id",
		f.invA, "Pengucap A", wishMsgA).Scan(&f.wishA); err != nil {
		t.Fatal(err)
	}

	st, body = f.ownerA.do("POST", "/v1/invitations/"+f.invA+"/blast", map[string]any{
		"category": "invitation", "language": "id", "guest_ids": []string{f.guestA},
	})
	expect(t, st, 200, "blast A", body)
	var blastOut struct {
		Blast struct {
			ID string `json:"id"`
		} `json:"blast"`
	}
	if err := json.Unmarshal(body, &blastOut); err != nil || blastOut.Blast.ID == "" {
		t.Fatalf("respons blast tidak valid: %v (%s)", err, body)
	}
	f.blastA = blastOut.Blast.ID

	st, body = f.ownerA.do("POST", "/v1/media", map[string]any{
		"invitation_id": f.invA, "content_type": "image/png", "size_bytes": len(png1x1),
	})
	expect(t, st, 200, "reserve media A", body)
	var reserveOut struct {
		AssetID string `json:"asset_id"`
	}
	if err := json.Unmarshal(body, &reserveOut); err != nil || reserveOut.AssetID == "" {
		t.Fatalf("respons reserve tidak valid: %v (%s)", err, body)
	}
	f.mediaA = reserveOut.AssetID

	st, body = f.ownerA.do("POST", "/v1/invitations/"+f.invA+"/usher-pin", nil)
	expect(t, st, 200, "buat PIN usher A", body)
	var pinOut struct {
		PIN string `json:"pin"`
	}
	if err := json.Unmarshal(body, &pinOut); err != nil || pinOut.PIN == "" {
		t.Fatalf("respons PIN tidak valid: %v (%s)", err, body)
	}
	f.usherPINA = pinOut.PIN
	f.anon = newFlowClient(t, ts)
	st, body = f.anon.do("POST", "/v1/usher/login", map[string]any{"slug": f.slugA, "pin": f.usherPINA})
	expect(t, st, 200, "login usher A", body)
	var usherOut struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(body, &usherOut); err != nil || usherOut.Token == "" {
		t.Fatalf("respons login usher tidak valid: %v (%s)", err, body)
	}
	f.usherTokenA = usherOut.Token

	// ---------- tenant B (penyerang sah, punya sumber daya sendiri) ----------
	f.ownerB = newFlowClient(t, ts)
	f.invB, _, _ = paidInvitation(f.ownerB, "idor-b-"+runTag+"@qa.id")
	f.guestB, f.qrTokenB = createGuestQR(f.ownerB, f.invB, "Tamu B", phone(2))
	f.variantB = createVariant(f.ownerB, f.invB, "keluarga", "Keluarga B")

	f.markers = []string{f.slugA, guestNameA, giftNameA, wishMsgA, f.usherPINA, "RahasiaA"}

	// Kebersihan antar-test: blast A mengantrekan job wa_send tetapi
	// test ini tidak menjalankan worker — job sisa akan diproses worker
	// test blast pada run berikutnya di DB yang sama dan mengotori
	// hitungan provider-nya. Hapus job milik blast undangan A.
	defer func() {
		_, err := migPool.Exec(ctx, `DELETE FROM river_job
			WHERE kind = 'wa_send'
			  AND (args->>'message_id')::uuid IN (
			    SELECT r.id FROM wa_blast_recipients r
			    JOIN wa_blasts b ON b.id = r.blast_id
			    WHERE b.invitation_id = $1)`, f.invA)
		if err != nil {
			t.Errorf("bersihkan job wa_send sisa IDOR: %v", err)
		}
	}()

	// ---------- jalankan semua kasus serangan ----------
	for _, c := range idorCases() {
		t.Run(c.op, func(t *testing.T) {
			st, body := runAttack(c, f)
			if st != c.want {
				t.Errorf("serangan B->A %s: status %d, harap penolakan %d; body: %s", c.op, st, c.want, body)
			}
			for _, marker := range f.markers {
				if strings.Contains(string(body), marker) {
					t.Errorf("serangan B->A %s: body penolakan membocorkan penanda A %q: %s", c.op, marker, body)
				}
			}
		})
	}

	// ---------- kasus ekstra di luar kewajiban inventarisasi ----------
	// Daftar milik B tidak boleh memuat sumber daya A.
	st, body = f.ownerB.doRetry("GET", "/v1/invitations", nil)
	expect(t, st, 200, "list undangan B", body)
	if strings.Contains(string(body), f.invA) || strings.Contains(string(body), f.slugA) {
		t.Errorf("list undangan B membocorkan undangan A: %s", body)
	}
	st, body = f.ownerB.doRetry("GET", "/v1/orders", nil)
	expect(t, st, 200, "list order B", body)
	if strings.Contains(string(body), f.orderA) {
		t.Errorf("list order B membocorkan order A: %s", body)
	}
	// Endpoint admin tanpa parameter ID: customer tetap ditolak peran.
	for _, path := range []string{"/v1/admin/users", "/v1/admin/audit-logs", "/v1/admin/stats", "/v1/admin/order-actions"} {
		st, body = f.ownerB.doRetry("GET", path, nil)
		if st != 403 {
			t.Errorf("customer GET %s: status %d, harap 403; body: %s", path, st, body)
		}
	}
	// Token usher A tidak bisa check-in tamu B, dan daftar kehadirannya
	// hanya undangan A.
	st, body = doBearerRetry(t, f.anon, "POST", "/v1/usher/checkin", f.usherTokenA,
		map[string]any{"qr_token": f.qrTokenB})
	if st != 404 {
		t.Errorf("usher A check-in tamu B: status %d, harap 404; body: %s", st, body)
	}
	st, body = doBearerRetry(t, f.anon, "GET", "/v1/usher/checkins", f.usherTokenA, nil)
	expect(t, st, 200, "usher A daftar kehadiran", body)
	if strings.Contains(string(body), "Tamu B") {
		t.Errorf("daftar kehadiran usher A membocorkan tamu B: %s", body)
	}
	// Token usher bukan sesi owner.
	st, body = doBearerRetry(t, f.anon, "GET", "/v1/invitations/"+f.invA, f.usherTokenA, nil)
	if st != 401 {
		t.Errorf("token usher di endpoint owner: status %d, harap 401; body: %s", st, body)
	}
	// Referensi body lintas-tenant dari dalam undangan sendiri:
	// A menugaskan varian milik B ke tamu A harus ditolak.
	st, body = f.ownerA.doRetry("POST", "/v1/invitations/"+f.invA+"/guests/"+f.guestA+"/variant",
		map[string]any{"variant_id": f.variantB})
	if st < 400 {
		t.Errorf("assign varian B ke tamu A: status %d, harap penolakan; body: %s", st, body)
	}
	// A blast dengan guest_ids tamu B: tamu B tidak boleh terkirim.
	sendsBefore := prov.count()
	st, body = f.ownerA.doRetry("POST", "/v1/invitations/"+f.invA+"/blast", map[string]any{
		"category": "rsvp_reminder", "language": "id", "guest_ids": []string{f.guestB},
	})
	if st == 200 {
		for _, to := range prov.phones()[sendsBefore:] {
			if to == phone(2) {
				t.Errorf("blast A dengan guest_ids tamu B mengirim ke nomor B")
			}
		}
		if strings.Contains(string(body), phone(2)) {
			t.Errorf("respons blast A membocorkan nomor tamu B: %s", body)
		}
	}

	// ---------- data A utuh sesudah semua serangan ----------
	st, body = f.ownerA.doRetry("GET", "/v1/invitations/"+f.invA, nil)
	expect(t, st, 200, "A baca undangannya sesudah serangan", body)
	if !strings.Contains(string(body), f.slugA) || strings.Contains(string(body), "Dibobol") {
		t.Errorf("undangan A berubah oleh serangan B: %s", body)
	}
	var guestCount, checkedIn, blastCount int64
	var giftName, variantName string
	var wishHidden bool
	var mediaStatus string
	queries := []struct {
		sql  string
		dest any
	}{
		{"SELECT count(*) FROM guests WHERE invitation_id = $1", &guestCount},
		{"SELECT count(*) FROM guests WHERE invitation_id = $1 AND checked_in_at IS NOT NULL", &checkedIn},
		{"SELECT count(*) FROM wa_blasts WHERE invitation_id = $1", &blastCount},
	}
	for _, q := range queries {
		if err := migPool.QueryRow(ctx, q.sql, f.invA).Scan(q.dest); err != nil {
			t.Fatal(err)
		}
	}
	if guestCount != 1 {
		t.Errorf("tamu A harus tetap 1, dapat %d (createGuest/import B lolos?)", guestCount)
	}
	if checkedIn != 0 {
		t.Errorf("tamu A tidak boleh ter-check-in oleh B/usher, dapat %d", checkedIn)
	}
	if blastCount > 2 {
		t.Errorf("blast A bertambah oleh serangan B: %d", blastCount)
	}
	if err := migPool.QueryRow(ctx, "SELECT name FROM gift_registry_items WHERE id = $1", f.giftA).Scan(&giftName); err != nil {
		t.Fatal(err)
	}
	if giftName != giftNameA {
		t.Errorf("gift A berubah: %q", giftName)
	}
	if err := migPool.QueryRow(ctx, "SELECT name FROM invitation_variants WHERE id = $1", f.variantA).Scan(&variantName); err != nil {
		t.Fatal(err)
	}
	if variantName != "Keluarga A" {
		t.Errorf("varian A berubah: %q", variantName)
	}
	if err := migPool.QueryRow(ctx, "SELECT is_hidden FROM wishes WHERE id = $1", f.wishA).Scan(&wishHidden); err != nil {
		t.Fatal(err)
	}
	if wishHidden {
		t.Errorf("ucapan A tersembunyi oleh moderasi B")
	}
	if err := migPool.QueryRow(ctx, "SELECT status FROM media_assets WHERE id = $1", f.mediaA).Scan(&mediaStatus); err != nil {
		t.Fatal(err)
	}
	if mediaStatus == "ready" {
		t.Errorf("media A terkonfirmasi oleh B (status ready)")
	}
	// PIN usher A masih aktif dan sesi usher lama masih sah
	// (create/disable PIN oleh B tidak boleh menggugurkannya).
	st, body = doBearerRetry(t, f.anon, "GET", "/v1/usher/me", f.usherTokenA, nil)
	expect(t, st, 200, "sesi usher A sesudah serangan PIN B", body)
}
