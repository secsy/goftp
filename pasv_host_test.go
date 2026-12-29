// Copyright 2015 Muir Manders.  All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package goftp

import (
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

// fixedRemoteConn is a control connection whose remote address is fixed.
// Stubbed commands never read or write through it.
type fixedRemoteConn struct {
	net.Conn
	remote net.Addr
}

func (c fixedRemoteConn) RemoteAddr() net.Addr {
	return c.remote
}

func pasvReply(ip string, port int) string {
	parts := strings.Split(ip, ".")
	return fmt.Sprintf("Entering Passive Mode (%s,%s,%s,%s,%d,%d)",
		parts[0], parts[1], parts[2], parts[3], port>>8, port&0xff)
}

func pasvStubConfig(pasvIP string, pasvPort int) Config {
	return Config{
		Timeout: 2 * time.Second,
		stubResponses: map[string]stubResponse{
			"EPSV": {code: 500, msg: "EPSV not understood"},
			"PASV": {code: replyEnteringPassiveMode, msg: pasvReply(pasvIP, pasvPort)},
		},
	}
}

func pasvTestConn(config Config, controlHost string) *persistentConn {
	return &persistentConn{
		config: config,
		controlConn: fixedRemoteConn{
			remote: &net.TCPAddr{IP: net.ParseIP(controlHost), Port: 21},
		},
	}
}

func TestPASVDefaultsToControlHost(t *testing.T) {
	pconn := pasvTestConn(pasvStubConfig("203.0.113.1", 2580), "127.0.0.1")

	host, err := pconn.requestPassive()
	if err != nil {
		t.Fatal(err)
	}

	want := net.JoinHostPort("127.0.0.1", "2580")
	if host != want {
		t.Errorf("requestPassive returned %q, want control host %q (PASV advertised 203.0.113.1)", host, want)
	}
}

func TestEPSVStillUsesControlHost(t *testing.T) {
	pconn := &persistentConn{
		config: Config{
			Timeout: time.Second,
			stubResponses: map[string]stubResponse{
				"EPSV": {code: replyEnteringExtendedPassiveMode, msg: "Entering Extended Passive Mode (|||2580|)"},
			},
		},
		controlConn: fixedRemoteConn{
			remote: &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 21},
		},
	}

	addr, err := pconn.requestPassive()
	if err != nil {
		t.Fatal(err)
	}

	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatalf("requestPassive returned %q: %v", addr, err)
	}
	if host != "127.0.0.1" || port != "2580" {
		t.Errorf("requestPassive returned %q, want control host 127.0.0.1 port 2580", addr)
	}
}

func TestTrustPASVHostUsesServerHost(t *testing.T) {
	cfg := pasvStubConfig("203.0.113.1", 2580)
	cfg.TrustPASVHost = true
	pconn := pasvTestConn(cfg, "127.0.0.1")

	host, err := pconn.requestPassive()
	if err != nil {
		t.Fatal(err)
	}

	want := net.JoinHostPort("203.0.113.1", "2580")
	if host != want {
		t.Errorf("requestPassive returned %q, want server-supplied host %q when TrustPASVHost is set", host, want)
	}
}

func TestPASVDataConnectionDialsControlHost(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	pconn := pasvTestConn(pasvStubConfig("127.0.0.2", port), "127.0.0.1")
	getDataConn, err := pconn.prepareDataConn()
	if err != nil {
		t.Fatalf("prepareDataConn: %v (PASV advertised 127.0.0.2, control host is 127.0.0.1)", err)
	}

	dc, err := getDataConn()
	if err != nil {
		t.Fatal(err)
	}
	defer dc.Close()

	ln.(*net.TCPListener).SetDeadline(time.Now().Add(time.Second))
	accepted, err := ln.Accept()
	if err != nil {
		t.Fatalf("data connection did not reach the control host listener: %v", err)
	}
	accepted.Close()
}
