package github

import (
	"errors"
	"fmt"
	"net/http"
	"runtime"
	"strings"
	"testing"

	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func platformAsset(format string) string {
	return fmt.Sprintf("tool_%s_%s%s", runtime.GOOS, runtime.GOARCH, format)
}

func releaseResponse(assetNames ...string) []byte {
	assets := make([]string, 0, len(assetNames))
	for i, name := range assetNames {
		assets = append(assets, fmt.Sprintf(
			`{"id":%d,"name":%q,"content_type":"application/octet-stream","size":100,"browser_download_url":"https://example.test/%s"}`,
			i+1,
			name,
			name,
		))
	}
	return []byte(fmt.Sprintf(`{"name":"Test release","tag_name":"v1.2.3","assets":[%s]}`, strings.Join(assets, ",")))
}

func jsonResponse(body []byte) testutil.HTTPResponse {
	return testutil.HTTPResponse{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"application/json; charset=utf-8"}},
		Body:       body,
	}
}

func TestFetchReleaseAssetRequestsLatestRelease(t *testing.T) {
	assetName := platformAsset(".tar.gz")
	transport := testutil.NewRecordingTransport(jsonResponse(releaseResponse(
		platformAsset(".zip"),
		assetName,
		"checksums.txt",
	)))
	client := &http.Client{Transport: &authenticatedTransport{
		token:     "secret-token",
		transport: transport,
	}}
	binary := &database.Binary{
		Name:         "tool",
		ProviderPath: "owner/repo",
		Format:       ".tar.gz",
	}

	release, asset, err := FetchReleaseAsset(client, binary, "latest")
	if err != nil {
		t.Fatalf("FetchReleaseAsset: %v", err)
	}
	if release.TagName != "v1.2.3" {
		t.Errorf("release tag = %q, want %q", release.TagName, "v1.2.3")
	}
	if asset.Name != assetName {
		t.Errorf("asset name = %q, want %q", asset.Name, assetName)
	}

	requests := transport.Requests()
	if len(requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(requests))
	}
	if requests[0].URL != "https://api.github.com/repos/owner/repo/releases/latest" {
		t.Errorf("URL = %q", requests[0].URL)
	}
	if requests[0].Header.Get("Authorization") != "Bearer secret-token" {
		t.Errorf("authorization = %q, want bearer token", requests[0].Header.Get("Authorization"))
	}
}

func TestFetchReleaseAssetRequestsExplicitTag(t *testing.T) {
	tests := []struct {
		name         string
		version      string
		releaseRegex *string
		wantURL      string
	}{
		{
			name:    "unchanged tag",
			version: "v1.2.3",
			wantURL: "https://api.github.com/repos/owner/repo/releases/tags/v1.2.3",
		},
		{
			name:         "prefix added when regex does not match",
			version:      "1.2.3",
			releaseRegex: stringPointer("v"),
			wantURL:      "https://api.github.com/repos/owner/repo/releases/tags/v1.2.3",
		},
		{
			name:         "matching tag remains unchanged",
			version:      "v1.2.3",
			releaseRegex: stringPointer("^v"),
			wantURL:      "https://api.github.com/repos/owner/repo/releases/tags/v1.2.3",
		},
		{
			name:         "named prefix added",
			version:      "v1.2.3",
			releaseRegex: stringPointer("bun-"),
			wantURL:      "https://api.github.com/repos/owner/repo/releases/tags/bun-v1.2.3",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			transport := testutil.NewRecordingTransport(jsonResponse(releaseResponse(platformAsset(".zip"))))
			binary := &database.Binary{
				Name:         "tool",
				ProviderPath: "owner/repo",
				Format:       ".zip",
				ReleaseRegex: test.releaseRegex,
			}

			_, _, err := FetchReleaseAsset(&http.Client{Transport: transport}, binary, test.version)
			if err != nil {
				t.Fatalf("FetchReleaseAsset: %v", err)
			}
			requests := transport.Requests()
			if len(requests) != 1 {
				t.Fatalf("requests = %d, want 1", len(requests))
			}
			if requests[0].URL != test.wantURL {
				t.Errorf("URL = %q, want %q", requests[0].URL, test.wantURL)
			}
		})
	}
}

func TestFetchReleaseAssetUsesCustomAssetRegex(t *testing.T) {
	assetRegex := `^special-build\.bin$`
	transport := testutil.NewRecordingTransport(jsonResponse(releaseResponse(
		"special-build.bin",
		platformAsset(".zip"),
	)))
	binary := &database.Binary{
		Name:         "tool",
		ProviderPath: "owner/repo",
		Format:       ".zip",
		AssetRegex:   &assetRegex,
	}

	_, asset, err := FetchReleaseAsset(&http.Client{Transport: transport}, binary, "latest")
	if err != nil {
		t.Fatalf("FetchReleaseAsset: %v", err)
	}
	if asset.Name != "special-build.bin" {
		t.Errorf("asset name = %q, want %q", asset.Name, "special-build.bin")
	}
}

func TestFetchReleaseAssetSupportsRawAssets(t *testing.T) {
	assetName := platformAsset("")
	transport := testutil.NewRecordingTransport(jsonResponse(releaseResponse(
		"checksums.txt",
		assetName,
	)))
	binary := &database.Binary{
		Name:         "tool",
		ProviderPath: "owner/repo",
		Format:       "raw",
	}

	_, asset, err := FetchReleaseAsset(&http.Client{Transport: transport}, binary, "latest")
	if err != nil {
		t.Fatalf("FetchReleaseAsset: %v", err)
	}
	if asset.Name != assetName {
		t.Errorf("asset name = %q, want %q", asset.Name, assetName)
	}
}

func TestFetchReleaseAssetValidationAndResponseErrors(t *testing.T) {
	invalidRegex := "["
	tests := []struct {
		name      string
		binary    *database.Binary
		version   string
		response  testutil.HTTPResponse
		wantError string
	}{
		{
			name:      "missing provider path",
			binary:    &database.Binary{},
			version:   "latest",
			wantError: "path is required",
		},
		{
			name: "invalid release regex",
			binary: &database.Binary{
				ProviderPath: "owner/repo",
				ReleaseRegex: &invalidRegex,
			},
			version:   "1.2.3",
			wantError: "invalid releaseRegex pattern",
		},
		{
			name: "transport error",
			binary: &database.Binary{
				ProviderPath: "owner/repo",
			},
			version:   "latest",
			response:  testutil.HTTPResponse{Err: errors.New("network unavailable")},
			wantError: "network unavailable",
		},
		{
			name: "unexpected status",
			binary: &database.Binary{
				ProviderPath: "owner/repo",
			},
			version: "latest",
			response: testutil.HTTPResponse{
				StatusCode: http.StatusNotFound,
				Body:       []byte("missing"),
			},
			wantError: "unexpected status 404",
		},
		{
			name: "invalid content type",
			binary: &database.Binary{
				ProviderPath: "owner/repo",
			},
			version: "latest",
			response: testutil.HTTPResponse{
				Body:   []byte(`{}`),
				Header: http.Header{"Content-Type": []string{"text/plain"}},
			},
			wantError: "invalid release response content",
		},
		{
			name: "malformed JSON",
			binary: &database.Binary{
				ProviderPath: "owner/repo",
			},
			version:   "latest",
			response:  jsonResponse([]byte(`{"assets":`)),
			wantError: "failed to parse JSON",
		},
		{
			name: "no release assets",
			binary: &database.Binary{
				ProviderPath: "owner/repo",
			},
			version:   "latest",
			response:  jsonResponse([]byte(`{"tag_name":"v1","assets":[]}`)),
			wantError: "no release assets",
		},
		{
			name: "invalid asset regex",
			binary: &database.Binary{
				ProviderPath: "owner/repo",
				AssetRegex:   &invalidRegex,
			},
			version:   "latest",
			response:  jsonResponse(releaseResponse(platformAsset(".zip"))),
			wantError: "invalid regex pattern",
		},
		{
			name: "no matching assets",
			binary: &database.Binary{
				ProviderPath: "owner/repo",
				Format:       ".tar.gz",
			},
			version:   "latest",
			response:  jsonResponse(releaseResponse("checksums.txt")),
			wantError: "no matching assets found",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			transport := testutil.NewRecordingTransport(test.response)
			_, _, err := FetchReleaseAsset(
				&http.Client{Transport: transport},
				test.binary,
				test.version,
			)
			if err == nil {
				t.Fatal("FetchReleaseAsset should fail")
			}
			if !strings.Contains(err.Error(), test.wantError) {
				t.Errorf("error = %q, want it to contain %q", err, test.wantError)
			}
		})
	}
}

func stringPointer(value string) *string {
	return &value
}
