package wechatmp

import (
	"crypto/sha1"
	"encoding/hex"
	"sort"
	"strings"
	"testing"
)

func sign(token, ts, nonce string) string {
	p := []string{token, ts, nonce}
	sort.Strings(p)
	sum := sha1.Sum([]byte(strings.Join(p, "")))
	return hex.EncodeToString(sum[:])
}

func TestValidSignature(t *testing.T) {
	good := sign("tok", "1700000000", "n1")
	if !ValidSignature("tok", good, "1700000000", "n1") || !ValidSignature("tok", strings.ToUpper(good), "1700000000", "n1") {
		t.Fatal("good signature refused")
	}
	for name, c := range map[string][4]string{
		"wrong token":  {"other", good, "1700000000", "n1"},
		"wrong nonce":  {"tok", good, "1700000000", "n2"},
		"no signature": {"tok", "", "1700000000", "n1"},
		"no token set": {"", sign("", "1700000000", "n1"), "1700000000", "n1"},
	} {
		if ValidSignature(c[0], c[1], c[2], c[3]) {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestParseEvent(t *testing.T) {
	e, err := ParseEvent([]byte(`<xml><ToUserName><![CDATA[gh_1]]></ToUserName><FromUserName><![CDATA[oMP1]]></FromUserName>
		<CreateTime>1700000000</CreateTime><MsgType><![CDATA[event]]></MsgType><Event><![CDATA[subscribe]]></Event></xml>`))
	if err != nil || e.FromUserName != "oMP1" || e.MsgType != "event" || e.Event != "subscribe" {
		t.Fatalf("%+v %v", e, err)
	}
	e, _ = ParseEvent([]byte(`<xml><ToUserName>gh_1</ToUserName><Encrypt>abc</Encrypt></xml>`))
	if e.Encrypt != "abc" || e.MsgType != "" {
		t.Fatalf("safe mode: %+v", e)
	}
}
