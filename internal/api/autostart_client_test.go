package api_test

import (
	"net/http"
	"testing"

	"narthex/internal/api"
)

func TestAutostartDisabledForClient(t *testing.T) {
	env := newTestEnvFull(t, nil, func(s *api.Service) { s.AutostartDisabled = true })
	cookie := loginCookie(t, env.base, testPassword)

	res, m := doReq(t, "GET", env.base+"/api/autostart", cookie, nil)
	if res.StatusCode != http.StatusOK || m["supported"] != false {
		t.Fatalf("disabled autostart = %d %v", res.StatusCode, m)
	}
	res, _ = doReq(t, "POST", env.base+"/api/autostart", cookie, map[string]string{"action": "install"})
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("install disabled autostart = %d, want 400", res.StatusCode)
	}
}
