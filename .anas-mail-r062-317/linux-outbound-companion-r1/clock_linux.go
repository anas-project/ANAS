//go:build linux

package main

import (
    "encoding/json"
    "io"
    "os"
    "reflect"
    "strings"
    "syscall"

    "golang.org/x/sys/unix"
)

// This reads the same Linux CLOCK_MONOTONIC domain as the original Python cap.
// It does not calculate a cap or qualify the conditional cross-clock envelope.
func systemFact(path string,limit int64) (string,error) {
    fd,e:=unix.Open(path,unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW,0)
    if e!=nil{return "",fail("actual-clock-system-fact-unavailable")}
    f:=os.NewFile(uintptr(fd),path);defer f.Close()
    info,e:=f.Stat();if e!=nil||!info.Mode().IsRegular(){return "",fail("actual-clock-system-fact-not-regular")}
    raw,e:=io.ReadAll(io.LimitReader(f,limit+1))
    if e!=nil||len(raw)<1||int64(len(raw))>limit{return "",fail("actual-clock-system-fact-bound")}
    for _,b:=range raw{if b>127{return "",fail("actual-clock-system-fact-ascii")}}
    return strings.TrimSpace(string(raw)),nil
}
func actualNamespace(path string) (map[string]any,error) {
    link,e:=os.Readlink(path);if e!=nil{return nil,fail("actual-clock-namespace-unavailable")}
    a,e:=os.Stat(path);if e!=nil{return nil,fail("actual-clock-namespace-unavailable")}
    later,e:=os.Readlink(path);if e!=nil{return nil,fail("actual-clock-namespace-unavailable")}
    b,e:=os.Stat(path);if e!=nil{return nil,fail("actual-clock-namespace-unavailable")}
    av,aok:=a.Sys().(*syscall.Stat_t);bv,bok:=b.Sys().(*syscall.Stat_t)
    if !aok||!bok||link!=later||av.Dev!=bv.Dev||av.Ino!=bv.Ino{return nil,fail("actual-clock-namespace-changed")}
    return map[string]any{"kind":"linux-time-namespace","device":float64(av.Dev),"inode":float64(av.Ino),"link":link},nil
}
func checkActualGuestDomain(expected map[string]any) error {
    if expected["schema"]!="anas.monotonic-clock-domain/v1"||expected["platform"]!="linux"||len(expected)!=7{return fail("actual-Linux-clock-domain-required")}
    boot,e:=systemFact("/proc/sys/kernel/random/boot_id",64);if e!=nil{return e}
    current,e:=actualNamespace("/proc/self/ns/time");if e!=nil{return e}
    children,e:=actualNamespace("/proc/self/ns/time_for_children");if e!=nil{return e}
    backend,e:=systemFact("/sys/devices/system/clocksource/clocksource0/current_clocksource",128);if e!=nil{return e}
    again,e:=systemFact("/proc/sys/kernel/random/boot_id",64);if e!=nil||again!=boot{return fail("actual-Linux-boot-changed")}
    if !reflect.DeepEqual(expected["boot_identity"],map[string]any{"kind":"linux-boot-id","value":boot})||
        !reflect.DeepEqual(current,children)||!reflect.DeepEqual(expected["time_namespace"],current)||
        !reflect.DeepEqual(expected["time_namespace_for_children"],children)||expected["kernel_clocksource"]!=backend{return fail("original-guest-clock-domain-changed")}
    var resolution unix.Timespec
    if unix.ClockGetres(unix.CLOCK_MONOTONIC,&resolution)!=nil{return fail("actual-monotonic-resolution-unavailable")}
    actualClock:=map[string]any{"name":"time.monotonic","platform":"linux","implementation":"clock_gettime(CLOCK_MONOTONIC)","monotonic":true,"adjustable":false,"resolution":float64(resolution.Sec)+float64(resolution.Nsec)/1e9}
    // Normalize the caller's decoded JSON representation, never its values.
    raw,e:=json.Marshal(expected["clock"]);if e!=nil{return fail("original-clock-properties")}
    var clock map[string]any
    if json.Unmarshal(raw,&clock)!=nil||!reflect.DeepEqual(clock,actualClock){return fail("original-clock-properties-changed")}
    return nil
}
func currentGuestMonotonic(expected map[string]any) (float64,error) {
    if e:=checkActualGuestDomain(expected);e!=nil{return 0,e}
    var now unix.Timespec
    if unix.ClockGettime(unix.CLOCK_MONOTONIC,&now)!=nil{return 0,fail("actual-monotonic-sample-unavailable")}
    if e:=checkActualGuestDomain(expected);e!=nil{return 0,e}
    value:=float64(now.Sec)+float64(now.Nsec)/1e9
    if !finite(value)||value<0{return 0,fail("actual-monotonic-sample-invalid")}
    return value,nil
}
