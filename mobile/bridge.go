package mobile

// Bridge is implemented by the Android Kotlin layer.
// Integer parameter types are int (not uint16/uint32) because gobind only
// supports int for Java-implemented interfaces.
type Bridge interface {
	ScreenWidth() int
	ScreenHeight() int
	MoveCursor(x, y int)
	MouseDown(button int)
	MouseUp(button int)
	Wheel(dx, dy int)
	SynthesizeKey(keyID, mask int, keyUp, isRepeat bool)
	ReleaseAllKeys()
	ActiveModifiers() int
	Clipboard(format int) []byte
	SetClipboard(format int, data []byte)
	SetPointerVisible(visible bool)
	Log(message string)
}

// StatusListener receives session state transitions.
type StatusListener interface {
	OnStatus(state, detail string)
}

// Config holds the manual connection settings from the Android UI.
type Config struct {
	Host    string
	Port    int
	Name    string
	DataDir string
}
