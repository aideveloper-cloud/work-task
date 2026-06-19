// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gorilla/mux"
)

// registerGoogleRoutes wires the K-Garden Boards Google integration OAuth endpoints.
// Registered on the root router (not the /api/v2 CSRF subrouter) because
// /connect and /callback are plain browser navigations (the OAuth consent
// redirect) that don't carry the XMLHttpRequest header.
//
// Each service (calendar, gmail, ...) is connected independently via
// /connect?service=<id>; the chosen service is carried through OAuth as `state`
// and read back in /callback.
func (a *API) registerGoogleRoutes(r *mux.Router) {
	r.HandleFunc("/api/v2/google/connect", a.handleGoogleConnect).Methods("GET")
	r.HandleFunc("/api/v2/google/callback", a.handleGoogleCallback).Methods("GET")
	r.HandleFunc("/api/v2/google/status", a.handleGoogleStatus).Methods("GET")
}

func (a *API) handleGoogleConnect(w http.ResponseWriter, r *http.Request) {
	if !a.app.GoogleEnabled() {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<h3>ยังไม่ได้ตั้งค่า Google</h3><p>กรุณาตั้ง FOCALBOARD_GOOGLECLIENTID และ FOCALBOARD_GOOGLECLIENTSECRET</p>"))
		return
	}
	service := r.URL.Query().Get("service")
	if service == "" {
		service = "calendar"
	}
	http.Redirect(w, r, a.app.GoogleAuthURL(service), http.StatusFound)
}

func (a *API) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	code := r.URL.Query().Get("code")
	service := r.URL.Query().Get("state")
	if code == "" || service == "" {
		_, _ = w.Write([]byte("<h3>เชื่อมต่อไม่สำเร็จ</h3><p>ไม่พบ code หรือ service จาก Google</p>"))
		return
	}
	if err := a.app.GoogleExchange(service, code); err != nil {
		_, _ = w.Write([]byte(fmt.Sprintf("<h3>เชื่อมต่อไม่สำเร็จ</h3><pre>%v</pre>", err)))
		return
	}
	label := map[string]string{"calendar": "Google Calendar", "gmail": "Gmail"}[service]
	if label == "" {
		label = service
	}
	_, _ = w.Write([]byte(fmt.Sprintf("<h3>เชื่อม %s สำเร็จ ✅</h3><p>ปิดหน้าต่างนี้ได้เลย</p><script>setTimeout(function(){window.close();window.location='/';},2000)</script>", label)))
}

func (a *API) handleGoogleStatus(w http.ResponseWriter, r *http.Request) {
	conns := a.app.GoogleConnections()
	pairs := make([]string, 0, len(conns)+1)
	pairs = append(pairs, fmt.Sprintf(`"enabled":%t`, a.app.GoogleEnabled()))
	for service, connected := range conns {
		pairs = append(pairs, fmt.Sprintf(`"%s":%t`, service, connected))
	}
	jsonStringResponse(w, http.StatusOK, "{"+strings.Join(pairs, ",")+"}")
}
