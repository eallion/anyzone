package provider

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestHuaweiSignerVector(t *testing.T) {
	req, err := http.NewRequest(http.MethodGet, "https://example.huaweicloud.com/path?limit=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	ts, _ := time.Parse("20060102T150405Z", "20060102T150405Z")
	signHuaweiRequest(req, nil, "AccessKey", "SecretKey", ts)
	auth := req.Header.Get("Authorization")
	want := "SDK-HMAC-SHA256 Access=AccessKey, SignedHeaders=x-sdk-date, Signature=5a2ce64c865e0e6046321c6f3d5a77ba8413eeaf355c3166c03d58d02ac79624"
	if auth != want {
		t.Fatalf("Authorization = %q, want %q", auth, want)
	}
	if !strings.Contains(auth, "Access=AccessKey") {
		t.Fatal("missing access key")
	}
}
