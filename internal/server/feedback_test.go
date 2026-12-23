package server

import (
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
)

func TestServer_NotesAndVerdicts(t *testing.T) {
	d := startDaemon(t, says(1, "ok"), time.Minute)
	s := d.create()
	for _, c := range []struct {
		session, path, body string
		status              int
		code                string
	}{
		{s.ID, "notes", `{"text":"a note"}`, 204, ""},
		{s.ID, "notes", `{"text":" "}`, 400, protocol.CodeInvalidInput},
		{s.ID, "notes", `{`, 400, protocol.CodeInvalidInput},
		{"none", "notes", `{"text":"a note"}`, 404, protocol.CodeSessionNotFound},
		{s.ID, "verdict", `{"verdict":"solved"}`, 204, ""},
		{s.ID, "verdict", `{"verdict":"abandoned"}`, 204, ""},
		{s.ID, "verdict", `{"verdict":"great"}`, 400, protocol.CodeInvalidInput},
		{s.ID, "verdict", `{"note":1}`, 400, protocol.CodeInvalidInput},
		{s.ID, "mode", `{"mode":"auto"}`, 204, ""},
		{s.ID, "mode", `{"mode":"yolo"}`, 400, protocol.CodeInvalidInput},
		{s.ID, "mode", `{}`, 400, protocol.CodeInvalidInput},
		{"none", "mode", `{"mode":"auto"}`, 404, protocol.CodeSessionNotFound},
		{"none", "verdict", `{"verdict":"solved"}`, 404, protocol.CodeSessionNotFound},
	} {
		status, body := d.call("POST", "/sessions/"+c.session+"/"+c.path, c.body)
		if status != c.status || c.code != "" && parse[protocol.Error](t, body).Code != c.code {
			t.Errorf("%s %s: %d %s", c.path, c.body, status, body)
		}
	}
}
