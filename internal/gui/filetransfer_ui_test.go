package gui

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Gonglja/LanMouse/internal/config"
	"github.com/Gonglja/LanMouse/internal/filetransfer"
	"github.com/egoist/mygo/ui"
)

func TestFileTransferPageClientAndServer(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1100, 760)

	if err := tt.Click("Client"); err != nil {
		t.Fatalf("click client tab: %v", err)
	}
	if err := tt.Click("File transfer"); err != nil {
		t.Fatalf("open file transfer page: %v", err)
	}
	texts := joined(tt)
	for _, want := range []string{
		"Send files",
		"Drag files or folders from your computer and drop them onto a target below.",
		"Drop files here to send them to the server.",
		"Received files",
		"No files received yet.",
	} {
		if !strings.Contains(texts, want) {
			t.Fatalf("client file transfer page missing %q: %s", want, texts)
		}
	}

	if err := tt.Click("Server"); err != nil {
		t.Fatalf("click server tab: %v", err)
	}
	if err := tt.Click("File transfer"); err != nil {
		t.Fatalf("open server file transfer page: %v", err)
	}
	texts = joined(tt)
	if !strings.Contains(texts, "No computers connected. Start the server and connect a client to send files.") {
		t.Fatalf("server file transfer page missing empty state: %s", texts)
	}
	a.connectedClients.Set([]string{"laptop", "phone"})
	tt.Frame()
	texts = joined(tt)
	for _, want := range []string{
		"Drop files here to send to laptop.",
		"Drop files here to send to phone.",
	} {
		if !strings.Contains(texts, want) {
			t.Fatalf("server file transfer page missing drop target %q: %s", want, texts)
		}
	}
}

func TestFileDropOnClientTargetReportsErrorWithoutCore(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if err := tt.Click("Client"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("File transfer"); err != nil {
		t.Fatal(err)
	}
	r, ok := tt.Find("Drop files here to send them to the server.")
	if !ok {
		t.Fatal("client drop target not found")
	}
	path := filepath.Join(t.TempDir(), "note.txt")
	if took := tt.DropFiles(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, path); !took {
		t.Fatal("drop target did not accept dropped files")
	}
	tt.Frame()
	// The core is not running in this unit test, so the drop reports a notice.
	if !strings.Contains(joined(tt), "core is not running") {
		t.Fatalf("drop did not surface core error: %s", joined(tt))
	}
}

func TestReceivedFilesInboxListsNames(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files := []string{filepath.Join(dir, "report.pdf"), filepath.Join(dir, "photos")}
	a.receivedFiles.Set([]filetransfer.ReceivedFile{{ID: 7, Peer: "laptop", Files: files}})
	tt := ui.NewTester(a.view, 1100, 760)
	if err := tt.Click("File transfer"); err != nil {
		t.Fatal(err)
	}
	texts := joined(tt)
	for _, want := range []string{"From laptop", "report.pdf, photos", "Drag to save"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("received files inbox missing %q: %s", want, texts)
		}
	}
	if got := receivedFileNames(files); got != "report.pdf, photos" {
		t.Fatalf("receivedFileNames = %q", got)
	}
}

func TestDragDropFileTransferTranslations(t *testing.T) {
	prev := currentUILang()
	t.Cleanup(func() { setUILang(prev) })
	setUILang("zh-Hans")
	for _, key := range []string{
		"File transfer",
		"Send files",
		"Drag files or folders from your computer and drop them onto a target below.",
		"Drop files here",
		"Drop files here to send them to the server.",
		"Drop files here to send to %s.",
		"Sent %d item(s) to %s",
		"No computers connected. Start the server and connect a client to send files.",
		"Received files",
		"Files received from other computers stay in this inbox for this session. Drag an item out to save a copy.",
		"From %s",
		"Drag to save",
	} {
		if tr(key) == key {
			t.Fatalf("missing zh-Hans translation for %q", key)
		}
	}
	setUILang("en")
}

func TestFloatingBallViewListsDevices(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	a.connectedClients.Set([]string{"laptop", "phone"})
	tt := ui.NewTester(a.floatingBallView, ballWindowWidth, 500)
	texts := joined(tt)
	for _, want := range []string{"laptop", "phone", "⇩"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("floating device list missing %q: %s", want, texts)
		}
	}
	if strings.Contains(texts, "No computers connected") {
		t.Fatalf("floating device list should not show empty state: %s", texts)
	}

	client, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	client.role.Set("client")
	ct := ui.NewTester(client.floatingBallView, ballWindowWidth, 500)
	if texts := joined(ct); !strings.Contains(texts, "Server") || !strings.Contains(texts, "Not connected.") {
		t.Fatalf("disconnected client list missing placeholder: %s", texts)
	}
	client.serverOnline.Set(true)
	ct = ui.NewTester(client.floatingBallView, ballWindowWidth, 500)
	if texts := joined(ct); !strings.Contains(texts, "Server") || !strings.Contains(texts, "⇩") {
		t.Fatalf("client floating list missing server target: %s", texts)
	}
}

func TestFloatingBallViewWithoutConnectedClients(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.floatingBallView, ballWindowWidth, 500)
	if texts := joined(tt); !strings.Contains(texts, "No computers connected") {
		t.Fatalf("empty floating list missing empty state: %s", texts)
	}
	if got := a.deviceRowCount(); got != 1 {
		t.Fatalf("empty device row count = %d, want 1", got)
	}
	a.connectedClients.Set([]string{"laptop", "phone"})
	if got := a.deviceRowCount(); got != 2 {
		t.Fatalf("device row count = %d, want 2", got)
	}
	client, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	client.role.Set("client")
	if got := client.deviceRowCount(); got != 1 {
		t.Fatalf("client device row count = %d, want 1", got)
	}
}

func TestBallWindowHeightRowsAndMessage(t *testing.T) {
	card := ballCardPadding * 2
	header := card + ballHeaderHeight + ballRowGap
	if got, want := ballWindowHeight(1, false), header+ballRowHeight; got != want {
		t.Fatalf("height(1,false) = %d, want %d", got, want)
	}
	if got, want := ballWindowHeight(2, false), header+2*ballRowHeight+ballRowGap; got != want {
		t.Fatalf("height(2,false) = %d, want %d", got, want)
	}
	if got, want := ballWindowHeight(2, true), header+2*ballRowHeight+2*ballRowGap+ballMsgHeight; got != want {
		t.Fatalf("height(2,true) = %d, want %d", got, want)
	}
	if got, want := ballWindowHeight(0, false), header+ballRowHeight; got != want {
		t.Fatalf("height(0,false) = %d, want %d", got, want)
	}
}

func TestFloatingBallFileChooserTitleTranslation(t *testing.T) {
	prev := currentUILang()
	t.Cleanup(func() { setUILang(prev) })
	setUILang("zh-Hans")
	if got := tr("Choose files to send"); got == "Choose files to send" || got == "" {
		t.Fatalf("missing zh-Hans translation for file chooser title: %q", got)
	}
	setUILang("en")
}

func TestFloatingBallViewShowsTransferProgress(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	a.connectedClients.Set([]string{"laptop", "phone"})
	all := []filetransfer.Progress{
		{ID: 1, Direction: filetransfer.DirectionSend, Peer: "laptop", Done: 45, Total: 100, State: filetransfer.TransferActive},
		{ID: 2, Direction: filetransfer.DirectionReceive, Peer: "phone", Done: 10, Total: 10, State: filetransfer.TransferDone},
	}
	if got := countActiveTransfers(all); got != 1 {
		t.Fatalf("active transfers = %d, want 1", got)
	}
	active := activeTransfersOf(all)
	a.activeTransfers.Set(active)
	if got := a.deviceProgress("laptop", active); got < 0.44 || got > 0.46 {
		t.Fatalf("laptop progress = %v, want 0.45", got)
	}
	if got := a.deviceProgress("phone", active); got != -1 {
		t.Fatalf("phone progress = %v, want -1", got)
	}
	tt := ui.NewTester(a.floatingBallView, ballWindowWidth, 400)
	texts := joined(tt)
	for _, want := range []string{"laptop", "45%", "phone", "⇩"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("floating widget missing %q: %s", want, texts)
		}
	}
	if strings.Contains(texts, "Receiving from phone") {
		t.Fatalf("finished transfer should not show progress: %s", texts)
	}

	client, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	client.role.Set("client")
	if got := client.deviceProgress("Server", active); got < 0.44 || got > 0.46 {
		t.Fatalf("client progress = %v, want 0.45", got)
	}
}

func TestTransferBarVisibleOnOtherPages(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	a.transfers.Set([]filetransfer.Progress{{
		ID: 1, Direction: filetransfer.DirectionSend, Peer: "laptop", Done: 45, Total: 100, State: filetransfer.TransferActive,
	}})
	tt := ui.NewTester(a.view, 1100, 760)
	texts := joined(tt)
	if !strings.Contains(texts, "File transfers") || !strings.Contains(texts, "Sending to laptop") {
		t.Fatalf("overview should show the active transfer bar: %s", texts)
	}
}

func TestSettingsExposeFileTransferOptions(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	settings := filepath.Join(t.TempDir(), "settings.yaml")
	a, err := New(settings)
	if err != nil {
		t.Fatal(err)
	}
	if !a.floatingBall.Peek() {
		t.Fatal("floating ball should be enabled by default")
	}
	if a.receiveMode.Peek() != filetransfer.ReceiveModeInbox {
		t.Fatalf("default receive mode = %q", a.receiveMode.Peek())
	}
	tt := ui.NewTester(a.view, 1100, 760)
	if err := tt.Click("Settings"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	texts := joined(tt)
	for _, want := range []string{"File transfer", "Desktop device widget", "Receive mode", "Receive folder", "Choose folder"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("settings page missing %q: %s", want, texts)
		}
	}
	a.floatingBall.Set(false)
	a.receiveMode.Set(filetransfer.ReceiveModeForce)
	a.receiveDir.Set(filepath.Join(t.TempDir(), "received"))
	if err := a.applySettingsFromSignals(); err != nil {
		t.Fatal(err)
	}
	v := a.manager.Values
	if v.Bool(config.KeyCoreFloatingBall, true) {
		t.Fatal("floating ball setting was not saved")
	}
	if got := v.Get(config.KeyFileTransferReceiveMode); got != filetransfer.ReceiveModeForce {
		t.Fatalf("receive mode saved = %q", got)
	}
	if got := v.Get(config.KeyFileTransferReceiveDir); got != a.receiveDir.Peek() {
		t.Fatalf("receive dir saved = %q", got)
	}
}

func TestFileTransferPendingConfirmationUI(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files := []string{filepath.Join(dir, "report.pdf")}
	a.receivedFiles.Set([]filetransfer.ReceivedFile{{ID: 9, Peer: "laptop", Files: files, Pending: true}})
	tt := ui.NewTester(a.view, 1100, 760)
	if err := tt.Click("File transfer"); err != nil {
		t.Fatal(err)
	}
	texts := joined(tt)
	for _, want := range []string{"From laptop", "report.pdf", "Pending confirmation", "Accept", "Reject"} {
		if !strings.Contains(texts, want) {
			t.Fatalf("pending transfer UI missing %q: %s", want, texts)
		}
	}
}

func TestBallSwapReordersWithoutDeadlock(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	settingsFile := filepath.Join(t.TempDir(), "settings.yaml")
	a, err := New(settingsFile)
	if err != nil {
		t.Fatal(err)
	}
	a.connectedClients.Set([]string{"laptop", "phone"})
	done := make(chan bool, 1)
	go func() { done <- a.ballSwap("laptop", 1) }()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("ballSwap returned false for a valid swap")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("ballSwap deadlocked while dragging a device row")
	}
	if got := a.connectedClients.Peek(); !slices.Equal(got, []string{"phone", "laptop"}) {
		t.Fatalf("clients after swap = %v, want [phone laptop]", got)
	}
	m, err := config.Open(settingsFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Values.Get(config.KeyCoreBallDeviceOrder); got != "phone,laptop" {
		t.Fatalf("saved device order = %q, want %q", got, "phone,laptop")
	}
}

func TestBallSelectionClickWithoutDrag(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	a.role.Set("server")
	a.mode.Set("server")
	a.connectedClients.Set([]string{"laptop", "phone"})
	var laptop, phone rowGesture
	a.rowPointer("laptop", ui.PointerEvent{Kind: ui.PointerPress, Window: ui.Point{Y: 10}}, &laptop)
	a.rowPointer("laptop", ui.PointerEvent{Kind: ui.PointerRelease, Window: ui.Point{Y: 10}}, &laptop)
	if !a.ballRowSelected("laptop") {
		t.Fatal("plain click should select the row")
	}
	// A press that turns into a drag must reorder without toggling selection.
	a.rowPointer("phone", ui.PointerEvent{Kind: ui.PointerPress, Window: ui.Point{Y: 50}}, &phone)
	a.rowPointer("phone", ui.PointerEvent{Kind: ui.PointerMove, Window: ui.Point{Y: 10}}, &phone)
	a.rowPointer("phone", ui.PointerEvent{Kind: ui.PointerRelease, Window: ui.Point{Y: 10}}, &phone)
	if a.ballRowSelected("phone") {
		t.Fatal("dragging a row should not toggle its selection")
	}
	if got := a.connectedClients.Peek(); !slices.Equal(got, []string{"phone", "laptop"}) {
		t.Fatalf("clients after dragging phone = %v, want reordered [phone laptop]", got)
	}
}

func TestBallTargetsKeepsDeviceNamedServer(t *testing.T) {
	prev := currentUILang()
	setUILang("en")
	t.Cleanup(func() { setUILang(prev) })
	a, err := New(filepath.Join(t.TempDir(), "settings.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	a.role.Set("server")
	a.mode.Set("server")
	a.connectedClients.Set([]string{"Server"})
	if got := a.ballTargets("Server"); !slices.Equal(got, []string{"Server"}) {
		t.Fatalf("ballTargets(Server) = %v, want [Server]", got)
	}
}

func TestFloatingBallTranslations(t *testing.T) {
	prev := currentUILang()
	t.Cleanup(func() { setUILang(prev) })
	setUILang("zh-Hans")
	for _, key := range []string{
		"Desktop floating ball",
		"Show a floating ball on the desktop. Drag files onto it to send them to a device.",
		"Desktop device widget",
		"Show connected devices on the desktop. Drag files onto a device to send them.",
		"Send files to",
		"Drop here",
		"No computers connected",
		"Drop files onto a computer below.",
		"Sending %d item(s) to %s",
		"Receive mode",
		"Receive into inbox automatically",
		"Ask before keeping received files",
		"Force receive into a folder",
		"Receive folder",
		"Inbox folder",
		"Leave empty to use the inbox",
		"Choose folder",
		"Choose receive folder",
		"Folder for forced receives. Leave empty to use the inbox.",
		"File transfer settings take effect after restarting the core.",
		"Pending confirmation",
		"Accept",
	} {
		if tr(key) == key {
			t.Fatalf("missing zh-Hans translation for %q", key)
		}
	}
	setUILang("en")
}
