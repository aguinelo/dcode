package server

import (
	"bufio"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/aguinelo/dcode/internal/protocol"
	"github.com/aguinelo/dcode/internal/session"
)

func TestServer_Approvals(t *testing.T) {
	d := startDaemon(t, runnerFunc(func(ctx context.Context, turn session.Turn, _ session.Emit) error {
		_, _, err := turn.Ask(ctx, protocol.ApprovalRequest{Command: "make"})
		return err
	}), time.Minute)
	s := d.create()
	d.submit(s.ID)
	resp, err := d.client.Get("http://dcode/v1/sessions/" + s.ID + "/events?from=3")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var id string
	for lines := bufio.NewScanner(resp.Body); id == "" && lines.Scan(); {
		if data, ok := strings.CutPrefix(lines.Text(), "data: "); ok {
			e := parse[protocol.Event](t, data)
			id = parse[protocol.ApprovalRequest](t, string(e.Payload)).ApprovalID
		}
	}
	for _, c := range []struct {
		session, id, body string
		status            int
		code              string
	}{
		{s.ID, id, `{"decision":"maybe"}`, 400, protocol.CodeInvalidInput},
		{s.ID, id, `{`, 400, protocol.CodeInvalidInput},
		{"none", id, `{"decision":"allow"}`, 404, protocol.CodeSessionNotFound},
		{s.ID, "none", `{"decision":"allow"}`, 404, protocol.CodeApprovalNotFound},
		{s.ID, id, `{"decision":"deny"}`, 204, ""},
		{s.ID, id, `{"decision":"allow"}`, 409, protocol.CodeApprovalAlreadyResolved},
	} {
		status, body := d.call("POST", "/sessions/"+c.session+"/approvals/"+c.id, c.body)
		if status != c.status || c.code != "" && parse[protocol.Error](t, body).Code != c.code {
			t.Errorf("%s: %d %s", c.body, status, body)
		}
	}
}
