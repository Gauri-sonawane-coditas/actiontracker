package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"actiontrack/internal/core/errs"
)

func write(t *testing.T, body string) string {
	p := filepath.Join(t.TempDir(), "config.json")
	os.WriteFile(p, []byte(body), 0o644)
	return p
}

func TestPrecedence(t *testing.T) { // TC-CORE-47
	get := func(k string) string {
		if k == "ACTIONTRACK_CONFIG" {
			return "b.json"
		}
		return ""
	}
	if p, ex := ResolvePath("a.json", get); p != "a.json" || !ex {
		t.Error("flag wins")
	}
	if p, ex := ResolvePath("", get); p != "b.json" || !ex {
		t.Error("env next")
	}
}

func TestDefaultsWhenMissing(t *testing.T) { // TC-CORE-48
	c, err := Load(filepath.Join(t.TempDir(), "nope.json"), false)
	if err != nil || c.IngestMaxFileBytes != 5*1024*1024 || c.EmailAddressTemplate != DefaultAddressTemplate {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestExplicitMissing(t *testing.T) { // TC-CORE-49
	_, err := Load("nope.json", true)
	if err == nil || errs.ExitCode(err) != 2 || !strings.Contains(err.Error(), "nope.json") {
		t.Errorf("%v", err)
	}
}

func TestUnknownKeyAndWrongType(t *testing.T) { // TC-CORE-50, 51
	_, err := Load(write(t, `{"email": {"domian": "x"}}`), true)
	if err == nil || errs.ExitCode(err) != 2 || !strings.Contains(err.Error(), "email.domian") {
		t.Errorf("unknown key: %v", err)
	}
	_, err = Load(write(t, `{"ingest": {"max_file_bytes": "big"}}`), true)
	if err == nil || !strings.Contains(err.Error(), "ingest.max_file_bytes") {
		t.Errorf("wrong type: %v", err)
	}
	_, err = Load(write(t, `{"bogus": 1}`), true)
	if err == nil || !strings.Contains(err.Error(), "bogus") {
		t.Errorf("top-level unknown: %v", err)
	}
	if _, err = Load(write(t, `not json`), true); err == nil {
		t.Error("invalid JSON must fail")
	}
}

func TestAllKeys(t *testing.T) { // TC-CORE-52
	c, err := Load(write(t, `{"email":{"domain":"example.com","address_template":"{last}.{first}@{domain}",
	  "overrides":{"Priya Nair":"pn@x.io"},"body_template":"t.txt"},"ingest":{"max_file_bytes":1000}}`), true)
	if err != nil {
		t.Fatal(err)
	}
	if c.EmailDomain != "example.com" || c.EmailAddressTemplate != "{last}.{first}@{domain}" ||
		c.EmailOverrides["Priya Nair"] != "pn@x.io" || c.EmailBodyTemplate != "t.txt" || c.IngestMaxFileBytes != 1000 {
		t.Errorf("%+v", c)
	}
}
