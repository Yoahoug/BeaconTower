package sshx

import "testing"

func TestPoolCredSigAndEvict(t *testing.T) {
	c1 := &Cred{Host: "1.2.3.4", Port: 22, Username: "root", AuthType: "password", Password: "pw1"}
	c2 := &Cred{Host: "1.2.3.4", Port: 22, Username: "root", AuthType: "password", Password: "pw2"}
	if credSig(c1, "", false) == credSig(c2, "", false) {
		t.Fatal("expected distinct credSig when password changes")
	}
	if credSig(c1, "fp1", true) == credSig(c1, "fp1", false) {
		t.Fatal("expected distinct credSig when strict flag changes")
	}
	p := NewPool()
	_ = p.slotFor(10)
	p.Evict(10)
	if len(p.slots) != 0 {
		t.Fatalf("expected slot 10 evicted cleanly, got %d", len(p.slots))
	}
	_ = p.slotFor(11)
	p.CloseAll()
	if len(p.slots) != 0 {
		t.Fatalf("expected CloseAll to clear slots, got %d", len(p.slots))
	}
}
