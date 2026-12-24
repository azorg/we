// File: "lua_exec_test.go"

package ext

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLuaCapture(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux process fixture")
	}
	dir, m := makeLuaExt(t, `function invoke(name,args)
 local run=we.exec.capture
 assert(type(run)=="function")
 if name=="cancel" then return run("probe",{"sleep"}) end
 local success=run("probe",{"ok"})
 assert(success.exit_code==0 and success.stdout=="yes" and success.stderr=="")
 local r=run("probe",{"streams","two words"},{stdin="sample\n",env={LANG="C",TZ="UTC"}})
 assert(r.exit_code==7 and r.stdout=="sample two words C UTC" and r.stderr=="diagnostic")
 assert(not r.timed_out and not r.stdout_truncated and not r.stderr_truncated and r.duration_ms>=0)
 assert(we.exec.run("probe",{"ok"})=="yes")
 assert(not pcall(we.exec.run,"probe",{"streams"}))
 assert(not pcall(run,"unlisted",{}))
 assert(not pcall(run,"probe",{[2]="bad"}))
 assert(not pcall(run,"probe",{1}))
 assert(not pcall(run,"probe",{}, {stdin=string.rep("x",129)}))
 assert(not pcall(run,"probe",{}, {env={PATH="bad"}}))
 assert(not pcall(run,"probe",{}, {timeout_ms=-1}))
 assert(not pcall(run,"probe",{}, {unknown=true}))
 local ok,err=pcall(run,"missing-probe",{"private-input"})
 assert(not ok and not string.find(tostring(err),"private-input",1,true))
 r=run("probe",{"large"})
 assert(#r.stdout+#r.stderr==128 and r.stdout_truncated and r.stderr_truncated)
 r=run("probe",{"sleep"},{timeout_ms=50})
 assert(r.exit_code==-1 and r.timed_out)
 return true
end`)
	m.Permissions = map[string]any{"exec": []string{"probe", "missing-probe"}}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	t.Setenv("WE_PROBE_PRIVATE", "hidden")
	script := `#!/bin/sh
[ -z "$WE_PROBE_PRIVATE" ] || exit 3
case "$1" in
 streams) read -r data; printf '%s' "$data $2 $LANG $TZ"; printf diagnostic >&2; exit 7;;
 ok) printf yes;;
 large) printf '%4096s' x; printf '%4096s' y >&2;;
 sleep) sleep 20 & wait;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "probe"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	rt, err := StartLua(dir, m, LuaOptions{MaxResultBytes: 128, Timeout: 2 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if _, err := rt.Invoke(context.Background(), "probe", nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := rt.Invoke(ctx, "cancel", nil); err == nil || ctx.Err() == nil || time.Since(start) >= time.Second {
		t.Fatalf("host cancellation: %v", err)
	}
}

func TestLuaTime(t *testing.T) {
	dir, m := makeLuaExt(t, `function invoke(name,args)
 local clock=we.time
 local start=clock.monotonic_ms()
 assert(clock.unix_ms()>0)
 assert(not pcall(clock.sleep_ms,-1))
 assert(not pcall(clock.sleep_ms,1.5))
 assert(not pcall(clock.sleep_ms,"1"))
 assert(not pcall(clock.sleep_ms,1e30))
 clock.sleep_ms(0)
 clock.sleep_ms(args.ms)
 return clock.monotonic_ms()>=start
end`)
	rt, err := StartLua(dir, m, LuaOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if got, err := rt.Invoke(context.Background(), "clock", map[string]any{"ms": 2}); err != nil || string(got) != "true" {
		t.Fatal(string(got), err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = rt.Invoke(ctx, "clock", map[string]any{"ms": 3000})
	if err == nil || !strings.Contains(err.Error(), "deadline") || time.Since(start) > time.Second {
		t.Fatalf("sleep cancellation: %v", err)
	}
}

// EOF: "lua_exec_test.go"
