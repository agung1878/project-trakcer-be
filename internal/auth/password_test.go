package auth

import (
	"strings"
	"testing"
)

func TestPasswordHashAndVerification(t *testing.T) {
	password := "fictional-password-2027"
	a, e := Hash(password)
	if e != nil {
		t.Fatal(e)
	}
	b, e := Hash(password)
	if e != nil {
		t.Fatal(e)
	}
	if a == b || strings.Contains(a, password) {
		t.Fatal("salt missing or plaintext stored")
	}
	if !Verify(password, a) || Verify("wrong-password", a) || Verify(password, "invalid") {
		t.Fatal("verification incorrect")
	}
	if _, e = Hash("short"); e == nil {
		t.Fatal("short password accepted")
	}
}
