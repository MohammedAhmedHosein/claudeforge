package secrets

import (
	"strings"
	"testing"
)

func TestContains(t *testing.T) {
	key := "AK" + "IA" + "QWERTYUIOPASDFGH"
	for _, s := range []string{"k = '" + key + "'", "ghp_" + strings.Repeat("a1", 18), "sk-ant-" + strings.Repeat("x", 45)} {
		if !Contains(s) {
			t.Errorf("missed %q", s)
		}
	}
	for _, s := range []string{"AKIAIOSFODNN7EXAMPLE", "password = os.environ['PW']", "sk-short"} {
		if Contains(s) {
			t.Errorf("flagged %q", s)
		}
	}
}

func TestRedact(t *testing.T) {
	in := "DATABASE_URL=postgres://app:hunter22@db:5432/app and Authorization: Bearer abcdefghijklmnopqrstuvwxyz123 password=supersecret ghp_" + strings.Repeat("Z9", 18)
	out := Redact(in)
	for _, leaked := range []string{"hunter22", "abcdefghijklmnopqrstuvwxyz123", "supersecret", strings.Repeat("Z9", 18)} {
		if strings.Contains(out, leaked) {
			t.Errorf("%q survived: %s", leaked, out)
		}
	}
	if !strings.Contains(out, "postgres://app:[REDACTED]@db") {
		t.Errorf("connection string shape lost: %s", out)
	}
}
