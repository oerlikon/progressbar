package progressbar

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	termWidth = func(w io.Writer) (int, error) {
		return 0, os.ErrPermission
	}
	os.Exit(m.Run())
}

func OptionClock(clock func() time.Time) Option {
	return func(p *ProgressBar) {
		p.config.now = clock
	}
}

func BenchmarkRenderSimple(b *testing.B) {
	bar := New64(1e8, OptionWriter(io.Discard), OptionShowIts(),
		OptionDescription("£"))
	for b.Loop() {
		bar.Add(1)
	}
}

func BenchmarkRenderTricky(b *testing.B) {
	bar := New64(1e8, OptionWriter(io.Discard), OptionShowIts(),
		OptionDescription("这是一个つの测试"))
	for b.Loop() {
		bar.Add(1)
	}
}

func TestDefaults(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New(100,
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	clock = clock.Add(1 * time.Second)
	bar.Add(10)
	expect := "" +
		"  0% |                                        | " +
		"\r                                                \r" +
		" 10% |████                                    | "
	assert.Equal(t, co(expect), buf.String())
}

func TestZeroMax(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New(0,
		OptionShowElapsed(),
		OptionShowIts(),
		OptionShowCount(),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	clock = clock.Add(1 * time.Second)
	bar.Add(1)
	clock = clock.Add(1 * time.Second)
	bar.Finish()
	expect := "  0% |                                        | (0/0, 0 it/s) [0s] \n"
	assert.Equal(t, expect, buf.String())
}

func TestAddMax(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New(2,
		OptionShowElapsed(),
		OptionShowIts(),
		OptionShowCount(),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	clock = clock.Add(1 * time.Second)
	bar.Add(1)
	clock = clock.Add(1 * time.Second)
	bar.AddMax(-1)
	expect := "" +
		"  0% |                                        | (0/2, 0 it/s) [0s] " +
		"\r                                                                   \r" +
		" 50% |████████████████████                    | (1/2, 60 it/min) [1s] " +
		"\r                                                                      \r" +
		"100% |████████████████████████████████████████| (1/1, 30 it/min) [2s] "
	assert.Equal(t, co(expect), buf.String())
}

func TestSetMaxInvalid(t *testing.T) {
	bar := New(10, OptionWriter(io.Discard))
	assert.Error(t, bar.SetMax(-5))
	assert.Error(t, bar.AddMax(-11))
	assert.Equal(t, int64(10), bar.Max64())

	spinner := New(-1, OptionWriter(io.Discard))
	assert.Error(t, spinner.SetMax(100))
}

func TestReaderCountsBytesWithEOF(t *testing.T) {
	bar := New(100, OptionWriter(io.Discard))
	// DataErrReader returns the last chunk of data together with io.EOF
	r := NewReader(iotest.DataErrReader(strings.NewReader("hello")), bar)
	n, err := io.Copy(io.Discard, &r)
	assert.NoError(t, err)
	assert.Equal(t, int64(5), n)
	assert.Equal(t, float64(5), bar.State().CurrentBytes)
}

func TestAddExceedsMaxKeepsState(t *testing.T) {
	bar := New(10, OptionWriter(io.Discard))
	assert.Error(t, bar.Add(11))
	assert.NoError(t, bar.Add(5))
	assert.Equal(t, float64(5), bar.State().CurrentBytes)
	assert.Equal(t, 0.5, bar.State().CurrentPercent)
}

func TestRateAtZeroElapsed(t *testing.T) {
	clock := time.Now()
	bar := New(100,
		OptionWidth(10),
		OptionShowIts(),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(io.Discard))
	bar.Add(10) // same instant as New
	assert.Equal(t, " 10% |█         | (0 it/s) ", bar.String())
	clock = clock.Add(1 * time.Second)
	bar.Add(10)
	assert.Equal(t, " 20% |██        | (20 it/s) ", bar.String())
}

func TestResetAfterFinish(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New(100,
		OptionWidth(10),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	clock = clock.Add(1 * time.Second)
	bar.Add(50)
	clock = clock.Add(1 * time.Second)
	bar.Finish()
	bar.Reset()
	clock = clock.Add(1 * time.Second)
	bar.Add(10)
	expect := "" +
		"  0% |          | " +
		"\r                  \r" +
		" 50% |█████     | " +
		"\r                  \r" +
		"100% |██████████| \n" +
		" 10% |█         | "
	assert.Equal(t, co(expect), buf.String())
}

func TestOptionShowCount(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New(100,
		OptionWidth(10),
		OptionShowCount(),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	clock = clock.Add(1 * time.Second)
	bar.Add(10)
	expect := "" +
		"  0% |          | (0/100) " +
		"\r                          \r" +
		" 10% |█         | (10/100) "
	assert.Equal(t, co(expect), buf.String())
}

func TestOptionShowIts(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New(100,
		OptionWidth(10),
		OptionShowIts(),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	clock = clock.Add(1 * time.Second)
	bar.Add(10)
	expect := "" +
		"  0% |          | (0 it/s) " +
		"\r                           \r" +
		" 10% |█         | (10 it/s) "
	assert.Equal(t, co(expect), buf.String())
}

func TestOptionShowBytes(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New(100,
		OptionWidth(10),
		OptionShowBytes(),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	clock = clock.Add(1 * time.Millisecond)
	bar.Add(10)
	expect := "" +
		"  0% |          | " +
		"\r                  \r" +
		" 10% |█         | (10 KB/s) "
	assert.Equal(t, co(expect), buf.String())
}

func TestOptionShowCountWithIts(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New(100,
		OptionWidth(10),
		OptionShowCount(),
		OptionShowIts(),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	clock = clock.Add(1 * time.Second)
	bar.Add(10)
	expect := "" +
		"  0% |          | (0/100, 0 it/s) " +
		"\r                                  \r" +
		" 10% |█         | (10/100, 10 it/s) "
	assert.Equal(t, co(expect), buf.String())
}

func TestOptionShowCountWithBytes(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New(100,
		OptionWidth(10),
		OptionShowCount(),
		OptionShowBytes(),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	clock = clock.Add(1 * time.Second)
	bar.Add(10)
	expect := "" +
		"  0% |          | (0/100 B) " +
		"\r                            \r" +
		" 10% |█         | (10/100 B, 10 B/s) "
	assert.Equal(t, co(expect), buf.String())
}

func TestOptionTotalRate(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New(100000000,
		OptionWidth(10),
		OptionShowCount(),
		OptionShowBytes(),
		OptionShowElapsed(),
		OptionTotalRate(),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	clock = clock.Add(1 * time.Second)
	bar.Add(50000000)
	clock = clock.Add(1 * time.Second)
	bar.Set(10000000)
	expect := "" +
		"  0% |          | (0/100 MB) [0s] " +
		"\r                                  \r" +
		" 50% |█████     | (50/100 MB, 50 MB/s) [1s] " +
		"\r                                            \r" +
		" 10% |█         | (10/100 MB, 5.0 MB/s) [2s] "
	assert.Equal(t, co(expect), buf.String())
}

func TestFinish(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New(100,
		OptionWidth(10),
		OptionShowCount(),
		OptionShowBytes(),
		OptionShowIts(),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	clock = clock.Add(1 * time.Millisecond)
	bar.Finish()
	expect := "" +
		"  0% |          | (0/100 B, 0 it/s) " +
		"\r                                    \r" +
		"100% |██████████| (100/100 B, 100 KB/s, 100000 it/s) \n"
	assert.Equal(t, co(expect), buf.String())
}

func TestBarSlowAdd(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New(100,
		OptionWidth(10),
		OptionShowIts(),
		OptionShowRemaining(),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	clock = clock.Add(3 * time.Second)
	bar.Add(1)
	assert.Contains(t, buf.String(), "1%")
	assert.Contains(t, buf.String(), "20 it/min")
	assert.Contains(t, buf.String(), "[3s:")
}

func TestBarSmallBytes(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New64(100000000,
		OptionShowBytes(),
		OptionShowCount(),
		OptionWidth(10),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	for i := 1; i < 10; i++ {
		clock = clock.Add(100 * time.Millisecond)
		bar.Add(1000)
	}
	assert.Contains(t, buf.String(), "9.0 KB/100 MB")
	for i := 1; i < 10; i++ {
		clock = clock.Add(10 * time.Millisecond)
		bar.Add(1000000)
	}
	assert.Contains(t, buf.String(), "9.0/100 MB")
}

func TestBarFastBytes(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New64(1e8,
		OptionShowBytes(),
		OptionShowCount(),
		OptionWidth(10),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	clock = clock.Add(time.Millisecond)
	bar.Add(2e7)
	assert.Contains(t, buf.String(), " GB/s)")
}

func TestBar(t *testing.T) {
	bar := New(0, OptionWriter(io.Discard))
	if err := bar.Add(1); err == nil {
		t.Error("should have an error for 0 bar")
	}
	bar = New(10, OptionWriter(io.Discard))
	if err := bar.Add(11); err == nil {
		t.Error("should have an error for adding > bar")
	}
}

func TestState(t *testing.T) {
	bar := New(100, OptionWidth(10), OptionWriter(io.Discard))
	bar.Add(10)
	s := bar.State()
	if s.CurrentPercent != 0.1 {
		t.Error(s)
	}
}

func TestBasicSets(t *testing.T) {
	b := New(333, OptionWidth(222), OptionWriter(io.Discard))

	tc := b.config

	if tc.max != 333 {
		t.Errorf("Expected %s to be %d, instead I got %d\n%+v", "max", 333, tc.max, b)
	}
	if tc.width != 222 {
		t.Errorf("Expected %s to be %d, instead I got %d\n%+v", "width", 222, tc.width, b)
	}
}

func TestOptionTheme(t *testing.T) {
	buf := strings.Builder{}
	bar := New(10,
		OptionTheme(Theme{
			Saucer:        "#",
			SaucerPadding: "-",
			BarStart:      ">",
			BarEnd:        "<",
		}),
		OptionWidth(10),
		OptionShowRemaining(),
		OptionWriter(&buf))
	bar.Add(5)
	assert.Equal(t, " 50% >#####-----< [0s:0s] ", bar.String())
}

func TestElapsed(t *testing.T) {
	buf := strings.Builder{}
	bar := New(10,
		OptionWidth(10),
		OptionShowElapsed(),
		OptionWriter(&buf))
	bar.Add(2)
	assert.Equal(t, " 20% |██        | [0s] ", bar.String())
}

func TestSpinnerOptionShowElapsed(t *testing.T) {
	buf, clock := strings.Builder{}, time.Now()
	bar := New(-1,
		OptionShowElapsed(),
		OptionShowIts(),
		OptionShowCount(),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(&buf))
	clock = clock.Add(1 * time.Second)
	bar.Add(5)
	assert.Equal(t, " - (5/?, 5 it/s) [1s] ", bar.String())
}

func TestEstimated(t *testing.T) {
	buf := strings.Builder{}
	bar := New(10,
		OptionWidth(10),
		OptionShowRemaining(),
		OptionWriter(&buf))
	bar.Add(7)
	assert.Equal(t, " 70% |███████   | [0s:0s] ", bar.String())
}

func TestSpinnerState(t *testing.T) {
	clock := time.Now()
	bar := New(-1,
		OptionWidth(100),
		OptionClock(func() time.Time { return clock }),
		OptionWriter(io.Discard))
	clock = clock.Add(1 * time.Second)
	bar.Add(10)

	assert.Equal(t, State{
		CurrentBytes: 10,
		SecondsSince: 1,
	}, bar.State())
}

const (
	downloadURL = "https://dl.google.com/go/go1.14.1.src.tar.gz"
	downloadMD5 = "d441819a800f8c90825355dfbede7266"
)

// download starts downloading the test file and fails the test unless it gets 200 OK.
func download(t *testing.T) *http.Response {
	t.Helper()
	resp, err := http.Get(downloadURL)
	require.NoError(t, err)
	t.Cleanup(func() { resp.Body.Close() })
	require.Equal(t, http.StatusOK, resp.StatusCode)
	return resp
}

func TestReaderToBuffer(t *testing.T) {
	if testing.Short() {
		t.SkipNow()
	}

	resp := download(t)

	buf := new(bytes.Buffer)
	bar := New(int(resp.ContentLength), OptionShowBytes(), OptionWriter(io.Discard))
	out := io.MultiWriter(buf, bar)
	_, err := io.Copy(out, resp.Body)
	require.NoError(t, err)

	md5, err := md5sum(buf)
	require.NoError(t, err)
	assert.Equal(t, downloadMD5, md5)
}

func TestReaderToFile(t *testing.T) {
	if testing.Short() {
		t.SkipNow()
	}

	resp := download(t)

	f, err := os.CreateTemp("", "progressbar_testfile")
	require.NoError(t, err)
	defer os.Remove(f.Name())
	defer f.Close()

	realStdout := os.Stdout
	defer func() { os.Stdout = realStdout }()
	r, fakeStdout, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = fakeStdout

	bar := DefaultBytes(resp.ContentLength)
	out := io.MultiWriter(f, bar)
	_, err = io.Copy(out, resp.Body)
	require.NoError(t, err)
	_, err = f.Seek(0, io.SeekStart)
	require.NoError(t, err)

	if err := fakeStdout.Close(); err != nil {
		t.Fatal(err)
	}

	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	if err := r.Close(); err != nil {
		t.Fatal(err)
	}

	assert.Equal(t, "", string(b))

	md5, err := md5sum(f)
	require.NoError(t, err)
	assert.Equal(t, downloadMD5, md5)
}

func TestReaderToFileUnknownLength(t *testing.T) {
	if testing.Short() {
		t.SkipNow()
	}

	resp := download(t)

	f, err := os.CreateTemp("", "progressbar_testfile")
	require.NoError(t, err)
	defer os.Remove(f.Name())
	defer f.Close()

	realStdout := os.Stdout
	defer func() { os.Stdout = realStdout }()
	r, fakeStdout, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = fakeStdout

	bar := DefaultBytes(-1, " downloading")
	out := io.MultiWriter(f, bar)
	_, err = io.Copy(out, resp.Body)
	require.NoError(t, err)
	_, err = f.Seek(0, io.SeekStart)
	require.NoError(t, err)

	if err := fakeStdout.Close(); err != nil {
		t.Fatal(err)
	}

	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}

	if err := r.Close(); err != nil {
		t.Fatal(err)
	}

	assert.Equal(t, "", string(b))

	md5, err := md5sum(f)
	require.NoError(t, err)
	assert.Equal(t, downloadMD5, md5)
}

func TestConcurrency(t *testing.T) {
	buf := strings.Builder{}
	bar := New(1000, OptionWriter(&buf))
	var wg sync.WaitGroup
	for range 900 {
		wg.Go(func() { bar.Add(1) })
	}
	wg.Wait()
	result := bar.state.currentNum
	expect := int64(900)
	assert.Equal(t, expect, result)
}

func TestIterationNames(t *testing.T) {
	b := Default(20)
	tc := b.config

	// Checking for the default iterations per second or "it/s"
	if tc.iterationString != "it" {
		t.Errorf("Expected %s to be %s, instead I got %s", "iterationString", "it", tc.iterationString)
	}

	// Change the default "it/s" to provide context, downloads per second or "dl/s"
	b = New(20, OptionItsString("dl"), OptionWriter(io.Discard))
	tc = b.config

	if tc.iterationString != "dl" {
		t.Errorf("Expected %s to be %s, instead I got %s", "iterationString", "dl", tc.iterationString)
	}
}

func TestHumanizeBytes(t *testing.T) {
	amount, suffix := humanizeBytes(float64(12.34) * 1000 * 1000)
	assert.Equal(t, "12 MB", fmt.Sprintf("%s %s", amount, suffix))

	amount, suffix = humanizeBytes(float64(56.78) * 1000 * 1000 * 1000)
	assert.Equal(t, "57 GB", fmt.Sprintf("%s %s", amount, suffix))
}

func TestHumanizeBytesEdges(t *testing.T) {
	tests := []struct {
		x      float64
		expect string
	}{
		{999.4, "999 B"},
		{999.6, "1.0 KB"},
		{999_600, "1.0 MB"},
		{9.96e3, "10 KB"},
		{1e18, "1.0 EB"},
		{1e21, "1000 EB"},
		{1e24, "1000000 EB"},
	}
	for _, test := range tests {
		amount, suffix := humanizeBytes(test.x)
		assert.Equal(t, test.expect, amount+" "+suffix, "x = %g", test.x)
	}
}

func md5sum(r io.Reader) (string, error) {
	hash := md5.New()
	_, err := io.Copy(hash, r)
	return hex.EncodeToString(hash.Sum(nil)), err
}

func TestSetDescription(t *testing.T) {
	buf := strings.Builder{}
	bar := New(100, OptionWidth(10), OptionShowRemaining(), OptionWriter(&buf))
	bar.SetDescription("performing axial adjustments")
	bar.Add(10)
	expect := "" +
		"  0% |          | [0s] " +
		"\r                       \r" +
		"performing axial adjustments   0% |          | [0s] " +
		"\r                                                    \r" +
		"performing axial adjustments  10% |█         | [0s:0s] "
	assert.Equal(t, co(expect), buf.String())
}

func TestRenderBlankStateWithThrottle(t *testing.T) {
	buf := strings.Builder{}
	bar := New(100,
		OptionWidth(10),
		OptionShowRemaining(),
		OptionThrottle(time.Millisecond),
		OptionWriter(&buf))
	assert.Equal(t, "  0% |          | [0s] ", bar.String())
}

func TestOptionFullWidth(t *testing.T) {
	tests := []struct {
		opts     []Option
		expected string
	}{
		{ // 1
			[]Option{},
			"" +
				"  0% |                                                                       | " +
				"\r                                                                               \r" +
				" 10% |███████                                                                | " +
				"\r                                                                               \r" +
				"100% |███████████████████████████████████████████████████████████████████████| ",
		},
		{ // 2
			[]Option{OptionDescription("Progress:")},
			"" +
				"Progress:   0% |                                                             | " +
				"\r                                                                               \r" +
				"Progress:  10% |██████                                                       | " +
				"\r                                                                               \r" +
				"Progress: 100% |█████████████████████████████████████████████████████████████| ",
		},
		{ // 3
			[]Option{OptionShowRemaining()},
			"" +
				"  0% |                                                                  | [0s] " +
				"\r                                                                               \r" +
				" 10% |██████                                                         | [1s:9s] " +
				"\r                                                                               \r" +
				"100% |███████████████████████████████████████████████████████████████| [2s] ",
		},
		{ // 4
			[]Option{OptionShowElapsed()},
			"" +
				"  0% |                                                                  | [0s] " +
				"\r                                                                               \r" +
				" 10% |██████                                                            | [1s] " +
				"\r                                                                               \r" +
				"100% |██████████████████████████████████████████████████████████████████| [2s] ",
		},
		{ // 5
			[]Option{OptionShowIts(), OptionShowRemaining()},
			"" +
				"  0% |                                                         | (0 it/s) [0s] " +
				"\r                                                                               \r" +
				" 10% |█████                                                | (10 it/s) [1s:9s] " +
				"\r                                                                               \r" +
				"100% |█████████████████████████████████████████████████████| (50 it/s) [2s] ",
		},
		{ // 6
			[]Option{OptionShowCount(), OptionShowRemaining()},
			"" +
				"  0% |                                                          | (0/100) [0s] " +
				"\r                                                                               \r" +
				" 10% |█████                                                 | (10/100) [1s:9s] " +
				"\r                                                                               \r" +
				"100% |█████████████████████████████████████████████████████| (100/100) [2s] ",
		},
		{ // 7
			[]Option{OptionDescription("Progress:"), OptionShowIts(), OptionShowCount(), OptionShowRemaining()},
			"" +
				"Progress:   0% |                                        | (0/100, 0 it/s) [0s] " +
				"\r                                                                               \r" +
				"Progress:  10% |███                                | (10/100, 10 it/s) [1s:9s] " +
				"\r                                                                               \r" +
				"Progress: 100% |██████████████████████████████████| (100/100, 50 it/s) [2s] ",
		},
		{ // 8
			[]Option{OptionShowIts(), OptionShowCount(), OptionShowElapsed()},
			"" +
				"  0% |                                                  | (0/100, 0 it/s) [0s] " +
				"\r                                                                               \r" +
				" 10% |████                                            | (10/100, 10 it/s) [1s] " +
				"\r                                                                               \r" +
				"100% |███████████████████████████████████████████████| (100/100, 50 it/s) [2s] ",
		},
		{ // 9
			[]Option{OptionShowIts(), OptionItsString("deg"), OptionShowCount()},
			"" +
				"  0% |                                                      | (0/100, 0 deg/s) " +
				"\r                                                                               \r" +
				" 10% |█████                                               | (10/100, 10 deg/s) " +
				"\r                                                                               \r" +
				"100% |███████████████████████████████████████████████████| (100/100, 50 deg/s) ",
		},
		{ // 10
			[]Option{OptionUseANSICodes(), OptionShowIts(), OptionItsString("ans"), OptionShowCount()},
			"" +
				"\r  0% |                                                      | (0/100, 0 ans/s) \033[0K" +
				"\r 10% |█████                                               | (10/100, 10 ans/s) \033[0K" +
				"\r100% |███████████████████████████████████████████████████| (100/100, 50 ans/s) \033[0K",
		},
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("%d", i+1), func(t *testing.T) {
			t.Parallel()
			buf, clock := strings.Builder{}, time.Now()
			bar := New(100, append(test.opts, []Option{
				OptionFullWidth(),
				OptionClock(func() time.Time { return clock }),
				OptionWriter(&buf),
			}...)...)
			clock = clock.Add(1 * time.Second)
			bar.Add(10)
			clock = clock.Add(1 * time.Second)
			bar.Add(90)
			assert.Equal(t, co(test.expected), buf.String())
		})
	}
}

func TestOptionFullWidthNonASCIIStats(t *testing.T) {
	render := func(its string) string {
		clock := time.Now()
		bar := New(100,
			OptionFullWidth(),
			OptionShowIts(),
			OptionItsString(its),
			OptionClock(func() time.Time { return clock }),
			OptionWriter(io.Discard))
		clock = clock.Add(1 * time.Second)
		bar.Add(10)
		return bar.String()
	}
	ascii, nonASCII := render("x"), render("°")
	assert.Equal(t, utf8.RuneCountInString(ascii), utf8.RuneCountInString(nonASCII))
}

func TestSpinners(t *testing.T) {
	tests := []struct {
		opts     []Option
		expected string
	}{
		{ // 1
			[]Option{},
			"" +
				" | " +
				"\r   \r" +
				" / " +
				"\r   \r" +
				"100% \n",
		},
		{ // 2
			[]Option{OptionDescription("Spinning")},
			"" +
				" | Spinning " +
				"\r            \r" +
				" / Spinning " +
				"\r            \r" +
				"100% Spinning \n",
		},
		{ // 3
			[]Option{OptionShowElapsed()},
			"" +
				" | [0s] " +
				"\r        \r" +
				" / [1s] " +
				"\r        \r" +
				"100% [2s] \n",
		},
		{ // 4
			[]Option{OptionShowIts(), OptionShowElapsed()},
			"" +
				" | (0 it/s) [0s] " +
				"\r                 \r" +
				" / (63 it/min) [1s] " +
				"\r                    \r" +
				"100% (32 it/min) [2s] \n",
		},
		{ // 5
			[]Option{OptionShowCount(), OptionShowElapsed()},
			"" +
				" | (0/?) [0s] " +
				"\r              \r" +
				" / (1/?) [1s] " +
				"\r              \r" +
				"100% (1/1) [2s] \n",
		},
		{ // 6
			[]Option{OptionDescription("Throbbing"), OptionShowIts(), OptionShowCount(), OptionShowElapsed()},
			"" +
				" | Throbbing (0/?, 0 it/s) [0s] " +
				"\r                                \r" +
				" / Throbbing (1/?, 63 it/min) [1s] " +
				"\r                                   \r" +
				"100% Throbbing (1/1, 32 it/min) [2s] \n",
		},
		{ // 7
			[]Option{OptionShowIts(), OptionItsString("deg"), OptionSpinnerStyle(59)},
			"" +
				"     (0 deg/s) " +
				"\r               \r" +
				" .   (63 deg/min) " +
				"\r                  \r" +
				"100% (32 deg/min) \n",
		},
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("%d", i+1), func(t *testing.T) {
			t.Parallel()
			buf, clock := strings.Builder{}, time.Now()
			spinner := New(-1, append(test.opts, []Option{
				OptionClock(func() time.Time { return clock }),
				OptionWriter(&buf),
			}...)...)
			clock = clock.Add(950 * time.Millisecond)
			spinner.Add(1)
			clock = clock.Add(900 * time.Millisecond)
			spinner.Finish()
			assert.Equal(t, co(test.expected), buf.String())
		})
	}
}

func co(s string) string {
	if runtime.GOOS != "windows" {
		return s
	}
	return regexp.MustCompile(`\r[ ]+\r`).ReplaceAllString(s, "\r")
}
