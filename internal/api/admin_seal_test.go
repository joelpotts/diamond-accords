package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"baseball-sim/internal/config"
	"baseball-sim/internal/store/storetest"
)

// sealRequest sends an admin request to a handler with the seal toggle.
func sealRequest(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+adminToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func sealBody(t *testing.T, rec *httptest.ResponseRecorder) sealState {
	t.Helper()
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var st sealState
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestAdminSealToggle(t *testing.T) {
	e := newLeagueEnv(t)
	dev := New(Deps{Logger: discardLogger(), League: e.st, Seals: e.st,
		Config: config.Config{AdminToken: adminToken, Env: config.EnvDev}})
	path := "/api/v1/admin/seasons/" + storetest.Season + "/seal"

	if st := sealBody(t, sealRequest(t, dev, "GET", path, "")); st.StatsSealed || !st.CanToggle || st.Season != storetest.Season {
		t.Fatalf("initial %+v", st)
	}
	// Sealed, the public pages hide the numbers; unsealed, they show them.
	if st := sealBody(t, sealRequest(t, dev, "PUT", path, `{"sealed": true}`)); !st.StatsSealed {
		t.Errorf("after sealing %+v", st)
	}
	if !strings.Contains(e.body(t, "/api/v1/seasons/"+storetest.Season+"/leaders?stat=hr"), `"sealed":true`) {
		t.Error("leaders not sealed")
	}
	// Twice is a no-op.
	sealBody(t, sealRequest(t, dev, "PUT", path, `{"sealed": true}`))
	if st := sealBody(t, sealRequest(t, dev, "PUT", path, `{"sealed": false}`)); st.StatsSealed {
		t.Errorf("after unsealing %+v", st)
	}
	if strings.Contains(e.body(t, "/api/v1/seasons/"+storetest.Season+"/leaders?stat=hr"), `"sealed"`) {
		t.Error("leaders still sealed")
	}

	for _, c := range []struct {
		name, method, path, body string
		code                     int
		errCode                  string
	}{
		{"unknown season", "PUT", "/api/v1/admin/seasons/nope/seal", `{"sealed": true}`, 404, "not_found"},
		{"unknown season read", "GET", "/api/v1/admin/seasons/nope/seal", "", 404, "not_found"},
		{"no body", "PUT", path, "", 400, "bad_request"},
		{"missing sealed", "PUT", path, `{}`, 400, "bad_request"},
		{"unknown key", "PUT", path, `{"sealed": true, "x": 1}`, 400, "bad_request"},
	} {
		t.Run(c.name, func(t *testing.T) {
			errCode(t, sealRequest(t, dev, c.method, c.path, c.body), c.code, c.errCode)
		})
	}

	// Outside dev: readable, not changeable.
	for _, env := range []string{config.EnvTest, config.EnvProd} {
		h := New(Deps{Logger: discardLogger(), League: e.st, Seals: e.st,
			Config: config.Config{AdminToken: adminToken, Env: env}})
		if st := sealBody(t, sealRequest(t, h, "GET", path, "")); st.CanToggle {
			t.Errorf("%s: canToggle", env)
		}
		errCode(t, sealRequest(t, h, "PUT", path, `{"sealed": true}`), 403, "dev_only")
	}
	if st := sealBody(t, sealRequest(t, dev, "GET", path, "")); st.StatsSealed {
		t.Error("a refused PUT changed the seal")
	}

	// Without the token: 401, as every admin route.
	req := httptest.NewRequest("PUT", path, strings.NewReader(`{"sealed": true}`))
	rec := httptest.NewRecorder()
	dev.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Errorf("no token: %d", rec.Code)
	}
}

// In dev the league reads aren't cached, so a toggle shows on the next
// load; elsewhere they keep their max-age.
func TestLeagueCacheInDev(t *testing.T) {
	e := newLeagueEnv(t)
	for env, want := range map[string]string{
		config.EnvDev:  "no-cache",
		config.EnvTest: "public, max-age=15",
		config.EnvProd: "public, max-age=15",
	} {
		h := New(Deps{Logger: discardLogger(), League: e.st, Config: config.Config{AdminToken: adminToken, Env: env}})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/seasons/"+storetest.Season+"/standings", nil))
		if got := rec.Header().Get("Cache-Control"); rec.Code != 200 || got != want {
			t.Errorf("%s: %d %q, want %q", env, rec.Code, got, want)
		}
	}
}
