package single

import (
	"testing"

	"github.com/eqms/ctop/redact"
)

func TestEnvSetMasksSecretContainingSemicolon(t *testing.T) {
	w := NewEnv()
	w.Set(redact.JoinEnv([]string{"API_TOKEN=abc;tail=def", "LANG=C.UTF-8"}))

	want := map[string]string{"API_TOKEN": redact.Redacted, "LANG": "C.UTF-8"}
	if len(w.data) != len(want) {
		t.Fatalf("data = %v, want %v", w.data, want)
	}
	for k, v := range want {
		if w.data[k] != v {
			t.Errorf("data[%q] = %q, want %q", k, w.data[k], v)
		}
	}
}
