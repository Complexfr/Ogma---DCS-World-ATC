package dcs

import (
	"bufio"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ogma/internal/adapter/store"
	"ogma/internal/domain/aircraft"
	"ogma/internal/domain/traffic"
	"ogma/internal/testkit"
)

func TestCRC(t *testing.T) {
	if crc64we([]byte("123456789")) != 0x62ec59e3f1a4f00a {
		t.Fatal("wrong CRC-64/WE")
	}
}

func TestHook(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "Scripts", "Export.lua")
	os.MkdirAll(filepath.Dir(f), 0o755)
	orig := "pcall(function() local dcsSr=require('lfs');dofile(dcsSr.writedir()..[[Mods\\Services\\DCS-SRS\\Scripts\\DCS-SimpleRadioStandalone.lua]]); end,nil)"
	os.WriteFile(f, []byte(orig), 0o644)
	for i := 0; i < 2; i++ {
		if err := InstallHook(d); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(f)
	if !strings.HasPrefix(string(b), orig) || strings.Count(string(b), markBegin) != 1 || !HookInstalled(d) {
		t.Fatalf("%q", b)
	}
	if err := UninstallHook(d); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(f)
	if strings.TrimSpace(string(b)) != orig || HookInstalled(d) {
		t.Fatalf("%q", b)
	}
	if b, _ = os.ReadFile(f + ".before-ogma"); string(b) != orig {
		t.Fatal("backup missing")
	}

	// The backup made up to 0.47.1 is renamed, not replaced by the current file.
	os.Rename(f+".before-ogma", f+".avant-ogma")
	os.WriteFile(f, []byte("changed since"), 0o644)
	if err := InstallHook(d); err != nil {
		t.Fatal(err)
	}
	if b, _ = os.ReadFile(f + ".before-ogma"); string(b) != orig || store.Exists(f+".avant-ogma") {
		t.Fatalf("old backup lost: %q", b)
	}
}

// Runs the real Lua script with fake DCS functions.
func TestExportLua(t *testing.T) {
	if exec.Command("lua5.1", "-e", "require 'socket'").Run() != nil {
		t.Skip("lua5.1 or LuaSocket missing")
	}
	got := make(chan ExportMsg, 50)
	c, err := ListenExport(func(m ExportMsg) { got <- m })
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	run := func(allow string) {
		src := `
LoIsOwnshipExportAllowed=function() return ` + allow + ` end LoIsObjectExportAllowed=LoIsOwnshipExportAllowed
LoGetPlayerPlaneId=function() return 7 end LoGetPilotName=function() return 'Cl"em' end
LoGetSelfData=function() return {Name="Own mod",Type={level1=1,level2=2},LatLongAlt={Lat=41.6,Long=41.6,Alt=12}} end
LoGetAltitudeAboveGroundLevel=function() return 2 end LoGetBasicAtmospherePressure=function() return 760 end
LoGetVectorWindVelocity=function() return {x=0,y=0,z=5} end
LoGetWorldObjects=function() return {[7]={Name="FA-18C_hornet",Type={level1=1},LatLongAlt={Lat=1,Long=1,Alt=1}},
 [8]={Name="Other mod",UnitName="Bob",Type={level1=1,level2=2},LatLongAlt={Lat=41.7,Long=41.5,Alt=900}},[9]={Name="T-72",Type={level1=2},LatLongAlt={Lat=1,Long=1,Alt=1}},[10]={Name="T-90",Coalition="Enemies",Type={level1=2},LatLongAlt={Lat=41.8,Long=41.5,Alt=20}}} end
local hits=0 LuaExportAfterNextFrame=function() hits=hits+1 end
dofile("` + testkit.Path("assets/OgmaExport.lua") + `") LuaExportAfterNextFrame() assert(hits==1)`
		if b, err := exec.Command("lua5.1", "-e", src).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, b)
		}
	}
	next := func() ExportMsg {
		select {
		case m := <-got:
			return m
		case <-time.After(2 * time.Second):
			t.Fatal("nothing received")
		}
		return ExportMsg{}
	}
	run("true")
	o, w := next(), next()
	if o.K != "o" || o.Lat != 41.6 || o.AGL != 2 || o.WE == nil || *o.WE != 5 || o.Pilot != "Cl em" || !o.Heli {
		t.Fatalf("%+v", o)
	}
	// Only the tank less than 60 miles away is sent.
	if l, g := w.Objects(); !*w.OK || len(g) != 1 || !g[0].Land || g[0].Side != "Enemies" || len(l) != 1 || l[0].Pilot != "Bob" || l[0].AltM != 900 {
		t.Fatalf("%+v", w)
	}
	if !aircraft.Of("Other mod").Helicopter {
		t.Error("the helicopter of a mod is taken for an aeroplane")
	}
	if e := next(); e.K != "e" || !*e.Own || !*e.Obj || e.MP != nil {
		t.Fatalf("%+v", e)
	}
	run("false")
	if o, w = next(), next(); o.K != "s" || *w.OK {
		t.Fatalf("%+v %+v", o, w)
	}
	if d, k := WindFrom(0, 5); d != 270 || math.Abs(k-9.72) > 0.1 {
		t.Fatal(d, k)
	}
}

func TestTacview(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	hs := make(chan string, 1)
	go func() {
		c, _ := l.Accept()
		io.WriteString(c, "XtraLib.Stream.0\nTacview.RealTimeTelemetry.0\nHost\n\x00")
		s, _ := bufio.NewReader(c).ReadString(0)
		hs <- s
		io.WriteString(c, "FileType=text/acmi/tacview\nFileVersion=2.2\n0,ReferenceLongitude=40\n0,ReferenceLatitude=41\n#0.1\n102,T=1.5|0.6|500|||,Type=Air+FixedWing,Name=F-16C_50,Pilot=Bob\\, Jr\n103,T=1|1|1,Type=Ground+Tank,Name=T-72\n")
		time.Sleep(time.Second)
		io.WriteString(c, "#1\n102,T=1.6||\n#2\n")
		time.Sleep(3 * time.Second)
	}()
	got := make(chan []traffic.Obs, 5)
	stop := make(chan struct{})
	defer close(stop)
	go RunTacview(l.Addr().String(), "", stop, func(o, _ []traffic.Obs, _ string) { got <- o }, func(string) {})
	select {
	case o := <-got:
		if len(o) != 1 || o[0].Pilot != "Bob, Jr" || math.Abs(o[0].Lat-41.6) > 1e-9 || o[0].AltM != 500 {
			t.Fatalf("%+v", o)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("nothing received")
	}
	if s := <-hs; s != "XtraLib.Stream.0\nTacview.RealTimeTelemetry.0\nOgma\n0\x00" {
		t.Fatalf("%q", s)
	}
}
