package github

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"cturner8/binmate/internal/database"
	"cturner8/binmate/internal/testutil"
)

func TestFetchReleaseNotes(t *testing.T) {
	tests := []struct {
		name    string
		version string
		wantURL string
	}{
		{
			name:    "latest",
			version: "latest",
			wantURL: "https://api.github.com/repos/owner/repo/releases/latest",
		},
		{
			name:    "explicit tag",
			version: "v1.2.3",
			wantURL: "https://api.github.com/repos/owner/repo/releases/tags/v1.2.3",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			transport := testutil.NewRecordingTransport(testutil.HTTPResponse{
				Body: []byte(`{"name":"Release","tag_name":"v1.2.3","body":"Notes","draft":false,"prerelease":true}`),
			})
			binary := &database.Binary{ProviderPath: "owner/repo"}

			release, err := FetchReleaseNotes(
				&http.Client{Transport: transport},
				binary,
				test.version,
			)
			if err != nil {
				t.Fatalf("FetchReleaseNotes: %v", err)
			}
			if release.TagName != "v1.2.3" || release.Body != "Notes" || !release.Prerelease {
				t.Errorf("unexpected release: %+v", release)
			}

			requests := transport.Requests()
			if len(requests) != 1 {
				t.Fatalf("requests = %d, want 1", len(requests))
			}
			if requests[0].URL != test.wantURL {
				t.Errorf("URL = %q, want %q", requests[0].URL, test.wantURL)
			}
			assertGitHubJSONHeader(t, requests[0])
		})
	}
}

func TestFetchReleaseNotesErrors(t *testing.T) {
	tests := []struct {
		name      string
		binary    *database.Binary
		response  testutil.HTTPResponse
		wantError string
	}{
		{
			name:      "missing provider path",
			binary:    &database.Binary{},
			wantError: "path is required",
		},
		{
			name:      "transport error",
			binary:    &database.Binary{ProviderPath: "owner/repo"},
			response:  testutil.HTTPResponse{Err: errors.New("network down")},
			wantError: "network down",
		},
		{
			name:   "API error body",
			binary: &database.Binary{ProviderPath: "owner/repo"},
			response: testutil.HTTPResponse{
				StatusCode: http.StatusUnauthorized,
				Body:       []byte("bad credentials"),
			},
			wantError: "GitHub API returned 401: bad credentials",
		},
		{
			name:      "malformed response",
			binary:    &database.Binary{ProviderPath: "owner/repo"},
			response:  testutil.HTTPResponse{Body: []byte(`{"tag_name":`)},
			wantError: "failed to decode release info",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			transport := testutil.NewRecordingTransport(test.response)
			_, err := FetchReleaseNotes(
				&http.Client{Transport: transport},
				&database.Binary{ProviderPath: test.binary.ProviderPath},
				"latest",
			)
			if err == nil {
				t.Fatal("FetchReleaseNotes should fail")
			}
			if !strings.Contains(err.Error(), test.wantError) {
				t.Errorf("error = %q, want it to contain %q", err, test.wantError)
			}
		})
	}
}

func TestListAvailableVersionsFiltersDraftsAndSortsNewestFirst(t *testing.T) {
	transport := testutil.NewRecordingTransport(testutil.HTTPResponse{
		Body: []byte(`[
			{"tag_name":"v1.0.0","published_at":"2026-01-01T00:00:00Z"},
			{"tag_name":"draft","draft":true,"published_at":"2026-04-01T00:00:00Z"},
			{"tag_name":"v3.0.0","published_at":"2026-03-01T00:00:00Z"},
			{"tag_name":"v2.0.0","published_at":"2026-02-01T00:00:00Z"}
		]`),
	})

	releases, err := ListAvailableVersions(
		&http.Client{Transport: transport},
		&database.Binary{ProviderPath: "owner/repo"},
		0,
	)
	if err != nil {
		t.Fatalf("ListAvailableVersions: %v", err)
	}
	wantTags := []string{"v3.0.0", "v2.0.0", "v1.0.0"}
	if len(releases) != len(wantTags) {
		t.Fatalf("releases = %d, want %d", len(releases), len(wantTags))
	}
	for i, want := range wantTags {
		if releases[i].TagName != want {
			t.Errorf("release %d tag = %q, want %q", i, releases[i].TagName, want)
		}
	}

	requests := transport.Requests()
	if len(requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(requests))
	}
	wantURL := "https://api.github.com/repos/owner/repo/releases?per_page=30"
	if requests[0].URL != wantURL {
		t.Errorf("URL = %q, want %q", requests[0].URL, wantURL)
	}
	assertGitHubJSONHeader(t, requests[0])
}

func TestListAvailableVersionsUsesRequestedLimit(t *testing.T) {
	transport := testutil.NewRecordingTransport(testutil.HTTPResponse{Body: []byte(`[]`)})

	_, err := ListAvailableVersions(
		&http.Client{Transport: transport},
		&database.Binary{ProviderPath: "owner/repo"},
		7,
	)
	if err != nil {
		t.Fatalf("ListAvailableVersions: %v", err)
	}
	requests := transport.Requests()
	if len(requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(requests))
	}
	if requests[0].URL != "https://api.github.com/repos/owner/repo/releases?per_page=7" {
		t.Errorf("URL = %q", requests[0].URL)
	}
}

func TestListAvailableVersionsErrors(t *testing.T) {
	tests := []struct {
		name      string
		binary    *database.Binary
		response  testutil.HTTPResponse
		wantError string
	}{
		{
			name:      "missing provider path",
			binary:    &database.Binary{},
			wantError: "path is required",
		},
		{
			name:      "transport error",
			binary:    &database.Binary{ProviderPath: "owner/repo"},
			response:  testutil.HTTPResponse{Err: errors.New("network down")},
			wantError: "network down",
		},
		{
			name:   "API error body",
			binary: &database.Binary{ProviderPath: "owner/repo"},
			response: testutil.HTTPResponse{
				StatusCode: http.StatusTooManyRequests,
				Body:       []byte("slow down"),
			},
			wantError: "GitHub API returned 429: slow down",
		},
		{
			name:      "malformed response",
			binary:    &database.Binary{ProviderPath: "owner/repo"},
			response:  testutil.HTTPResponse{Body: []byte(`[`)},
			wantError: "failed to decode releases",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			transport := testutil.NewRecordingTransport(test.response)
			_, err := ListAvailableVersions(
				&http.Client{Transport: transport},
				test.binary,
				1,
			)
			if err == nil {
				t.Fatal("ListAvailableVersions should fail")
			}
			if !strings.Contains(err.Error(), test.wantError) {
				t.Errorf("error = %q, want it to contain %q", err, test.wantError)
			}
		})
	}
}

func TestGetRepositoryInfo(t *testing.T) {
	transport := testutil.NewRecordingTransport(testutil.HTTPResponse{
		Body: []byte(`{
			"name":"repo",
			"full_name":"owner/repo",
			"description":"Repository description",
			"stargazers_count":12,
			"forks_count":3,
			"html_url":"https://github.com/owner/repo"
		}`),
	})

	info, err := GetRepositoryInfo(
		&http.Client{Transport: transport},
		&database.Binary{ProviderPath: "owner/repo"},
	)
	if err != nil {
		t.Fatalf("GetRepositoryInfo: %v", err)
	}
	if info.FullName != "owner/repo" || info.StargazersCount != 12 || info.ForksCount != 3 {
		t.Errorf("unexpected repository info: %+v", info)
	}

	requests := transport.Requests()
	if len(requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(requests))
	}
	if requests[0].URL != "https://api.github.com/repos/owner/repo" {
		t.Errorf("URL = %q", requests[0].URL)
	}
	assertGitHubJSONHeader(t, requests[0])
}

func TestGetRepositoryInfoErrors(t *testing.T) {
	tests := []struct {
		name      string
		binary    *database.Binary
		response  testutil.HTTPResponse
		wantError string
	}{
		{
			name:      "missing provider path",
			binary:    &database.Binary{},
			wantError: "path is required",
		},
		{
			name:      "transport error",
			binary:    &database.Binary{ProviderPath: "owner/repo"},
			response:  testutil.HTTPResponse{Err: errors.New("network down")},
			wantError: "network down",
		},
		{
			name:   "API error body",
			binary: &database.Binary{ProviderPath: "owner/repo"},
			response: testutil.HTTPResponse{
				StatusCode: http.StatusNotFound,
				Body:       []byte("not found"),
			},
			wantError: "GitHub API returned 404: not found",
		},
		{
			name:      "malformed response",
			binary:    &database.Binary{ProviderPath: "owner/repo"},
			response:  testutil.HTTPResponse{Body: []byte(`{`)},
			wantError: "failed to decode repository info",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			transport := testutil.NewRecordingTransport(test.response)
			_, err := GetRepositoryInfo(
				&http.Client{Transport: transport},
				test.binary,
			)
			if err == nil {
				t.Fatal("GetRepositoryInfo should fail")
			}
			if !strings.Contains(err.Error(), test.wantError) {
				t.Errorf("error = %q, want it to contain %q", err, test.wantError)
			}
		})
	}
}

func TestStarRepositorySuccessStatuses(t *testing.T) {
	for _, status := range []int{http.StatusNoContent, http.StatusNotModified} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			transport := testutil.NewRecordingTransport(testutil.HTTPResponse{
				StatusCode: status,
			})

			err := StarRepository(
				&http.Client{Transport: transport},
				&database.Binary{ProviderPath: "owner/repo"},
			)
			if err != nil {
				t.Fatalf("StarRepository: %v", err)
			}

			requests := transport.Requests()
			if len(requests) != 1 {
				t.Fatalf("requests = %d, want 1", len(requests))
			}
			if requests[0].Method != http.MethodPut {
				t.Errorf("method = %q, want %q", requests[0].Method, http.MethodPut)
			}
			if requests[0].URL != "https://api.github.com/user/starred/owner/repo" {
				t.Errorf("URL = %q", requests[0].URL)
			}
			assertGitHubJSONHeader(t, requests[0])
		})
	}
}

func TestStarRepositoryValidationAndResponseErrors(t *testing.T) {
	tests := []struct {
		name      string
		path      string
		response  testutil.HTTPResponse
		wantError string
	}{
		{
			name:      "missing path",
			wantError: "path is required",
		},
		{
			name:      "missing owner",
			path:      "/repo",
			wantError: "invalid GitHub repository path",
		},
		{
			name:      "missing repository",
			path:      "owner/",
			wantError: "invalid GitHub repository path",
		},
		{
			name:      "too many path parts",
			path:      "owner/repo/extra",
			wantError: "invalid GitHub repository path",
		},
		{
			name:      "transport error",
			path:      "owner/repo",
			response:  testutil.HTTPResponse{Err: errors.New("network down")},
			wantError: "network down",
		},
		{
			name: "API error body",
			path: "owner/repo",
			response: testutil.HTTPResponse{
				StatusCode: http.StatusForbidden,
				Body:       []byte("forbidden"),
			},
			wantError: "GitHub API returned 403: forbidden",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			transport := testutil.NewRecordingTransport(test.response)
			err := StarRepository(
				&http.Client{Transport: transport},
				&database.Binary{ProviderPath: test.path},
			)
			if err == nil {
				t.Fatal("StarRepository should fail")
			}
			if !strings.Contains(err.Error(), test.wantError) {
				t.Errorf("error = %q, want it to contain %q", err, test.wantError)
			}
		})
	}
}

func assertGitHubJSONHeader(t *testing.T, request testutil.RecordedRequest) {
	t.Helper()
	if request.Header.Get("Accept") != "application/vnd.github+json" {
		t.Errorf("Accept = %q, want %q", request.Header.Get("Accept"), "application/vnd.github+json")
	}
}
