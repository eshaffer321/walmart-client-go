package cookies

import (
	"maps"
	"strings"
	"testing"
)

func FuzzParseCurl(f *testing.F) {
	seeds := []string{
		"",
		"curl 'https://www.walmart.com/orchestra/orders/graphql/getOrder/0d0e73dcfbe4c7a4cb6c8ce929e5b9a8b3e731e4bac81969eed76dbdab28b0d2?variables=%7B%7D' \\\n" +
			"  -H 'user-agent: Mozilla/5.0 Chrome/149.0.0.0' \\\n" +
			"  -H 'sec-ch-ua: \"Chromium\";v=\"149\"' \\\n" +
			"  -H 'x-o-platform-version: usweb-1.284.0-test' \\\n" +
			"  -H 'cookie: CID=abc; SPID=xyz; auth=token'",
		"curl 'https://example.com' \\\n" +
			"  -b 'cookie1=value1; cookie2=value2' \\\n" +
			"  --cookie 'cookie3=value3'",
		"curl 'https://www.walmart.com' --header 'User-Agent: Test' -H 'Cookie: CID=1; SPID=2' -b 'CID=3; empty=; =novalue; malformed'",
		"curl 'https://example.com' -H 'NoColonHere' -H ': value' -H '  X-Custom-Header  :  val  '",
		"curl 'https://example.com -H 'user-agent: missing-quote",
		"curl 'https://example.com' -b '' --cookie ' ; a=1=2; b = c ; '",
		"curl --compressed -X POST 'https://example.com/a?b=1' \\\n  -H 'Accept: application/json'",
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, input string) {
		capture := ParseCurl(input)

		if capture.Headers == nil {
			t.Fatalf("ParseCurl(%q) returned nil Headers map", input)
		}
		if capture.Cookies == nil {
			t.Fatalf("ParseCurl(%q) returned nil Cookies map", input)
		}
		if _, hasCookieHeader := capture.Headers["cookie"]; hasCookieHeader {
			t.Fatalf("ParseCurl(%q) leaked cookie header into Headers", input)
		}

		for name := range capture.Headers {
			if strings.ToLower(name) != name {
				t.Fatalf("ParseCurl(%q) returned non-lowercase header key %q", input, name)
			}
			if strings.TrimSpace(name) != name {
				t.Fatalf("ParseCurl(%q) returned untrimmed header key %q", input, name)
			}
		}

		for name := range capture.Cookies {
			if name == "" {
				t.Fatalf("ParseCurl(%q) returned empty cookie name", input)
			}
			if strings.TrimSpace(name) != name {
				t.Fatalf("ParseCurl(%q) returned untrimmed cookie name %q", input, name)
			}
		}

		extracted := ExtractFromCurl(input)
		if extracted == nil {
			t.Fatalf("ExtractFromCurl(%q) returned nil map", input)
		}
		if !maps.Equal(extracted, capture.Cookies) {
			t.Fatalf("ExtractFromCurl(%q) = %v, want %v", input, extracted, capture.Cookies)
		}
	})
}
