package handler

import (
	"crypto/hmac"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"os"
	"strings"
	"time"
)

// RFC 6238, SHA-1 profile for standard six-digit authenticator apps.
func matchingStep(secret, code string, now time.Time) int64 {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil || len(key) != 20 || len(code) != 6 {
		return 0
	}
	step := now.Unix() / 30
	var match int64
	for i := step - 1; i <= step+1; i++ {
		if subtle.ConstantTimeCompare([]byte(codeAt(key, i)), []byte(code)) == 1 {
			match = i
		}
	}
	return match
}

func codeAt(key []byte, i int64) string {
	mac := hmac.New(sha1.New, key)
	mac.Write(binary.BigEndian.AppendUint64(nil, uint64(i)))
	sum := mac.Sum(nil)
	n := binary.BigEndian.Uint32(sum[sum[len(sum)-1]&15:]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1000000)
}

func operatorSecret(name string) string {
	return strings.ToUpper(strings.TrimSpace(os.Getenv("RENT_TOTP_" + strings.ToUpper(name))))
}

func ValidOperatorSeeds() bool {
	admin, support := operatorSecret("ops"), operatorSecret("support")
	if admin == support {
		return false
	}
	for _, seed := range []string{admin, support} {
		key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(seed)
		if err != nil || len(seed) != 32 || len(key) != 20 {
			return false
		}
	}
	return true
}

func (a *account) verifyFactor(name, code string) bool {
	secret := operatorSecret(name)
	if secret == "" && os.Getenv("SECURE") != "1" && os.Getenv("RENT_DEMO") == "1" {
		var count int
		must(a.tx.QueryRow("SELECT COUNT(*) FROM operator_factors WHERE operator_name=?", name).Scan(&count))
		return count == 0
	}
	if secret == "" || operatorSecret("ops") == operatorSecret("support") {
		return false
	}
	step := matchingStep(secret, code, time.Now())
	if step == 0 {
		return false
	}
	a.exec("INSERT INTO operator_factors(operator_name) VALUES(?) ON DUPLICATE KEY UPDATE operator_name=operator_name", name)
	return a.exec("UPDATE operator_factors SET last_step=? WHERE operator_name=? AND last_step<?", step, name, step) == 1
}

// Changes in provisioning invalidate sessions, including pre-upgrade cookies.
func operatorSession(value string) string {
	return digest(strings.Join([]string{"ops-v2", value, operatorSecret("ops"), operatorSecret("support"), os.Getenv("SECURE"), os.Getenv("RENT_DEMO")}, "/"))
}
