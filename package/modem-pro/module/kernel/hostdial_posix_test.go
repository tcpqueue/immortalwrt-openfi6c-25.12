//go:build !windows

package kernel

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// TestHostDialKickDue "拨号器起来了但接口一直没地址 ⇒ 每轮对账踢一次 ifup"：
// 用户 2026-10-08 报的"QMI 拨号后接口拿不到 IP、要手工重启网络接口才拿到"那个时序坑。
func TestHostDialKickDue(t *testing.T) {
	now := time.Now()

	// 刚发现没地址（还在宽限期内）⇒ 先等一会儿（拨号器自己那份 udhcpc 可能马上就装地址）
	if hostDialKickDue(false, true, hostDialKickState{}, now) {
		t.Error("刚发现没地址不该立刻踢 ifup")
	}
	// 等够了 ⇒ 该替用户踢一次
	waited := hostDialKickState{since: now.Add(-hostDialKickGrace - time.Second)}
	if !hostDialKickDue(false, true, waited, now) {
		t.Error("等够了就该踢一次 ifup")
	}
	// 已经有地址 / 网卡还没 up ⇒ 一律不碰
	if hostDialKickDue(true, true, waited, now) {
		t.Error("已经有地址就不该动接口")
	}
	if hostDialKickDue(false, false, waited, now) {
		t.Error("网卡还没 up 时不该踢")
	}
	// 刚踢过（还在间隔内）⇒ 不重复踢
	justKicked := hostDialKickState{since: waited.since, last: now.Add(-time.Second), kicks: 1}
	if hostDialKickDue(false, true, justKicked, now) {
		t.Error("两次 ifup 之间要留间隔")
	}
	// 间隔到了、也没超次数 ⇒ 再踢
	okGap := hostDialKickState{since: waited.since, last: now.Add(-hostDialKickGap - time.Second), kicks: 1}
	if !hostDialKickDue(false, true, okGap, now) {
		t.Error("间隔到了应该再踢一次")
	}
	// 踢满次数 ⇒ 不再打转（链路真坏了，剩下的交给日志/页面提示）
	maxed := hostDialKickState{since: now.Add(-time.Hour), last: now.Add(-time.Hour), kicks: hostDialKickMax}
	if hostDialKickDue(false, true, maxed, now) {
		t.Error("踢满次数后不该无限重试")
	}
}

func TestHostDialDHCPClient(t *testing.T) {
	dir := t.TempDir()
	const uci = `#!/bin/sh
[ "$*" = "-q get network.modem2.proto" ] || exit 1
echo "$PROTO"
`
	if err := os.WriteFile(filepath.Join(dir, "uci"), []byte(uci), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	for _, tc := range []struct {
		id    int
		proto string
		want  bool
	}{{2, "dhcp", true}, {2, "none", false}, {1, "dhcp", false}} {
		t.Setenv("PROTO", tc.proto)
		cmd := exec.Command("/bin/true")
		hostDialPrepareCmd(cmd, tc.id)
		if slices.Contains(cmd.Env, "MODEMD_NETIFD_DHCP=1") != tc.want {
			t.Errorf("modem%d proto=%q, want netifd DHCP=%v", tc.id, tc.proto, tc.want)
		}
	}
}

func TestHostDialConsecutiveFastFails(t *testing.T) {
	const id = 7601
	defer func() {
		hostDials.mu.Lock()
		delete(hostDials.runs, id)
		hostDials.mu.Unlock()
	}()
	for i, want := range []int{1, 2, 3} {
		if err := startHostDial(id, "/bin/false", "", nil, ""); err != nil {
			t.Fatal(err)
		}
		hostDials.mu.Lock()
		run := hostDials.runs[id]
		hostDials.mu.Unlock()
		<-run.done
		if run.fastFails != want {
			t.Fatalf("第 %d 次快速退出，连续失败数 = %d，期望 %d", i+1, run.fastFails, want)
		}
	}
}

func TestKillallSkipsActiveDialer(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "killall"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	const id = 7602
	hostDials.mu.Lock()
	hostDials.runs[id] = &hostDialRun{bin: "/usr/lib/modemd/quectel-CM", running: true}
	hostDials.mu.Unlock()
	defer func() {
		hostDials.mu.Lock()
		delete(hostDials.runs, id)
		hostDials.mu.Unlock()
	}()
	if killallHostDial("/usr/bin/quectel-CM") {
		t.Error("另一台模组仍在跑同名拨号器时不能 killall")
	}
	if !killallHostDial("/usr/bin/simcom-cm") {
		t.Error("不同名的拨号器仍应清理残留")
	}
}
