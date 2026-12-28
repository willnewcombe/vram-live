// Package updater checks the public VRAM Live release feed. Trust is in the
// publisher's GitHub repository over HTTPS. Matching hashes cover integrity,
// not a compromise of the publisher's account.
package updater

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	CurrentTag = "v3.12.0"
	Program    = "VRAM-Live.exe"
	MaxExeSize = 32 << 20

	projectPath  = "/willnewcombe/vram-live"
	repository   = "https://github.com" + projectPath
	metadataHost = "https://raw.githubusercontent.com" + projectPath + "/refs/"
	manifestFile = "/release/stable.json"
	mainFeed     = metadataHost + "heads/main" + manifestFile
	assetPrefix  = repository + "/releases/download/"
	sumsFile     = "SHA256SUMS.txt"
	maxManifest  = 128 << 10
	maxArchive   = 24 << 20
)

// Release is the identity of a specific build. Only a fresh Check establishes
// trust. Never use hashes from a local cache as the authority for installing it.
type Release struct {
	Tag, ZipSHA256, ExeSHA256 string
}

// Fixed error messages keep signed redirect URLs and proxy details out of
// status reports. Treat an incomplete publication as unavailable and retry later.
var (
	errFeed      = errors.New("Could not reach the GitHub release. Try again later.")
	errMetadata  = errors.New("GitHub release details do not match. No update.")
	errIntegrity = errors.New("The update failed verification. No update.")
)

type version [3]int

// Only a canonical, numbered release may be downloaded or installed.
func parseTag(tag string) (v version, ok bool) {
	if len(tag) > len("v99999.99999.99999") {
		return v, false
	}
	const format = "v%d.%d.%d"
	n, err := fmt.Sscanf(tag, format, &v[0], &v[1], &v[2])
	if err != nil || n != 3 || v[0] < 1 {
		return v, false
	}
	for _, part := range v {
		if part < 0 || part > 99999 {
			return v, false
		}
	}
	// Reject extra paths, alternate encodings, leading zeros and suffixes.
	return v, tag == fmt.Sprintf(format, v[0], v[1], v[2])
}

func newer(tag, installed string) bool {
	// A legacy suffix is valid only on the installed side. The numbered
	// release supersedes every preview of the same major.minor.patch.
	base, suffix, preview := strings.Cut(installed, "-beta.")
	if preview {
		if len(suffix) > 5 {
			return false
		}
		n, err := strconv.Atoi(suffix)
		if err != nil || n < 1 || strconv.Itoa(n) != suffix {
			return false
		}
	}
	current, valid := parseTag(base)
	next, ok := parseTag(tag)
	cmp := slices.Compare(next[:], current[:])
	return valid && ok && (cmp > 0 || cmp == 0 && preview)
}

func (r Release) zipName() string {
	v, _ := parseTag(r.Tag)
	return fmt.Sprintf("VRAM-Live%d%d-windows-amd64.zip", v[0], v[1])
}

func (r Release) asset(name string) string { return assetPrefix + r.Tag + "/" + name }

func digestOK(s string) bool {
	if len(s) != 64 || s == strings.Repeat("0", 64) || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func (r Release) valid() bool {
	_, ok := parseTag(r.Tag)
	return ok && digestOK(r.ZipSHA256) && digestOK(r.ExeSHA256) && r.ZipSHA256 != r.ExeSHA256
}

func hashOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Decode only the required fields, with exact spelling. Reject duplicate keys
// instead of silently letting one release or hash replace another.
func readFields(data []byte, required map[string]any) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for d.More() {
		key, err := d.Token()
		name, ok := key.(string)
		if err != nil || !ok || seen[strings.ToLower(name)] {
			return false
		}
		seen[strings.ToLower(name)] = true
		dst, needed := required[name]
		if !needed {
			dst = new(json.RawMessage)
		}
		if d.Decode(dst) != nil {
			return false
		}
		delete(required, name)
	}
	_, err = d.Token()
	return err == nil && len(required) == 0 && d.Decode(new(json.RawMessage)) == io.EOF
}

func decodeManifest(data []byte) (Release, error) {
	var name, repo, page, archive, program string
	var published bool
	// JSON null must never be interpreted as an explicit false.
	var prerelease *bool
	var info json.RawMessage
	var r Release
	if !utf8.Valid(data) || !readFields(data, map[string]any{
		"name": &name, "repository": &repo, "release": &info,
	}) || name != "VRAM Live" || repo != repository ||
		!readFields(info, map[string]any{
			"tag": &r.Tag, "windows_zip": &archive, "zip_sha256": &r.ZipSHA256,
			"executable": &program, "exe_sha256": &r.ExeSHA256, "published": &published,
			"prerelease": &prerelease, "page": &page,
		}) || !published || prerelease == nil || *prerelease || !r.valid() || program != Program ||
		page != repository+"/releases/tag/"+r.Tag || archive != r.asset(r.zipName()) {
		return Release{}, errMetadata
	}
	return r, nil
}

// Only allow the single hop used by public GitHub release assets. Never
// follow redirects for the two raw manifests or follow a second CDN hop.
func assetRedirect(req *http.Request, via []*http.Request) error {
	u := req.URL
	if len(via) != 1 || !strings.HasPrefix(via[0].URL.String(), assetPrefix) ||
		u.Scheme != "https" || u.User != nil || u.Fragment != "" ||
		(u.Host != "release-assets.githubusercontent.com" && u.Host != "objects.githubusercontent.com") ||
		!strings.HasPrefix(u.Path, "/github-production-release-asset") {
		return errFeed
	}
	req.Header.Del("Referer")
	return nil
}

func feedClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                  http.ProxyFromEnvironment,
			TLSClientConfig:        &tls.Config{MinVersion: tls.VersionTLS12},
			MaxResponseHeaderBytes: 64 << 10,
			DisableCompression:     true,
		},
		CheckRedirect: assetRedirect,
	}
}

func fetch(ctx context.Context, client *http.Client, endpoint string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errFeed
	}
	req.Header.Set("User-Agent", "VRAM-Live-Updater")
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := client.Do(req)
	if err != nil {
		return nil, errFeed
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > limit {
		return nil, errFeed
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) == 0 || int64(len(data)) > limit || ctx.Err() != nil {
		return nil, errFeed
	}
	return data, nil
}

// Check returns a zero Release if there is no upgrade. The stable feed on
// main nominates a release which must match its tagged manifest.
// Every network destination is derived locally, never taken from JSON.
func Check(ctx context.Context) (Release, error) {
	client := feedClient()
	defer client.CloseIdleConnections()
	return checkFeed(ctx, client, CurrentTag)
}

func checkFeed(ctx context.Context, client *http.Client, installed string) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	data, err := fetch(ctx, client, mainFeed, maxManifest)
	if err != nil {
		return Release{}, err
	}
	r, err := decodeManifest(data)
	if err != nil || !newer(r.Tag, installed) {
		return Release{}, err
	}
	data, err = fetch(ctx, client, metadataHost+"tags/"+r.Tag+manifestFile, maxManifest)
	if err != nil {
		return Release{}, err
	}
	if pinned, err := decodeManifest(data); err != nil || pinned != r {
		return Release{}, errMetadata
	}
	sums, err := fetch(ctx, client, r.asset(sumsFile), 4096)
	if err != nil {
		return Release{}, err
	}
	want := r.ZipSHA256 + "  " + r.zipName() + "\n" + r.ExeSHA256 + "  " + Program + "\n"
	if strings.ReplaceAll(string(sums), "\r\n", "\n") != want {
		return Release{}, errIntegrity
	}
	return r, nil
}

// Download returns only the verified program from the release found by Check.
// All decoding is in memory. No paths or commands from the ZIP are used.
func Download(ctx context.Context, r Release) ([]byte, error) {
	client := feedClient()
	defer client.CloseIdleConnections()
	return downloadFeed(ctx, client, r, CurrentTag)
}

func downloadFeed(ctx context.Context, client *http.Client, r Release, installed string) ([]byte, error) {
	if !r.valid() || !newer(r.Tag, installed) {
		return nil, errMetadata
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	data, err := fetch(ctx, client, r.asset(r.zipName()), maxArchive)
	if err != nil {
		return nil, err
	}
	if hashOf(data) != r.ZipSHA256 {
		return nil, errIntegrity
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(z.File) != 5 {
		return nil, errIntegrity
	}
	files := map[string][]byte{}
	for _, f := range z.File {
		limit := int64(256 << 10)
		switch f.Name {
		case Program:
			limit = MaxExeSize
		case "START-HERE.txt", "LICENSE", "GO-LICENSE.txt", sumsFile:
		default:
			return nil, errIntegrity
		}
		if _, dup := files[f.Name]; dup || !f.Mode().IsRegular() || f.Flags&1 != 0 ||
			f.UncompressedSize64 == 0 || f.UncompressedSize64 > uint64(limit) {
			return nil, errIntegrity
		}
		reader, err := f.Open()
		if err != nil {
			return nil, errIntegrity
		}
		part, err := io.ReadAll(io.LimitReader(reader, limit+1))
		reader.Close()
		if err != nil || uint64(len(part)) != f.UncompressedSize64 || ctx.Err() != nil {
			return nil, errIntegrity
		}
		files[f.Name] = part
	}
	var want strings.Builder
	for _, name := range []string{Program, "START-HERE.txt", "LICENSE", "GO-LICENSE.txt"} {
		fmt.Fprintf(&want, "%s  %s\n", hashOf(files[name]), name)
	}
	if strings.ReplaceAll(string(files[sumsFile]), "\r\n", "\n") != want.String() ||
		!verifyExecutable(r, files[Program], installed) {
		return nil, errIntegrity
	}
	return files[Program], nil
}

// VerifyExecutable validates the bytes again before installation. A basic PE
// header check also catches the wrong architecture, a DLL or a console build.
func VerifyExecutable(r Release, data []byte) bool {
	return verifyExecutable(r, data, CurrentTag)
}

func verifyExecutable(r Release, data []byte, installed string) bool {
	if !r.valid() || !newer(r.Tag, installed) || len(data) < 512 || len(data) > MaxExeSize ||
		hashOf(data) != r.ExeSHA256 || string(data[:2]) != "MZ" {
		return false
	}
	le := binary.LittleEndian
	offset := int(le.Uint32(data[60:64]))
	if offset < 64 || offset > len(data)-24-240 {
		return false
	}
	h := data[offset:]
	return string(h[:4]) == "PE\x00\x00" && le.Uint16(h[4:]) == 0x8664 &&
		le.Uint16(h[6:]) > 0 && le.Uint16(h[20:]) == 240 && le.Uint16(h[22:])&0x2002 == 2 &&
		le.Uint16(h[24:]) == 0x20b && le.Uint16(h[24+68:]) == 2
}
