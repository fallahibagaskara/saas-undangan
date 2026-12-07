package audit

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestComputeEntryHashDeterministicAndChained(t *testing.T) {
	uid := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	ev := Event{
		ActorUserID: &uid, Action: "auth.login.success", TargetType: "user",
		TargetID: uid.String(), IP: "192.0.2.1",
	}
	meta := []byte(`{"method":"email"}`)

	h1 := ComputeEntryHash("GENESIS", ev, meta)
	h2 := ComputeEntryHash("GENESIS", ev, meta)
	if h1 != h2 || len(h1) != 64 {
		t.Fatalf("hash tidak deterministik/hex-64: %q vs %q", h1, h2)
	}
	// Entri berikutnya memakai h1 sebagai prev -> hash berbeda (rantai).
	h3 := ComputeEntryHash(h1, ev, meta)
	if h3 == h1 {
		t.Fatal("hash rantai tidak berubah dengan prev berbeda")
	}
	// Mengubah isi event mengubah hash (tamper-evident).
	ev2 := ev
	ev2.Action = "auth.login.failed"
	if ComputeEntryHash("GENESIS", ev2, meta) == h1 {
		t.Fatal("hash tidak peka terhadap perubahan action")
	}
	// Actor nil (pra-login) tetap stabil.
	evNil := Event{Action: "auth.login.failed", TargetType: "email", TargetID: "a@b.id"}
	if got := ComputeEntryHash("GENESIS", evNil, []byte("{}")); len(got) != 64 {
		t.Fatalf("hash actor-nil tidak valid: %q", got)
	}
}

func TestCanonicalJSONStableAcrossDecode(t *testing.T) {
	// Simulasi perjalanan jsonb: marshal -> Postgres menormalisasi -> dekode
	// ulang. Bentuk kanonik harus identik sebelum & sesudah.
	orig := map[string]any{"z": "terakhir", "a": "pertama", "nested": map[string]any{"b": "2", "a": "1"}}
	c1 := CanonicalJSON(orig)

	raw, _ := json.Marshal(orig)
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	var back any
	if err := dec.Decode(&back); err != nil {
		t.Fatal(err)
	}
	c2 := CanonicalJSON(back)
	if string(c1) != string(c2) {
		t.Fatalf("kanonik tidak stabil: %s vs %s", c1, c2)
	}
	want := `{"a":"pertama","nested":{"a":"1","b":"2"},"z":"terakhir"}`
	if string(c1) != want {
		t.Fatalf("bentuk kanonik salah: %s", c1)
	}
	if got := string(CanonicalJSON(nil)); got != "null" {
		t.Fatalf("nil harus null, dapat %s", got)
	}
	if got := string(CanonicalJSON(map[string]any{})); got != "{}" {
		t.Fatalf("map kosong harus {}, dapat %s", got)
	}
}
