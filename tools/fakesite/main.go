// Command fakesite runs an in-memory fake remote site (new-api or mangoglow admin API) for local
// end-to-end runs of KeyDispatch. It is the same implementation the site adapter tests use
// (testutil/fakesite). Data is lost on exit.
//
//	go run ./tools/fakesite -type newapi -addr :4000 -api-key sk-fake-admin-key -user-id 1
//	go run ./tools/fakesite -type mangoglow -addr :4001 -username root -password fake-password -user-id 1
//
// Every flag can also come from an environment variable: FAKESITE_TYPE, FAKESITE_ADDR,
// FAKESITE_API_KEY, FAKESITE_USER_ID, FAKESITE_USERNAME, FAKESITE_PASSWORD, FAKESITE_LOGIN_STYLE.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/touwaeriol/newapi-keyload/testutil/fakesite"
)

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	defaultUserID, _ := strconv.Atoi(envOr("FAKESITE_USER_ID", "1"))
	variant := flag.String("type", envOr("FAKESITE_TYPE", fakesite.VariantNewAPI), "site behaviour: newapi | mangoglow")
	addr := flag.String("addr", envOr("FAKESITE_ADDR", "127.0.0.1:4000"), "listen address")
	apiKey := flag.String("api-key", envOr("FAKESITE_API_KEY", ""), "admin access token accepted as \"Authorization: Bearer <key>\" (empty: API key auth off)")
	userID := flag.Int("user-id", defaultUserID, "user id expected in the New-Api-User header")
	username := flag.String("username", envOr("FAKESITE_USERNAME", ""), "login username for password auth (empty: password auth off)")
	password := flag.String("password", envOr("FAKESITE_PASSWORD", ""), "login password for password auth")
	loginStyle := flag.String("login-style", envOr("FAKESITE_LOGIN_STYLE", fakesite.LoginStyleCookie), "login response: cookie (old new-api) | token (access_token)")
	flag.Parse()

	if *variant == "new-api" {
		*variant = fakesite.VariantNewAPI
	}
	if *variant != fakesite.VariantNewAPI && *variant != fakesite.VariantMangoglow {
		log.Fatalf("unknown -type %q (want newapi or mangoglow)", *variant)
	}
	if *apiKey == "" && *username == "" {
		log.Fatal("set -api-key and/or -username/-password, otherwise nobody can sign in")
	}
	if *username != "" && *password == "" {
		log.Fatal("-password is required with -username")
	}

	site := fakesite.New(fakesite.Config{
		Variant: *variant, APIKey: *apiKey, UserID: *userID, Username: *username, Password: *password, LoginStyle: *loginStyle,
	})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		site.ServeHTTP(w, r)
		log.Printf("%s %s (%s)", r.Method, r.URL.RequestURI(), time.Since(start).Round(time.Microsecond))
	})

	auth := []string{}
	if *apiKey != "" {
		auth = append(auth, "API Key + 用户 ID")
	}
	if *username != "" {
		auth = append(auth, "账号密码（用户名 "+*username+"）")
	}
	fmt.Printf("fakesite %s listening on http://%s, auth: %v, New-Api-User: %d\n", *variant, *addr, auth, *userID)
	server := &http.Server{Addr: *addr, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(server.ListenAndServe())
}
