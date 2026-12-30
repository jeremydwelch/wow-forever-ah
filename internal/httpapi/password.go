package httpapi

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"time"
)

const (
	// Firebase Hosting, which may go in front later, passes on only this cookie.
	sessionCookie = "__session"
	sessionLength = 90 * 24 * time.Hour
	// wrongDelay slows down guessing.
	wrongDelay = time.Second
)

// RequirePassword lets only visitors who know the shared password reach next.
// POST /api/login checks it and sets a cookie. The cookie is derived from the
// password, so nothing is stored, and a new password signs everyone out.
func RequirePassword(password string, next http.Handler) http.Handler {
	session := sessionFor(password)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Password string `json:"password"`
		}
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body)
		// Comparing sessions, not passwords, takes the same time for any guess.
		if err != nil || !hmac.Equal([]byte(sessionFor(body.Password)), []byte(session)) {
			select {
			case <-time.After(wrongDelay):
			case <-r.Context().Done():
			}
			unauthorized(w, "wrong password")
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name: sessionCookie, Value: session, Path: "/", MaxAge: int(sessionLength.Seconds()),
			HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
		})
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err != nil || !hmac.Equal([]byte(cookie.Value), []byte(session)) {
			unauthorized(w, "password needed")
			return
		}
		next.ServeHTTP(w, r)
	})
	return mux
}

func sessionFor(password string) string {
	mac := hmac.New(sha256.New, []byte(password))
	mac.Write([]byte("site session"))
	return hex.EncodeToString(mac.Sum(nil))
}

func unauthorized(w http.ResponseWriter, reason string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(message(reason)) // the visitor may have left
}
