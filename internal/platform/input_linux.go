//go:build linux

package platform

import (
	"encoding/binary"
	"os/exec"
	"strings"
	"sync"

	"github.com/jezek/xgb/xproto"
)

var atomCache = map[string]xproto.Atom{}

func atom(name string) (xproto.Atom, error) {
	if a := atomCache[name]; a != 0 {
		return a, nil
	}
	r, err := xproto.InternAtom(x.conn, false, uint16(len(name)), name).Reply()
	if err != nil {
		return 0, err
	}
	atomCache[name] = r.Atom
	return r.Atom, nil
}

func property(window xproto.Window, name string) ([]byte, error) {
	a, err := atom(name)
	if err != nil {
		return nil, err
	}
	r, err := xproto.GetProperty(x.conn, false, window, a, 0, 0, 1024).Reply()
	if err != nil {
		return nil, err
	}
	return r.Value, nil
}

func windowTitle(window xproto.Window) string {
	if utf8, err := atom("UTF8_STRING"); err == nil {
		if a, err := atom("_NET_WM_NAME"); err == nil {
			if r, err := xproto.GetProperty(x.conn, false, window, a, utf8, 0, 1024).Reply(); err == nil && len(r.Value) > 0 {
				return strings.TrimRight(string(r.Value), "\x00")
			}
		}
	}
	if b, err := property(window, "WM_NAME"); err == nil {
		return strings.TrimRight(string(b), "\x00")
	}
	return ""
}

func windowPID(window xproto.Window) uint32 {
	b, err := property(window, "_NET_WM_PID")
	if err != nil || len(b) < 4 {
		return 0
	}
	return binary.NativeEndian.Uint32(b[:4])
}

func findOsuWindow(root xproto.Window, depth int, best *Window, found *bool) {
	if depth > 8 {
		return
	}
	tree, err := xproto.QueryTree(x.conn, root).Reply()
	if err != nil {
		return
	}
	for _, id := range tree.Children {
		title := windowTitle(id)
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(title)), "osu!") {
			attrs, attrErr := xproto.GetWindowAttributes(x.conn, id).Reply()
			geom, geomErr := xproto.GetGeometry(x.conn, xproto.Drawable(id)).Reply()
			pos, posErr := xproto.TranslateCoordinates(x.conn, id, xproto.Window(xproto.Setup(x.conn).DefaultScreen(x.conn).Root), 0, 0).Reply()
			if attrErr == nil && geomErr == nil && posErr == nil && attrs.MapState == xproto.MapStateViewable && geom.Width >= 100 && geom.Height >= 100 {
				pid := windowPID(id)
				w := Window{Title: title, X: int(pos.DstX), Y: int(pos.DstY), W: int(geom.Width), H: int(geom.Height), PID: pid}
				w.Lazer = !isStablePID(pid)
				if !*found || w.W*w.H > best.W*best.H {
					*best, *found = w, true
				}
			}
		}
		findOsuWindow(id, depth+1, best, found)
	}
}

func isStablePID(pid uint32) bool {
	if pid == 0 {
		return false
	}
	for _, p := range procs("osu!.exe") {
		if p.pid == int(pid) {
			return true
		}
	}
	return false
}

// OsuWindow finds a visible osu! window and reports its client-area bounds.
func OsuWindow() (Window, bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if !xconn() {
		return Window{}, false
	}
	root := xproto.Setup(x.conn).DefaultScreen(x.conn).Root
	var best Window
	var found bool
	findOsuWindow(root, 0, &best, &found)
	return best, found
}

// CursorPos returns the pointer position in screen pixels.
func CursorPos() (int, int) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if !xconn() {
		return 0, 0
	}
	root := xproto.Setup(x.conn).DefaultScreen(x.conn).Root
	r, err := xproto.QueryPointer(x.conn, root).Reply()
	if err != nil {
		return 0, 0
	}
	return int(r.RootX), int(r.RootY)
}

func keysymsForVK(vk int) []xproto.Keysym {
	switch {
	case vk >= 0x41 && vk <= 0x5a:
		return []xproto.Keysym{xproto.Keysym(vk + 0x20), xproto.Keysym(vk)}
	case vk >= 0x30 && vk <= 0x39:
		return []xproto.Keysym{xproto.Keysym(vk)}
	case vk >= 0x70 && vk <= 0x87:
		return []xproto.Keysym{xproto.Keysym(0xffbe + vk - 0x70)}
	case vk >= 0x60 && vk <= 0x69:
		return []xproto.Keysym{xproto.Keysym(0xffb0 + vk - 0x60)}
	}
	if sym, ok := map[int]xproto.Keysym{
		0x08: 0xff08, 0x09: 0xff09, 0x0d: 0xff0d, 0x10: 0xffe1, 0xa0: 0xffe1, 0xa1: 0xffe2,
		0x11: 0xffe3, 0xa2: 0xffe3, 0xa3: 0xffe4, 0x12: 0xffe9, 0xa4: 0xffe9, 0xa5: 0xffea,
		0x14: 0xffe5, 0x1b: 0xff1b, 0x20: 0x20, 0x21: 0xff55, 0x22: 0xff56, 0x23: 0xff57,
		0x24: 0xff50, 0x25: 0xff51, 0x26: 0xff52, 0x27: 0xff53, 0x28: 0xff54, 0x2d: 0xff63,
		0x2e: 0xffff, 0xba: ';', 0xbb: '=', 0xbc: ',', 0xbd: '-', 0xbe: '.', 0xbf: '/', 0xc0: '`',
		0xdb: '[', 0xdc: '\\', 0xdd: ']', 0xde: '\'', 0xe2: '\\',
	}[vk]; ok {
		return []xproto.Keysym{sym}
	}
	return nil
}

// KeyDown reports whether the physical key for a Windows virtual-key code is held.
func KeyDown(vk int) bool {
	if vk == 0x01 || vk == 0x02 || vk == 0x04 || vk == 0x05 || vk == 0x06 {
		x.mu.Lock()
		defer x.mu.Unlock()
		if !xconn() {
			return false
		}
		root := xproto.Setup(x.conn).DefaultScreen(x.conn).Root
		r, err := xproto.QueryPointer(x.conn, root).Reply()
		if err != nil {
			return false
		}
		button := map[int]uint16{0x01: 1 << 8, 0x02: 1 << 9, 0x04: 1 << 10, 0x05: 1 << 11, 0x06: 1 << 12}[vk]
		return r.Mask&button != 0
	}
	syms := keysymsForVK(vk)
	if len(syms) == 0 {
		return false
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	if !xconn() {
		return false
	}
	setup := xproto.Setup(x.conn)
	first := setup.MinKeycode
	count := byte(setup.MaxKeycode - setup.MinKeycode + 1)
	keymap, err := xproto.GetKeyboardMapping(x.conn, first, count).Reply()
	if err != nil {
		return false
	}
	pressed, err := xproto.QueryKeymap(x.conn).Reply()
	if err != nil {
		return false
	}
	per := int(keymap.KeysymsPerKeycode)
	for i := 0; i < int(count); i++ {
		code := int(first) + i
		if code/8 >= len(pressed.Keys) || pressed.Keys[code/8]&(1<<uint(code%8)) == 0 {
			continue
		}
		for _, got := range keymap.Keysyms[i*per : (i+1)*per] {
			for _, want := range syms {
				if got == want {
					return true
				}
			}
		}
	}
	return false
}

// FineTimer is unnecessary on Linux; Go's monotonic scheduler drives sampling.
func FineTimer(on bool) {}

var soundMu sync.Mutex

// PlayWav plays an in-memory WAV through ALSA's aplay utility when available.
func PlayWav(wav []byte) {
	if len(wav) == 0 {
		return
	}
	p, err := exec.LookPath("aplay")
	if err != nil {
		return
	}
	soundMu.Lock()
	cmd := exec.Command(p, "-q", "-")
	in, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	soundMu.Unlock()
	if err != nil {
		return
	}
	go func() {
		_, _ = in.Write(wav)
		_ = in.Close()
		_ = cmd.Wait()
	}()
}
