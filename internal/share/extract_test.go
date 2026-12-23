package share

import "testing"

func TestExtractURL(t *testing.T) {
	tests := []struct {
		name   string
		fields []string
		want   string
		ok     bool
	}{
		{"tiktok text with link", []string{"", "Zobacz ten film! https://vm.tiktok.com/ZNdAbC123/ #przepis", ""}, "https://vm.tiktok.com/ZNdAbC123/", true},
		{"url field wins when first", []string{"https://example.com/a", "text https://example.com/b"}, "https://example.com/a", true},
		{"link in title only", []string{"", "", "Recipe https://www.instagram.com/p/DAbCdEf12Gh/"}, "https://www.instagram.com/p/DAbCdEf12Gh/", true},
		{"trailing full stop", []string{"See https://przepisy.example/przepis/zapiekanka."}, "https://przepisy.example/przepis/zapiekanka", true},
		{"trailing guillemet", []string{"«https://example.com/x»"}, "https://example.com/x", true},
		{"trailing curly quote", []string{"“https://example.com/x”"}, "https://example.com/x", true},
		{"parenthesis around link", []string{"(https://example.com/x)"}, "https://example.com/x", true},
		{"parenthesis inside link", []string{"https://en.wikipedia.org/wiki/Pierogi_(dish)"}, "https://en.wikipedia.org/wiki/Pierogi_(dish)", true},
		{"uppercase scheme and host", []string{"HTTPS://WWW.TIKTOK.COM/@a/video/1"}, "https://www.tiktok.com/@a/video/1", true},
		{"query string kept", []string{"https://www.tiktok.com/@a/video/1?_r=1&lang=pl"}, "https://www.tiktok.com/@a/video/1?_r=1&lang=pl", true},
		{"no link", []string{"just some text", ""}, "", false},
		{"other scheme ignored", []string{"javascript:alert(1) ftp://example.com"}, "", false},
		{"credentials rejected", []string{"https://user:pass@example.com/"}, "", false},
		{"empty", nil, "", false},
		{"too long", []string{"https://example.com/" + string(make([]byte, MaxURLLength))}, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ExtractURL(tt.fields...)
			if got != tt.want || ok != tt.ok {
				t.Errorf("ExtractURL(%q) = %q, %v; want %q, %v", tt.fields, got, ok, tt.want, tt.ok)
			}
		})
	}
}

func TestClean(t *testing.T) {
	for link, want := range map[string]string{
		"":                              "",
		"https://e.com/a?id=5&utm_x=1":  "https://e.com/a?id=5",
		"https://e.com/a?b=2&a=1#steps": "https://e.com/a?b=2&a=1",
		"https://www.tiktok.com/@a/video/1?_r=1&_t=x": "https://www.tiktok.com/@a/video/1",
		"https://www.instagram.com/p/X/?igsh=abc":     "https://www.instagram.com/p/X/",
		"https://tiktok.com.evil.example/a?x=1":       "https://tiktok.com.evil.example/a?x=1",
	} {
		if got := Clean(link); got != want {
			t.Errorf("Clean(%q) = %q, want %q", link, got, want)
		}
	}
}
