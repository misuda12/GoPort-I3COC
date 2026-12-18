package app

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

// discord – Discord Rich Presence přes místní IPC klienta Discordu (bez knihovny): rámec u32 opcode,
// u32 délka, JSON. Aplikace v Discord Developer Portalu má Art Asset „icon“.
// discordAppID – Application ID aplikace „Inotia 3“ z Discord Developer Portalu; prázdné = vypnuto.
const discordAppID = ""

type discord struct {
	appID   string
	updates chan discordActivity
	last    discordActivity
	start   int64
}

type discordActivity struct {
	Details, State string
}

func newDiscord(appID string) *discord {
	if appID == "" {
		return nil
	}
	d := &discord{appID: appID, updates: make(chan discordActivity, 1), start: time.Now().Unix()}
	go d.run()
	return d
}

// set – nová aktivita (volá se každý snímek, posílá se jen změna).
func (d *discord) set(details, state string) {
	if d == nil || (d.last == discordActivity{details, state}) {
		return
	}
	d.last = discordActivity{details, state}
	select {
	case <-d.updates: // starší neodeslaná změna se zahodí
	default:
	}
	d.updates <- d.last
}

func (d *discord) run() {
	var conn io.ReadWriteCloser
	var pending *discordActivity
	sent := time.Time{}
	retry := time.NewTicker(15 * time.Second) // Discord dovolí nejvýš 5 změn za 20 s
	defer retry.Stop()
	for {
		select {
		case a := <-d.updates:
			pending = &a
		case <-retry.C:
		}
		if pending == nil || time.Since(sent) < 4*time.Second {
			continue
		}
		if conn == nil {
			var err error
			if conn, err = discordDial(); err != nil {
				conn = nil
				continue
			}
			if err := discordWrite(conn, 0, map[string]any{"v": 1, "client_id": d.appID}); err != nil || discordRead(conn) != nil {
				conn.Close()
				conn = nil
				continue
			}
		}
		activity := map[string]any{
			"details":    pending.Details,
			"timestamps": map[string]int64{"start": d.start},
			"assets":     map[string]string{"large_image": "icon", "large_text": "Inotia 3: Children of Carnia"},
		}
		if pending.State != "" { // prázdný stav Discord odmítne
			activity["state"] = pending.State
		}
		msg := map[string]any{"cmd": "SET_ACTIVITY", "nonce": fmt.Sprint(time.Now().UnixNano()),
			"args": map[string]any{"pid": os.Getpid(), "activity": activity}}
		if discordWrite(conn, 1, msg) != nil || discordRead(conn) != nil {
			conn.Close()
			conn = nil // Discord zavřený: zkusí se znovu při dalším tiknutí
			continue
		}
		pending, sent = nil, time.Now()
	}
}

// discordDial – Windows: pojmenovaná roura, jinak unixový socket v dočasné složce.
func discordDial() (io.ReadWriteCloser, error) {
	for i := 0; i < 10; i++ {
		name := fmt.Sprintf("discord-ipc-%d", i)
		if runtime.GOOS == "windows" {
			if f, err := os.OpenFile(`\\.\pipe\`+name, os.O_RDWR, 0); err == nil {
				return f, nil
			}
			continue
		}
		for _, dir := range []string{os.Getenv("XDG_RUNTIME_DIR"), os.Getenv("TMPDIR"), os.Getenv("TMP"), os.Getenv("TEMP"), "/tmp"} {
			if dir == "" {
				continue
			}
			if c, err := net.DialTimeout("unix", filepath.Join(dir, name), time.Second); err == nil {
				return c, nil
			}
		}
	}
	return nil, fmt.Errorf("discord not running")
}

func discordWrite(w io.Writer, op uint32, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	head := make([]byte, 8)
	binary.LittleEndian.PutUint32(head, op)
	binary.LittleEndian.PutUint32(head[4:], uint32(len(b)))
	_, err = w.Write(append(head, b...))
	return err
}

func discordRead(r io.Reader) error {
	if dl, ok := r.(interface{ SetReadDeadline(time.Time) error }); ok {
		dl.SetReadDeadline(time.Now().Add(5 * time.Second)) // roura na Windows termín nemusí umět
	}
	head := make([]byte, 8)
	if _, err := io.ReadFull(r, head); err != nil {
		return err
	}
	if binary.LittleEndian.Uint32(head) == 2 { // CLOSE
		return fmt.Errorf("discord closed the connection")
	}
	_, err := io.CopyN(io.Discard, r, int64(binary.LittleEndian.Uint32(head[4:])))
	return err
}
