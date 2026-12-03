package iclouddrive

import "testing"

func TestParseCookieInput(t *testing.T) {
	raw := `X-APPLE-WEBAUTH-USER=AAAA; X-APPLE-WEBAUTH-TOKEN=BBBB; X-APPLE-DS-WEB-SESSION-TOKEN=CCCC`
	got := parseCookieInput(raw)
	if len(got) != 3 {
		t.Fatalf("raw header: got %d cookies", len(got))
	}

	curl := `curl 'https://www.icloud.com/iclouddrive/' \
  -H 'accept: */*' \
  -H 'cookie: X-APPLE-WEBAUTH-USER=AAAA; X-APPLE-WEBAUTH-TOKEN=BBBB' \
  -H 'user-agent: Mozilla/5.0'`
	got = parseCookieInput(curl)
	if len(got) != 2 {
		t.Fatalf("curl: got %d cookies", len(got))
	}
	if got[0].Name != "X-APPLE-WEBAUTH-USER" || got[0].Value != "AAAA" {
		t.Fatalf("curl: wrong cookie %+v", got[0])
	}

	bFlag := `curl -b 'a=1; b=2' https://www.icloud.com/`
	got = parseCookieInput(bFlag)
	if len(got) != 2 {
		t.Fatalf("curl -b: got %d cookies", len(got))
	}

	cmd := `curl "https://www.icloud.com/iclouddrive/" -H "cookie: a=1; b=2" -H "user-agent: Mozilla/5.0"`
	got = parseCookieInput(cmd)
	if len(got) != 2 {
		t.Fatalf("curl cmd: got %d cookies", len(got))
	}
}
