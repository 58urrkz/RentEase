package handler

import (
	"database/sql"
	"encoding/json"
	_ "github.com/go-sql-driver/mysql"
	"net/http/httptest"
	"os"
	"rentease/migrations"
	"strings"
	"testing"
	"time"
)

// RFC 6238 Appendix B, truncated to the last six digits.
const sampleKey = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

func TestOperatorCode(t *testing.T) {
	for sec, code := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 2000000000: "279037"} {
		if matchingStep(sampleKey, code, time.Unix(sec, 0)) != sec/30 || matchingStep(sampleKey, code, time.Unix(sec+90, 0)) != 0 {
			t.Fatal(sec)
		}
	}
	if matchingStep("bad", "287082", time.Unix(59, 0)) != 0 {
		t.Fatal("invalid seed accepted")
	}
}

func TestOperatorSeeds(t *testing.T) {
	t.Setenv("RENT_TOTP_OPS", sampleKey)
	for _, invalid := range []string{"", strings.ToLower(sampleKey), "invalid", strings.Repeat("0", 32)} {
		t.Setenv("RENT_TOTP_SUPPORT", invalid)
		if ValidOperatorSeeds() {
			t.Fatal("invalid configuration accepted")
		}
	}
	t.Setenv("RENT_TOTP_SUPPORT", strings.Repeat("A", 32))
	if !ValidOperatorSeeds() {
		t.Fatal("distinct test keys rejected")
	}
}

func TestOperatorFactorDB(t *testing.T) {
	dsn := os.Getenv("FACTOR_TEST_DSN")
	if dsn == "" {
		t.Skip("requires a fresh isolated test database")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var schema string
	if err = db.QueryRow("SELECT DATABASE()").Scan(&schema); err != nil || schema != "rent_factor_test" {
		t.Fatal("unexpected schema")
	}
	if err = migrations.Platform(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SECURE", "1")
	t.Setenv("RENT_DEMO", "1")
	t.Setenv("RENT_TOTP_OPS", "")
	t.Setenv("RENT_TOTP_SUPPORT", "")
	password := strings.Repeat("a", 32)
	keys, _ := json.Marshal(map[string]string{"Admin": password, "Support": strings.Repeat("b", 32)})
	if err = InitOperators(db, strings.NewReader(string(keys))); err != nil {
		t.Fatal(err)
	}
	handler := Operations(db)
	send := func(path, code, cookie string) *httptest.ResponseRecorder {
		body, _ := json.Marshal(operatorInput{Name: "ops", Password: password, Code: code})
		req := httptest.NewRequest("POST", "/api/v2/admin/"+path, strings.NewReader(string(body)))
		req.Header.Set("Cookie", cookie)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)
		return rr
	}
	if send("login", "", "").Code != 401 {
		t.Fatal("missing secret accepted")
	}
	t.Setenv("RENT_TOTP_OPS", sampleKey)
	if send("login", "invalid", "").Code != 401 {
		t.Fatal("invalid code accepted")
	}
	results := make(chan *httptest.ResponseRecorder, 2)
	code := codeAt([]byte("12345678901234567890"), time.Now().Unix()/30)
	for range 2 {
		go func() { results <- send("login", code, "") }()
	}
	one, two := <-results, <-results
	if one.Code != 200 {
		one, two = two, one
	}
	if one.Code != 200 || two.Code != 401 {
		t.Fatal(one.Code, two.Code)
	}
	cookie := one.Result().Cookies()[0].String()
	if send("state", "", cookie).Code != 200 {
		t.Fatal("session missing")
	}
	t.Setenv("RENT_TOTP_OPS", strings.Repeat("A", 32))
	if send("state", "", cookie).Code != 401 {
		t.Fatal("old session active")
	}
	t.Setenv("RENT_TOTP_OPS", "")
	t.Setenv("SECURE", "0")
	if send("login", "", "").Code != 401 {
		t.Fatal("silent downgrade")
	}
}
