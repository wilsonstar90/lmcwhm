package webenv

import "testing"

func TestCloudflareLiteralDecoding(t *testing.T) {
	for _, tc := range []struct {
		source, syntax string
		regex          bool
		want           string
	}{
		{`^/api/\d+\.php$`, "plain", true, `^/api/\d+\.php$`},
		{`"a\"b"`, "cloudflare", false, `a"b`},
		{`"a\\b"`, "cloudflare", false, `a\b`},
		{`"^/api/\d+\.php$"`, "cloudflare", true, `^/api/\d+\.php$`},
		{`"\\"`, "cloudflare", true, `\\`},
		{`r"^/api/\d+\.php$"`, "cloudflare", true, `^/api/\d+\.php$`},
		{`r#"a"b"#`, "cloudflare", false, `a"b`},
		{`r##"a"#b"##`, "cloudflare", false, `a"#b`},
		{`r"#tag"`, "cloudflare", false, `#tag`},
	} {
		got, err := RuleValue(tc.source, tc.syntax, tc.regex)
		if err != nil || got != tc.want {
			t.Fatalf("literal %q: got %q err=%v want %q", tc.source, got, err, tc.want)
		}
	}
	for _, source := range []string{`not quoted`, `"a\d"`, `"a"b"`, `r#"not closed"`, `r"a"extra"`, `r##"a"##junk`, `"trailing\"`} {
		if _, err := RuleValue(source, "cloudflare", false); err == nil {
			t.Fatalf("invalid literal accepted: %q", source)
		}
	}
}
