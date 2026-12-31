package pulse_user_center

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/nanashiwang/meta-pulse/services/forum-plugin/user-center-pulse/rewarddelivery"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestNewYearPaymentMustMatchOriginalAfterIdentityChange(t *testing.T) {
	testPacketPayment(t, rewarddelivery.NewYear2027, 1, 2558)
}

func TestGreetingPaymentMustMatchOriginalAfterIdentityChange(t *testing.T) {
	testPacketPayment(t, rewarddelivery.Greeting2027, 2, 2027)
}

func testPacketPayment(t *testing.T, packet, actor uint64, amount int64) {
	t.Helper()
	var reply atomic.Value
	reply.Store(giftSettlement{})
	_, uc, guard := communityTestRouter(t, func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(reply.Load().(giftSettlement))
	})
	dir := t.TempDir()
	file := filepath.Join(dir, fmt.Sprintf("%d-42.json", packet))
	check := func(wantPaid, wantValid, wantErr bool) {
		t.Helper()
		paid, valid, err := uc.syncReceiptIn(context.Background(), dir, packet, 2, actor, "42", amount, 0)
		if paid.Flash != wantPaid || valid != wantValid || (err != nil) != wantErr {
			t.Fatalf("unexpected payment state: credited=%v valid=%v error=%v", paid.Flash, valid, err != nil)
		}
	}
	guard.identity = "84"
	check(false, false, false)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("replaced identity published a receipt")
	}
	guard.identity = "42"
	check(false, true, false)
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(b, []byte(fmt.Sprintf(`"flash":%d`, amount))) {
		t.Fatal("wrong packet amount")
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(b))
	for _, bad := range []giftSettlement{{Flash: true}, {Flash: true, PacketReceipt: "other"}, {Flash: true, PacketReceipt: digest, Tickets: 1}} {
		reply.Store(bad)
		check(false, false, true)
		if actual, err := os.ReadFile(file); err != nil || !bytes.Equal(b, actual) {
			t.Fatal("unmatched confirmation consumed original")
		}
	}
	guard.identity = "84"
	reply.Store(giftSettlement{Flash: true, PacketReceipt: digest})
	check(true, true, false)
	check(true, true, false)
	if left, err := os.ReadDir(dir); err != nil || len(left) != 0 {
		t.Fatal("reconciliation created a replacement receipt")
	}
}
