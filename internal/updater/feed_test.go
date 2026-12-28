package updater

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fixture is a header and padding only. No test launches a program.
func syntheticPE() []byte {
	p := make([]byte, 1024)
	copy(p, "MZ")
	binary.LittleEndian.PutUint32(p[60:], 128)
	h := p[128:]
	copy(h, "PE")
	for pos, value := range map[int]uint16{4: 0x8664, 6: 1, 20: 240, 22: 0x22, 24: 0x20b, 92: 2} {
		binary.LittleEndian.PutUint16(h[pos:], value)
	}
	return p
}

func syntheticRelease(exe []byte) Release {
	return Release{Tag: "v9.10.11", ZipSHA256: hashOf([]byte("zip")), ExeSHA256: hashOf(exe)}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func reply(data []byte) *http.Response {
	return &http.Response{
		StatusCode: 200, Header: make(http.Header), ContentLength: -1,
		Body: io.NopCloser(bytes.NewReader(data)),
	}
}

type responses map[string][]byte

func (files responses) client(t *testing.T) *http.Client {
	c := feedClient()
	c.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.URL.Scheme != "https" || req.URL.User != nil ||
			req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" || req.Body != nil {
			t.Fatal("unexpected request")
		}
		data, ok := files[req.URL.String()]
		if !ok {
			t.Fatalf("unexpected endpoint %s", req.URL)
		}
		return reply(data), nil
	})
	return c
}

func feedManifest(t *testing.T, r Release) []byte {
	t.Helper()
	data, err := json.Marshal(map[string]any{
		"name": "VRAM Live", "repository": repository,
		"release": map[string]any{
			"tag": r.Tag, "page": repository + "/releases/tag/" + r.Tag,
			"windows_zip": r.asset(r.zipName()), "executable": Program,
			"zip_sha256": r.ZipSHA256, "exe_sha256": r.ExeSHA256,
			"published": true, "prerelease": false,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func releaseAssets(r Release, manifest, sums, data []byte) responses {
	return responses{mainFeed: manifest, metadataHost + "tags/" + r.Tag + manifestFile: manifest,
		r.asset(sumsFile): sums, r.asset(r.zipName()): data}
}

func fakePackage(t *testing.T, mode string) (Release, responses) {
	t.Helper()
	exe := syntheticPE()
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	var checks strings.Builder
	for _, name := range []string{Program, "START-HERE.txt", "LICENSE", "GO-LICENSE.txt", sumsFile} {
		body := []byte(name)
		if name == Program {
			body = exe
		}
		if name == sumsFile {
			body = []byte(checks.String())
			if mode == "inner sum" {
				body[0] = '!'
			}
		} else {
			fmt.Fprintf(&checks, "%s  %s\r\n", hashOf(body), name)
		}
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		if name == "LICENSE" {
			switch mode {
			case "traversal":
				h.Name = "../" + Program
			case "stream":
				h.Name = Program + ":payload"
			case "duplicate":
				h.Name = Program
			case "symlink":
				h.SetMode(os.ModeSymlink | 0777)
			case "huge":
				body = make([]byte, (256<<10)+1)
			}
		}
		f, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	r := syntheticRelease(exe)
	r.ZipSHA256 = hashOf(buf.Bytes())
	if mode == "exe sum" {
		r.ExeSHA256 = hashOf([]byte("wrong"))
	}
	checksums := []byte(r.ZipSHA256 + "  " + r.zipName() + "\n" + r.ExeSHA256 + "  " + Program + "\n")
	return r, releaseAssets(r, feedManifest(t, r), checksums, buf.Bytes())
}

func TestFeedVersions(t *testing.T) {
	// Older clients derive the ZIP name from numeric major and minor
	// components. Keep the two-digit minor discoverable.
	release := Release{Tag: CurrentTag}
	if release.zipName() != "VRAM-Live313-windows-amd64.zip" {
		t.Fatal("wrong archive name", release.zipName())
	}
	for _, tc := range []struct{ from, to string }{
		{"v3.8.0-beta.1", release.Tag}, {"v3.9.0-beta.1", release.Tag}, {"v3.10.0-beta.1", release.Tag},
		{"v3.11.0-beta.1", release.Tag}, {"v3.11.0-beta.2", release.Tag}, {"v3.11.0-beta.3", release.Tag},
		{"v3.12.0", release.Tag}, {"v3.12.0-beta.1", release.Tag}, {"v3.12.0-beta.99999", release.Tag},
		{"v3.9.0", "v3.10.0"}, {"v3.8.9", "v3.8.10"},
		{"v3.8.0-beta.9", "v3.8.1"}, {"v3.99.0", "v4.0.0"},
	} {
		if !newer(tc.to, tc.from) || newer(tc.from, tc.to) || newer(tc.to, tc.to) {
			t.Fatal("bad version order", tc)
		}
	}
	if newer("v3.11.9", "v3.12.0-beta.1") || newer("v4.0.0-beta.1", CurrentTag) {
		t.Fatal("downgrade or prerelease accepted as an upgrade")
	}
	for _, tag := range []string{"", "3.12.0", "v3.12", "v3.12.0.0", "v0.1.0", "v03.11.0", "v3.01.0", "v3.11.00",
		"v3.11.0/../main", "v3.11.0?x", "v3.11.0%2f", "v3.11.0\n", "v+3.11.0", "v3.-1.0", "v3.100000.0",
		"v3.8.0-rc.2", "v03.9.0-beta.1", "v3.9.0-beta.01", "v3.9.0-beta.+1", "v3.9.0-beta.100000",
		"v3.9.0-beta.0", "v3.9.0-beta.1/../main", "v3.9.0-beta.1?x", "v3.9.0-beta.1\n",
		"v3.9.0-beta.1%2f", "v3.9.-1-beta.1", "v+3.9.0-beta.1", "v999999999999999999.0.0-beta.1"} {
		if _, ok := parseTag(tag); ok || newer(CurrentTag, tag) {
			t.Fatal("accepted", tag)
		}
	}
}

func TestStableFeedOnly(t *testing.T) {
	if mainFeed != metadataHost+"heads/main/release/stable.json" {
		t.Fatal("stable updates must be independent of the old feed")
	}
	exe := syntheticPE()
	preview := syntheticRelease(exe)
	preview.Tag = "v9.10.11-beta.1"
	// A preview cannot be relabelled as a numbered release, or passed
	// directly to the installer to skip the metadata and asset checks.
	if _, err := decodeManifest(feedManifest(t, preview)); err == nil || VerifyExecutable(preview, exe) {
		t.Fatal("prerelease target accepted")
	}
	if _, err := downloadFeed(context.Background(), responses{}.client(t), preview, CurrentTag); !errors.Is(err, errMetadata) {
		t.Fatal("prerelease download was not rejected before the request", err)
	}
}

func TestFeedUpgrade(t *testing.T) {
	ctx := context.Background()
	r, files := fakePackage(t, "ok")
	client := files.client(t)
	got, err := checkFeed(ctx, client, CurrentTag)
	if err != nil || got != r {
		t.Fatal("check", got, err)
	}
	data, err := downloadFeed(ctx, client, got, CurrentTag)
	if err != nil || !bytes.Equal(data, syntheticPE()) || !VerifyExecutable(got, data) {
		t.Fatal("download", err)
	}
	data[800] ^= 1
	if VerifyExecutable(got, data) {
		t.Fatal("changed staged bytes accepted")
	}
	for _, installed := range []string{r.Tag, "v10.0.0", "v10.0.0-beta.1"} {
		onlyMain := responses{mainFeed: files[mainFeed]}.client(t)
		if got, err := checkFeed(ctx, onlyMain, installed); err != nil || got != (Release{}) {
			t.Fatal("replay", got, err)
		}
		if _, err := downloadFeed(ctx, onlyMain, r, installed); err == nil {
			t.Fatal("download replay")
		}
	}
}

func TestFeedInvalidMetadata(t *testing.T) {
	r, files := fakePackage(t, "ok")
	m := string(files[mainFeed])
	for _, bad := range []string{
		m + "{}", m[:len(m)-1], strings.Replace(m, `"release":`, `"release":{},"release":`, 1),
		strings.Replace(m, `"tag":`, `"Tag": "other","tag":`, 1),
		strings.Replace(m, `"published":true`, `"published":false`, 1),
		strings.Replace(m, `"published":true`, `"published":null`, 1),
		strings.Replace(m, `"prerelease":false`, `"prerelease":true`, 1),
		strings.Replace(m, `"prerelease":false`, `"prerelease":null`, 1),
		strings.Replace(m, `"prerelease":false`, `"prerelease":"false"`, 1),
		strings.Replace(m, `"prerelease":false,`, "", 1),
		strings.Replace(m, `"prerelease":false`, `"prerelease":false,"prerelease":true`, 1),
		strings.Replace(m, r.ZipSHA256, strings.Repeat("0", 64), 1),
		strings.Replace(m, r.ExeSHA256, "abc", 1), strings.Replace(m, r.ExeSHA256, r.ZipSHA256, 1),
		strings.Replace(m, "github.com/", "github.com.invalid/", 1),
		strings.Replace(m, Program, "unexpected.exe", 1), strings.Replace(m, r.zipName(), "other.zip", 1),
	} {
		if _, err := decodeManifest([]byte(bad)); err == nil {
			t.Fatal("invalid manifest accepted", bad)
		}
	}
	for _, key := range []string{metadataHost + "tags/" + r.Tag + manifestFile, r.asset(sumsFile)} {
		_, altered := fakePackage(t, "ok")
		altered[key] = bytes.ReplaceAll(altered[key], []byte(r.ZipSHA256), []byte(hashOf([]byte("wrong"))))
		if got, err := checkFeed(context.Background(), altered.client(t), CurrentTag); err == nil || got != (Release{}) {
			t.Fatal("mismatching release accepted", key)
		}
	}
}

func TestFeedBadPackage(t *testing.T) {
	for _, mode := range []string{"traversal", "duplicate", "stream", "symlink", "huge", "inner sum", "exe sum", "zip sum"} {
		r, files := fakePackage(t, mode)
		if mode == "zip sum" {
			files[r.asset(r.zipName())][123] ^= 1
		}
		if data, err := downloadFeed(context.Background(), files.client(t), r, CurrentTag); err == nil || data != nil {
			t.Fatal("unsafe archive accepted", mode)
		}
	}
	for _, offset := range []int{0, 60, 128, 132, 150, 152, 220} {
		p := syntheticPE()
		p[offset] ^= 2
		if VerifyExecutable(syntheticRelease(p), p) {
			t.Fatal("invalid header accepted", offset)
		}
	}
}

func TestFeedRequests(t *testing.T) {
	const cdn = "https://release-assets.githubusercontent.com/github-production-release-asset/123/asset?token=hidden"
	const asset = assetPrefix + "v9.1.0/SHA256SUMS.txt"
	for _, tc := range []struct {
		from, to string
		ok       bool
	}{
		{asset, cdn, true}, {mainFeed, cdn, false}, {asset, "https://example.invalid/file", false},
		{asset, strings.Replace(cdn, "https:", "http:", 1), false},
		{asset, strings.Replace(cdn, ".com/", ".com.bad/", 1), false},
		{asset, strings.Replace(cdn, ".com/", ".com:123/", 1), false},
		{asset, strings.Replace(cdn, "//", "//user@", 1), false},
		{asset, strings.Replace(cdn, "/github-", "/other-", 1), false},
	} {
		client := feedClient()
		calls := 0
		client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				res := reply(nil)
				res.StatusCode = 302
				res.Header.Set("Location", tc.to)
				return res, nil
			}
			if !tc.ok || calls > 2 || req.Header.Get("Referer") != "" {
				t.Fatal("unexpected redirect")
			}
			return reply([]byte("file")), nil
		})
		_, err := fetch(context.Background(), client, tc.from, 4)
		if (err == nil) != tc.ok || err != nil && strings.Contains(err.Error(), "hidden") {
			t.Fatal(tc.from, tc.to, err)
		}
	}
	for _, mode := range []string{"cancel", "oversize", "content-length", "not ready", "timeout"} {
		client := feedClient()
		ctx, cancel := context.WithCancel(context.Background())
		client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
			res := reply([]byte("data"))
			switch mode {
			case "cancel":
				cancel()
			case "oversize":
				return reply([]byte("large")), nil
			case "content-length":
				res.ContentLength = 10
			case "not ready":
				res.StatusCode = 404
			case "timeout":
				return nil, context.DeadlineExceeded
			}
			return res, nil
		})
		_, err := fetch(ctx, client, mainFeed, 4)
		cancel()
		if !errors.Is(err, errFeed) {
			t.Fatal(mode, err)
		}
	}
}

func checkedRelease(t *testing.T) (Release, []byte) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "release", "stable.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Private previews must be rejected by real clients. Simulate the
	// publication flag for offline package tests only.
	if bytes.Contains(data, []byte(`"published": false`)) && os.Getenv("VRAM_PUBLISHED") != "1" {
		if _, err := decodeManifest(data); err == nil {
			t.Fatal("private preview was installable")
		}
		data = bytes.Replace(data, []byte(`"published": false`), []byte(`"published": true`), 1)
	}
	r, err := decodeManifest(data)
	if err != nil || r.Tag != CurrentTag {
		t.Fatal("feed and program release identities differ", r.Tag, err)
	}
	return r, data
}

func TestCurrentFeed(t *testing.T) {
	_, data := checkedRelease(t)
	files := responses{mainFeed: data}
	if next, err := checkFeed(context.Background(), files.client(t), CurrentTag); err != nil || next != (Release{}) {
		t.Fatal("current publication caused an upgrade", next, err)
	}
}

// Simulate older installed versions against the numeric feed. The archived
// clients use their original feed and have separate upgrade tests.
func smokeRelease(t *testing.T, client *http.Client, want Release) {
	t.Helper()
	for _, previous := range []string{"v3.12.0", "v3.12.0-beta.1", "v3.11.0-beta.3", "v3.11.0-beta.2", "v3.11.0-beta.1", "v3.10.0-beta.1", "v3.9.0-beta.1", "v3.8.0-beta.1"} {
		got, err := checkFeed(context.Background(), client, previous)
		if err != nil || got != want {
			t.Fatal("release not available or differs from checkout", previous, got.Tag, err)
		}
		data, err := downloadFeed(context.Background(), client, got, previous)
		if err != nil || !verifyExecutable(got, data, previous) || VerifyExecutable(got, data) {
			t.Fatal("download verification or replay check failed", previous, err)
		}
		t.Log("Verified", previous, "to", got.Tag, len(data), "bytes", hashOf(data))
	}
}

func TestPackagedRelease(t *testing.T) {
	if os.Getenv("VRAM_PACKAGE_TEST") != "1" {
		t.Skip("set VRAM_PACKAGE_TEST=1 after packaging")
	}
	r, manifest := checkedRelease(t)
	local := func(name string) []byte {
		data, err := os.ReadFile(filepath.Join("..", "..", "dist", name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	files := releaseAssets(r, manifest, local(sumsFile), local(r.zipName()))
	smokeRelease(t, files.client(t), r)
}

func TestPublishedRelease(t *testing.T) {
	if os.Getenv("VRAM_PUBLISHED") != "1" {
		t.Skip("set VRAM_PUBLISHED=1 to check GitHub over HTTPS after publishing")
	}
	r, _ := checkedRelease(t)
	client := feedClient()
	defer client.CloseIdleConnections()
	smokeRelease(t, client, r)
}
