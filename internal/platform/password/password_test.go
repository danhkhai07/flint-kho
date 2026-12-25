package password

import (
	"strings"
	"testing"
)

func TestHashAndVerify(t *testing.T) {
	a, err := Hash("mật khẩu 1")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Hash("mật khẩu 1")
	if a == b || strings.Contains(a, "$") || !Valid(a) || Outdated(a) {
		t.Fatal(a, b)
	}
	if !Verify("mật khẩu 1", a) || Verify("mật khẩu 2", a) || Verify("", a) {
		t.Fatal("wrong answer")
	}
	for _, broken := range []string{"", "x", "a:b", a[:len(a)-2], strings.Replace(a, "19456", "1", 1)} {
		if Valid(broken) || Verify("mật khẩu 1", broken) || Verify("", broken) {
			t.Fatal("accepted", broken)
		}
	}
}

// A password stored by the first releases (scrypt) still opens the door.
func TestOldForm(t *testing.T) {
	const old = "00112233445566778899aabbccddeeff:" + oldKey
	if !Valid(old) || !Outdated(old) || !Verify("mat-khau-1", old) || Verify("mat-khau-2", old) {
		t.Fatal("the old form is not read")
	}
}

// Made with scryptSync of Node, as the JavaScript releases did.
const oldKey = "51afb214cd9827965f1fc0a77c343dd9cff6146274cc22ae4643455612e956b1"
