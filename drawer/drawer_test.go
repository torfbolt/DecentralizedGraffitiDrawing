package main

import (
	"encoding/json"
	"math"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func stubHTTP(t *testing.T) {
	t.Helper()
	oldClient, oldMetrics := httpClient, MetricsEnabled
	httpClient = &http.Client{}
	MetricsEnabled = false
	t.Cleanup(func() {
		httpClient = oldClient
		MetricsEnabled = oldMetrics
	})
}

func TestToDrawerPixel(t *testing.T) {
	p := InputPixel{X: 19, Y: 401, Color: "b49a7c"}
	got := p.toDrawerPixel()
	if got.X != 19 || got.Y != 401 || got.Color != "b49a7c" {
		t.Fatalf("unexpected drawer pixel: %+v", got)
	}
	if got.Prio != math.MaxUint {
		t.Fatalf("nil prio should map to MAX_UINT, got %d", got.Prio)
	}

	pr := 3
	p2 := InputPixel{X: 1, Y: 2, Color: "ff0000", Prio: &pr}
	if got := p2.toDrawerPixel(); got.Prio != 3 {
		t.Fatalf("prio should be carried over, got %d", got.Prio)
	}
}

func TestColor2Energy(t *testing.T) {
	cases := map[string]uint{
		"000000": 0,
		"ffffff": 3 * 255 * 255,
		"ff0000": 255 * 255,
		"010203": 1*1 + 2*2 + 3*3,
	}
	for color, want := range cases {
		if got := color2Energy(color); got != want {
			t.Errorf("color2Energy(%s) = %d, want %d", color, got, want)
		}
	}
}

func TestGetGraffiti(t *testing.T) {
	got := getGraffiti(DrawerPixel{X: 19, Y: 401, Color: "b49a7c"})
	if want := "gw:019401b49a7c"; got != want {
		t.Errorf("getGraffiti = %q, want %q", got, want)
	}
}

func TestGetGraffitiTemplate(t *testing.T) {
	old := ConsensusClient
	t.Cleanup(func() { ConsensusClient = old })

	cases := map[string]string{
		"lighthouse": `default: %s`,
		"prysm":      `default: "%s"` + "\n",
		"teku":       "%s",
		"nimbus":     "%s",
	}
	for client, want := range cases {
		ConsensusClient = client
		if got := getGraffitiTemplate(); got != want {
			t.Errorf("template for %s = %q, want %q", client, got, want)
		}
	}
}

func TestWriteGraffitiFile(t *testing.T) {
	oldClient, oldOut := ConsensusClient, OutputFile
	t.Cleanup(func() {
		ConsensusClient, OutputFile = oldClient, oldOut
	})

	cases := map[string]string{
		"lighthouse": "default: gw:001002ff0000\n",
		"prysm":      "default: \"gw:001002ff0000\"\n\n",
		"teku":       "gw:001002ff0000\n",
	}
	for client, want := range cases {
		ConsensusClient = client
		OutputFile = filepath.Join(t.TempDir(), "graffiti.txt")
		if !writeGraffiti("gw:001002ff0000") {
			t.Fatalf("%s: writeGraffiti reported failure", client)
		}
		data, err := os.ReadFile(OutputFile)
		if err != nil {
			t.Fatalf("%s: %s", client, err)
		}
		if string(data) != want {
			t.Errorf("%s: file content = %q, want %q", client, string(data), want)
		}
	}
}

func TestSetNimbusGraffiti(t *testing.T) {
	stubHTTP(t)
	oldURL := NimbusURL
	t.Cleanup(func() { NimbusURL = oldURL })

	var gotBody, gotType string
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		gotType = r.Header.Get("Content-Type")
		buf := make([]byte, 64)
		n, _ := r.Body.Read(buf)
		gotBody = string(buf[:n])
		w.WriteHeader(http.StatusOK)
	}))
	defer ok.Close()

	NimbusURL = ok.URL
	if err := setNimbusGraffiti("default: gw:001002ff0000"); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if gotType != "text/plain" {
		t.Errorf("content type = %q, want text/plain", gotType)
	}
	if gotBody != "default: gw:001002ff0000" {
		t.Errorf("body = %q", gotBody)
	}

	fail := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer fail.Close()
	NimbusURL = fail.URL
	if err := setNimbusGraffiti("x"); err == nil {
		t.Error("expected error on 500 response")
	}
}

func TestWriteGraffitiNimbus(t *testing.T) {
	stubHTTP(t)
	oldClient, oldURL := ConsensusClient, NimbusURL
	t.Cleanup(func() {
		ConsensusClient, NimbusURL = oldClient, oldURL
	})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	ConsensusClient = "nimbus"
	NimbusURL = srv.URL + "/"
	if !writeGraffiti("hello") {
		t.Fatal("writeGraffiti via nimbus reported failure")
	}
}

func TestIsMyValidator(t *testing.T) {
	validators := []uint{1, 42, 321}
	if !isMyValidator(42, validators) || !isMyValidator(1, validators) {
		t.Error("known indices should match")
	}
	if isMyValidator(7, validators) || isMyValidator(42, nil) {
		t.Error("unknown index should not match")
	}
}

func TestGuessCurrentSlot(t *testing.T) {
	genesis := time.Date(2020, 12, 1, 12, 0, 0, 0, time.UTC)
	want := uint(math.Round(time.Since(genesis).Seconds() / 12))
	got := guessCurrentSlot()
	if int64(got)-int64(want) > 60 || int64(want)-int64(got) > 60 {
		t.Errorf("guessCurrentSlot() = %d, want ~%d", got, want)
	}
}

func wallPixel(x, y uint, color string, slot uint, validator uint) GraffitiWallPixel {
	return GraffitiWallPixel{Color: color, Slot: slot, Validator: validator, X: x, Y: y}
}

func inputPixel(x, y uint, color string, prio *int) InputPixel {
	return InputPixel{X: x, Y: y, Color: color, Prio: prio}
}

func TestComputeTodo(t *testing.T) {
	const curSlot = 10000
	wall := []GraffitiWallPixel{
		wallPixel(1, 1, "ff0000", 9000, 42),
		wallPixel(2, 2, "00ff00", 100, 7),
		wallPixel(3, 3, "ffffff", 9500, 7),
		wallPixel(5, 5, "ff0000", 9999, 7),
		wallPixel(7, 7, "00ff00", 5000, 7),
	}
	input := []InputPixel{
		inputPixel(1, 1, "FF0000", nil),
		inputPixel(2, 2, "00ff00", nil),
		inputPixel(3, 3, "ffffff", nil),
		inputPixel(4, 4, "ffffff", nil),
		inputPixel(5, 5, "ff0000", nil),
		inputPixel(6, 6, "xyz123", nil),
		inputPixel(1000, 1, "000000", nil),
		inputPixel(7, 7, "ff0000", nil),
		inputPixel(8, 8, "ff0000", nil),
	}
	prio := 0
	input[7] = inputPixel(7, 7, "ff0000", &prio)

	stats := computeTodo(curSlot, wall, input, []uint{42})

	if len(stats.Todo) != 2 {
		t.Errorf("Todo = %d, want 2", len(stats.Todo))
	} else {
		got := map[uint]bool{}
		for _, tp := range stats.Todo {
			got[tp.X] = true
			if tp.X == 7 && tp.Prio != 0 {
				t.Errorf("prio-7 pixel = %+v, want Prio 0", tp)
			}
			if tp.X == 8 && tp.Prio != math.MaxUint {
				t.Errorf("prio-8 pixel = %+v, want MAX_UINT", tp)
			}
		}
		if !got[7] || !got[8] {
			t.Errorf("todo pixels = %+v, want X 7 and 8", stats.Todo)
		}
	}
	if stats.Completed != 4 {
		t.Errorf("Completed = %d, want 4", stats.Completed)
	}
	if stats.Skipped != 1 || stats.TodoWhite != 1 {
		t.Errorf("Skipped/TodoWhite = %d/%d, want 1/1", stats.Skipped, stats.TodoWhite)
	}
	if stats.Wrong != 1 {
		t.Errorf("Wrong = %d, want 1", stats.Wrong)
	}
	if stats.TotalWhite != 2 {
		t.Errorf("TotalWhite = %d, want 2", stats.TotalWhite)
	}
	if stats.PixelsPerDayGlobal != 4 {
		t.Errorf("PixelsPerDayGlobal = %d, want 4 (slots 9000/9500/9999/5000)", stats.PixelsPerDayGlobal)
	}
	if stats.PixelsPerDayRPL != 3 {
		t.Errorf("PixelsPerDayRPL = %d, want 3 (recent matching pixels)", stats.PixelsPerDayRPL)
	}
	if stats.MyPixels["42"] != 1 {
		t.Errorf("MyPixels = %v, want 42 -> 1", stats.MyPixels)
	}
}

func TestComputeTodoWrongColor(t *testing.T) {
	wall := []GraffitiWallPixel{wallPixel(10, 20, "00ff00", 9990, 1)}
	input := []InputPixel{inputPixel(10, 20, "ff0000", nil)}

	stats := computeTodo(10000, wall, input, nil)

	if stats.Wrong != 1 {
		t.Errorf("Wrong = %d, want 1", stats.Wrong)
	}
	if len(stats.Todo) != 1 || stats.Todo[0].Prio != math.MaxUint {
		t.Errorf("Todo = %+v, want one pixel with MAX_UINT prio", stats.Todo)
	}
	if stats.Completed != 0 {
		t.Errorf("Completed = %d, want 0", stats.Completed)
	}
}

func TestComputeTodoRocketpoolFixture(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "rocketpool", "graffiti.json"))
	if err != nil {
		t.Skipf("fixture unavailable: %s", err)
	}
	var input []InputPixel
	if err := json.Unmarshal(data, &input); err != nil {
		t.Fatalf("fixture parse: %s", err)
	}
	if len(input) == 0 {
		t.Fatal("fixture empty")
	}

	stats := computeTodo(guessCurrentSlot(), nil, input, nil)

	white := 0
	for _, p := range input {
		if p.Color == "ffffff" {
			white++
		}
	}
	if stats.TotalWhite != white {
		t.Errorf("TotalWhite = %d, fixture whites = %d", stats.TotalWhite, white)
	}
	if len(stats.Todo)+stats.Skipped != len(input) {
		t.Errorf("Todo+Skipped = %d+%d, input = %d", len(stats.Todo), stats.Skipped, len(input))
	}
	if stats.Completed != 0 || stats.Wrong != 0 {
		t.Errorf("empty wall should leave nothing completed/wrong, got %d/%d", stats.Completed, stats.Wrong)
	}
}

func TestGetRandomPixelRespectsPriority(t *testing.T) {
	data := []DrawerPixel{
		{X: 1, Y: 1, Color: "ff0000", Prio: 5},
		{X: 2, Y: 2, Color: "00ff00", Prio: 0},
		{X: 3, Y: 3, Color: "0000ff", Prio: 2},
		{X: 4, Y: 4, Color: "ffff00", Prio: 0},
		{X: 5, Y: 5, Color: "ff00ff", Prio: 1},
	}
	r := rand.New(rand.NewSource(42))
	allowed := map[uint]bool{2: true, 4: true}
	for i := 0; i < 200; i++ {
		p := getRandomPixel(data, false, r)
		if p.Prio != 0 {
			t.Fatalf("iteration %d: picked prio %d, want 0", i, p.Prio)
		}
		if !allowed[p.X] {
			t.Fatalf("iteration %d: picked pixel outside prio-0 set: %+v", i, p)
		}
	}
}

func TestGetRandomPixelWeightedBias(t *testing.T) {
	data := []DrawerPixel{
		{X: 1, Y: 1, Color: "000000", Prio: 0},
		{X: 2, Y: 2, Color: "ffffff", Prio: 0},
	}
	r := rand.New(rand.NewSource(7))
	dark := 0
	white := 0
	for i := 0; i < 2000; i++ {
		p := getRandomPixel(data, true, r)
		if p.Color == "000000" {
			dark++
		} else {
			white++
		}
	}
	if white > 100 {
		t.Errorf("white picked %d times in 2000, want far fewer (weight 1 vs 195076)", white)
	}
	if dark == 0 {
		t.Error("dark color should dominate")
	}

	equal := []DrawerPixel{
		{X: 1, Y: 1, Color: "ff0000", Prio: 0},
		{X: 2, Y: 2, Color: "ff0000", Prio: 0},
	}
	r2 := rand.New(rand.NewSource(11))
	seen := map[uint]bool{}
	for i := 0; i < 200; i++ {
		seen[getRandomPixel(equal, true, r2).X] = true
	}
	if len(seen) != 2 {
		t.Errorf("equal-weight colors should both be reachable, saw %v", seen)
	}
}

func TestGetJson(t *testing.T) {
	stubHTTP(t)

	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"Status":"OK","Data":[{"Color":"ff0000","X":1,"Y":2}]}`))
	}))
	defer ok.Close()

	var wall GraffitiWall
	if err := getJson(ok.URL+"/graffitiwall", &wall); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}
	if wall.Status != "OK" || len(wall.Data) != 1 || wall.Data[0].Color != "ff0000" {
		t.Fatalf("decoded wall = %+v", wall)
	}

	notFound := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer notFound.Close()

	target := &GraffitiWall{}
	if err := getJson(notFound.URL, target); err != nil {
		t.Errorf("non-2xx should be tolerated, got error %s", err)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("not json"))
	}))
	defer bad.Close()
	if err := getJson(bad.URL, &GraffitiWall{}); err == nil {
		t.Error("expected decode error for malformed body")
	}
}

func TestFetchGraffitiWall(t *testing.T) {
	stubHTTP(t)
	oldURL, oldCache := BeaconURL, wallCache
	t.Cleanup(func() {
		BeaconURL, wallCache = oldURL, oldCache
	})

	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/graffitiwall" {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.Write([]byte(`{"Status":"OK","Data":[{"Color":"ff0000","Slot":1,"Validator":0,"X":3,"Y":4}]}`))
	}))
	defer ok.Close()

	BeaconURL = ok.URL + "/api/v1"
	wallCache = nil
	if !fetchGraffitiWall() {
		t.Fatal("fetchGraffitiWall should succeed")
	}
	if wallCache == nil || len(wallCache.Data) != 1 {
		t.Fatalf("wallCache = %+v", wallCache)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"Status":"ERR"}`))
	}))
	defer bad.Close()
	BeaconURL = bad.URL
	wallCache = nil
	if fetchGraffitiWall() {
		t.Fatal("fetchGraffitiWall should fail on non-OK status")
	}
	if wallCache != nil {
		t.Error("wallCache must stay untouched on failure")
	}
}
