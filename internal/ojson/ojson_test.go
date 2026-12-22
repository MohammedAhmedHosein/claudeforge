package ojson

import (
	"testing"
)

const settings = `{
  "cleanupPeriodDays": 36500,
  "permissions": {
    "allow": [
      "Bash(git checkout *)",
      "Bash(psql -d app -c \"SELECT version\\(\\);\")"
    ]
  },
  "theme": "dark",
  "enabledPlugins": {
    "figma@claude-plugins-official": true
  },
  "autoMode": {
    "environment": [
      "**Trusted**: <api.example.com> & co — ünïcode"
    ]
  },
  "empty": {},
  "list": [],
  "ratio": 0.005,
  "nothing": null
}
`

func TestRoundTripKeepsTheDocumentByteForByte(t *testing.T) {
	v, err := Parse([]byte(settings))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != settings {
		t.Fatalf("round trip changed the document:\n%s", out)
	}
}

func TestSetAppendsAndDeleteRemovesInPlace(t *testing.T) {
	v, _ := Parse([]byte(`{"b": 1, "a": 2, "c": 3}`))
	o := v.(*Object)
	o.Set("a", "x")
	o.Set("d", true)
	o.Delete("b")
	out, _ := Marshal(o)
	want := "{\n  \"a\": \"x\",\n  \"c\": 3,\n  \"d\": true\n}\n"
	if string(out) != want {
		t.Fatalf("got %q", out)
	}
}

func TestRejectsBrokenAndDuplicateDocuments(t *testing.T) {
	for _, doc := range []string{`{"a": 1,}`, `{"a": 1} {}`, `{"a": 1, "a": 2}`, ``} {
		if _, err := Parse([]byte(doc)); err == nil {
			t.Errorf("accepted %q", doc)
		}
	}
}

func TestEqualIgnoresKeyOrder(t *testing.T) {
	a, _ := Parse([]byte(`{"x": [1, {"p": 1, "q": 2}], "y": "z"}`))
	b, _ := Parse([]byte(`{"y": "z", "x": [1, {"q": 2, "p": 1}]}`))
	c, _ := Parse([]byte(`{"y": "z", "x": [{"q": 2, "p": 1}, 1]}`))
	if !Equal(a, b) || Equal(a, c) {
		t.Fatal("Equal is wrong")
	}
}
