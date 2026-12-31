package main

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
		if err := installHook(d); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(f)
	if !strings.HasPrefix(string(b), orig) || strings.Count(string(b), markBegin) != 1 || !hookInstalled(d) {
		t.Fatalf("%q", b)
	}
	if err := uninstallHook(d); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(f)
	if strings.TrimSpace(string(b)) != orig || hookInstalled(d) {
		t.Fatalf("%q", b)
	}
	if b, _ = os.ReadFile(f + ".before-ogma"); string(b) != orig {
		t.Fatal("backup missing")
	}

	// The backup made up to 0.47.1 is renamed, not replaced by the current file.
	os.Rename(f+".before-ogma", f+".avant-ogma")
	os.WriteFile(f, []byte("changed since"), 0o644)
	if err := installHook(d); err != nil {
		t.Fatal(err)
	}
	if b, _ = os.ReadFile(f + ".before-ogma"); string(b) != orig || exists(f+".avant-ogma") {
		t.Fatalf("old backup lost: %q", b)
	}
}

// Runs the real Lua script with fake DCS functions.
func TestExportLua(t *testing.T) {
	if _, err := exec.LookPath("lua5.1"); err != nil {
		t.Skip("lua5.1 missing")
	}
	got := make(chan exportMsg, 50)
	c, err := listenExport(func(m exportMsg) { got <- m })
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	run := func(allow string) {
		src := `
LoIsOwnshipExportAllowed=function() return ` + allow + ` end LoIsObjectExportAllowed=LoIsOwnshipExportAllowed
LoGetPlayerPlaneId=function() return 7 end LoGetPilotName=function() return 'Cl"em' end
LoGetSelfData=function() return {Name="FA-18C_hornet",LatLongAlt={Lat=41.6,Long=41.6,Alt=12}} end
LoGetAltitudeAboveGroundLevel=function() return 2 end LoGetBasicAtmospherePressure=function() return 760 end
LoGetVectorWindVelocity=function() return {x=0,y=0,z=5} end
LoGetWorldObjects=function() return {[7]={Name="FA-18C_hornet",Type={level1=1},LatLongAlt={Lat=1,Long=1,Alt=1}},
 [8]={Name="Su-27",UnitName="Bob",Type={level1=1},LatLongAlt={Lat=41.7,Long=41.5,Alt=900}},[9]={Name="T-72",Type={level1=2},LatLongAlt={Lat=1,Long=1,Alt=1}},[10]={Name="T-90",Coalition="Enemies",Type={level1=2},LatLongAlt={Lat=41.8,Long=41.5,Alt=20}}} end
local hits=0 LuaExportAfterNextFrame=function() hits=hits+1 end
dofile("assets/OgmaExport.lua") LuaExportAfterNextFrame() assert(hits==1)`
		if b, err := exec.Command("lua5.1", "-e", src).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, b)
		}
	}
	next := func() exportMsg {
		select {
		case m := <-got:
			return m
		case <-time.After(2 * time.Second):
			t.Fatal("nothing received")
		}
		return exportMsg{}
	}
	run("true")
	o, w := next(), next()
	if o.K != "o" || o.Lat != 41.6 || o.AGL != 2 || o.WE == nil || *o.WE != 5 || o.Pilot != "Cl em" {
		t.Fatalf("%+v", o)
	}
	// Only the tank less than 60 miles away is sent.
	if l, g := w.objects(); !*w.OK || len(g) != 1 || !g[0].Land || g[0].Side != "Enemies" || len(l) != 1 || l[0].Pilot != "Bob" || l[0].AltM != 900 {
		t.Fatalf("%+v", w)
	}
	if e := next(); e.K != "e" || !*e.Own || !*e.Obj || e.MP != nil {
		t.Fatalf("%+v", e)
	}
	run("false")
	if o, w = next(), next(); o.K != "s" || *w.OK {
		t.Fatalf("%+v %+v", o, w)
	}
	if d, k := windFrom(0, 5); d != 270 || math.Abs(k-9.72) > 0.1 {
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
	got := make(chan []Obs, 5)
	stop := make(chan struct{})
	defer close(stop)
	go runTacview(l.Addr().String(), "", stop, func(o, _ []Obs, _ string) { got <- o }, func(string) {})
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

// Lines taken from real DCS recordings (Tacview 1.9.6).
func TestTacviewReel(t *testing.T) {
	var a acmi
	for _, s := range []string{
		"FileType=text/acmi/tacview", "0,Author=Nouveau Surnom", "0,ReferenceLongitude=36", "0,ReferenceLatitude=36",
		"101,T=5.1829208|5.4175968|3046.48|||5.5|584605.75|-380562.84|,Type=Air+FixedWing,Name=M-2000C,Pilot=Nouveau Surnom,Group=Aérien_g-1,AGL=3046.48",
		"102,T=9.342001|9.2440666|-0.04|||205,Type=Sea+Watercraft+AircraftCarrier,Name=CVN_75,Pilot=CVN",
	} {
		a.line(s)
	}
	l, _ := a.objects()
	if len(l) != 1 || l[0].Type != "M-2000C" || a.author != l[0].Pilot || l[0].AGLm != 3046.48 || a.delay != 0 {
		t.Fatalf("%+v %q", l, a.author)
	}
	a.line("0,PlaybackDelay=600.000000")
	if a.delay != 600 {
		t.Fatal("delay ignored")
	}
	p := newApp(t.TempDir())
	if p.localTac(l, "Autre") || !p.localTac(l, a.author) || p.cfg.Source != "dcs" || !p.tacLive {
		t.Fatal("player's aircraft wrongly recognised")
	}
	if c, _, _ := p.dcsState(); c != "vert" {
		t.Fatal(c)
	}
	p.dcsLive = true
	if p.localTac(l, a.author) {
		t.Fatal("the Ogma link must keep priority")
	}
}
