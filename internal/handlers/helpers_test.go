package handlers

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestJSONRejectsTrailingAndUnknownData(t *testing.T) {
	for _, body := range []string{`{"name":"one"} {"name":"two"}`, `{"name":"one"} garbage`, `{"other":"one"}`, `{"name":"one"`} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		w := httptest.NewRecorder()
		var dst struct {
			Name string `json:"name"`
		}
		if decodeJSON(w, r, &dst) || w.Code != 400 {
			t.Fatalf("accepted %s", body)
		}
	}
}
func TestJSONAcceptsSingleObjectAndWhitespace(t *testing.T) {
	r := httptest.NewRequest("POST", "/", strings.NewReader("{\"name\":\"one\"}\n "))
	w := httptest.NewRecorder()
	var dst struct {
		Name string `json:"name"`
	}
	if !decodeJSON(w, r, &dst) || dst.Name != "one" {
		t.Fatal(w.Body.String())
	}
}
