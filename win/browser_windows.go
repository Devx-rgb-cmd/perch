package win

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const browserID = "SkimmerHTML"

// RegisterBrowser tells Windows, for this person only, that Skimmer can open web pages.
// The person still has to choose it in Settings. root is "Software", or a spare key when testing.
func RegisterBrowser(root, exe string) error {
	open := `"` + exe + `" -- "%1"`
	client := root + `\Clients\StartMenuInternet\Skimmer`
	about := client + `\Capabilities`
	class := root + `\Classes\` + browserID
	for _, x := range [][3]string{
		{class, "", "Web page"},
		{class, "FriendlyTypeName", "Web page"},
		{class + `\DefaultIcon`, "", exe + ",0"},
		{class + `\shell\open\command`, "", open},
		{client, "", "Skimmer"},
		{client + `\DefaultIcon`, "", exe + ",0"},
		{client + `\shell\open\command`, "", `"` + exe + `"`},
		{about, "ApplicationName", "Skimmer"},
		{about, "ApplicationDescription", "A web browser for you and for AI"},
		{about, "ApplicationIcon", exe + ",0"},
		{about + `\StartMenu`, "StartMenuInternet", "Skimmer"},
		{about + `\URLAssociations`, "http", browserID},
		{about + `\URLAssociations`, "https", browserID},
		{about + `\FileAssociations`, ".htm", browserID},
		{about + `\FileAssociations`, ".html", browserID},
		{root + `\RegisteredApplications`, "Skimmer", about},
	} {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, x[0], registry.SET_VALUE)
		if err != nil {
			return err
		}
		err = k.SetStringValue(x[1], x[2])
		k.Close()
		if err != nil {
			return err
		}
	}
	shell32.NewProc("SHChangeNotify").Call(0x08000000, 0, 0, 0) // what opens what has changed
	return nil
}

// BrowserCommand is what Windows was told to run for a web page, or nothing if it was never told.
func BrowserCommand(root string) string {
	k, err := registry.OpenKey(registry.CURRENT_USER, root+`\Classes\`+browserID+`\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	s, _, _ := k.GetStringValue("")
	return s
}

// IsBrowser is whether links from other programs open in Skimmer now.
func IsBrowser() bool {
	b := make([]uint16, 260)
	n := uint32(len(b))
	r, _, _ := windows.NewLazySystemDLL("shlwapi.dll").NewProc("AssocQueryStringW").Call(0, 20, u16("https"), 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)))
	return r == 0 && windows.UTF16ToString(b) == browserID
}

// Hotkey makes a key work from any program. No key turns it off. It has to run on the window thread.
func (x *Window) Hotkey(id int, mods, key uint32) error {
	P("UnregisterHotKey").Call(uintptr(x.H), uintptr(id))
	if key == 0 {
		return nil
	}
	if r, _, err := P("RegisterHotKey").Call(uintptr(x.H), uintptr(id), uintptr(mods|0x4000), uintptr(key)); r == 0 {
		return err
	}
	return nil
}

func (x *Window) Minimized() bool { m, _, _ := P("IsIconic").Call(uintptr(x.H)); return m != 0 }

// Press taps a key, such as the ones on a keyboard that control music.
func Press(key byte) {
	P("keybd_event").Call(uintptr(key), 0, 1, 0)
	P("keybd_event").Call(uintptr(key), 0, 3, 0)
}
