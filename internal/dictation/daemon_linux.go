//go:build linux

package dictation

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// RunDaemon opens the socket and web UI first, then loads the model, and
// blocks until killed.
func RunDaemon() error {
	cfg := LoadConfig()
	log.Printf("voicetype %s starting", Version)

	kbd, err := openKeyboard()
	if err != nil {
		return err
	}
	defer kbd.close()
	log.Printf("virtual keyboard ready")

	sock := SocketPath()
	_ = os.Remove(sock) // clear any stale socket
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return fmt.Errorf("listen %s: %w", sock, err)
	}
	defer os.Remove(sock)
	log.Printf("listening on %s", sock)

	d := newDaemon(cfg, kbd)
	if cfg.Web != "" && cfg.Web != "off" {
		go func() {
			if err := d.serveWeb(cfg.Web); err != nil {
				log.Printf("web ui: %v", err)
			}
		}()
	}

	sigc := make(chan os.Signal, 1)
	signal.Notify(sigc, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigc
		d.stopping.Store(true)
		log.Printf("shutting down")
		ln.Close()
		os.Remove(sock)
		kbd.close()
		d.mu.Lock()
		sc := d.sc
		d.mu.Unlock()
		if sc != nil {
			sc.close()
		}
		os.Exit(0)
	}()

	go d.loadSidecar(0)

	for {
		conn, err := ln.Accept()
		if err != nil {
			return nil // listener closed during shutdown
		}
		go d.handle(conn)
	}
}

func (d *Daemon) handle(conn net.Conn) {
	defer conn.Close()
	sc := bufio.NewScanner(conn)
	if !sc.Scan() {
		return
	}
	switch cmd := sc.Text(); cmd {
	case "toggle":
		fmt.Fprintln(conn, d.toggle())
	case "status":
		fmt.Fprintln(conn, d.status())
	case "quit":
		fmt.Fprintln(conn, "bye")
		os.Exit(0)
	default:
		fmt.Fprintf(conn, "unknown command: %s\n", cmd)
	}
}

func (d *Daemon) onSidecarCrash(exitState string) {
	log.Printf("sidecar exited unexpectedly (%s); exiting for systemd to restart", exitState)
	notify("⚠️ 识别引擎退出，正在自动重启…", 4000)
	os.WriteFile(recoveredMarker(), nil, 0o644)
	os.Remove(SocketPath())
	os.Exit(1)
}

// Toggle is the client side: connect to the daemon and ask it to toggle.
func Toggle() error {
	conn, err := net.Dial("unix", SocketPath())
	if err != nil {
		return fmt.Errorf("daemon not running? (%w)", err)
	}
	defer conn.Close()
	fmt.Fprintln(conn, "toggle")
	resp, _ := bufio.NewReader(conn).ReadString('\n')
	fmt.Print(resp)
	return nil
}

// recoveredMarker is left behind when the daemon exits for systemd to restart
// it, so the next start can announce a recovery rather than a plain start.
func recoveredMarker() string {
	return SocketPath() + ".recovering"
}

func canRestartDaemon() bool {
	return os.Getenv("INVOCATION_ID") != ""
}

func triggerRestart(d *Daemon) error {
	if out, err := exec.Command("systemctl", "--user", "restart", "--no-block", "voicetype").CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	return nil
}

func openURL(url string) error {
	return exec.Command("xdg-open", url).Start()
}
