//go:build unit

/*
 * @license
 * Copyright 2023 Dynatrace LLC
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 * http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package metadata

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	corerest "github.com/dynatrace/dynatrace-configuration-as-code-core/api/rest"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/testutils"
)

func newClassicEnvironmentDomainServer(t *testing.T, statusCode int, body string) (*httptest.Server, *url.URL) {
	t.Helper()
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET "+ClassicEnvironmentDomainPath, func(w http.ResponseWriter, r *http.Request) {
		testutils.WriteJSON(w, statusCode, body)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	serverURL, err := url.Parse(server.URL)
	require.NoError(t, err)
	return server, serverURL
}

func TestGetDynatraceClassicURL(t *testing.T) {

	t.Run("client GET error results in error", func(t *testing.T) {
		server := httptest.NewServer(testutils.NoCallsMux(t))
		defer server.Close()
		serverURL, err := url.Parse(server.URL)
		require.NoError(t, err)

		classicURL, err := GetDynatraceClassicURL(t.Context(), *corerest.NewClient(serverURL, &http.Client{Transport: &testutils.ErrorTransport{}}))
		assert.Empty(t, classicURL)
		assert.Error(t, err)
	})

	t.Run("server responds with code != 200 results in error", func(t *testing.T) {
		server, serverURL := newClassicEnvironmentDomainServer(t, http.StatusNotFound, "{}")

		classicURL, err := GetDynatraceClassicURL(t.Context(), *corerest.NewClient(serverURL, server.Client()))
		assert.Empty(t, classicURL)
		assert.Error(t, err)
	})

	t.Run("unauthorized response on non-platform URL hints at classic URL misuse", func(t *testing.T) {
		server, serverURL := newClassicEnvironmentDomainServer(t, http.StatusUnauthorized, "{}")

		// the test server URL does not match the Platform URL pattern (.apps.)
		classicURL, err := GetDynatraceClassicURL(t.Context(), *corerest.NewClient(serverURL, server.Client()))
		assert.Empty(t, classicURL)
		assert.ErrorContains(t, err, "does not look like a Dynatrace Platform URL")
	})

	t.Run("server response with invalid data", func(t *testing.T) {
		server, serverURL := newClassicEnvironmentDomainServer(t, http.StatusOK, "}")

		classicURL, err := GetDynatraceClassicURL(t.Context(), *corerest.NewClient(serverURL, server.Client()))
		assert.Empty(t, classicURL)
		assert.Error(t, err)
	})

	t.Run("server response with valid data", func(t *testing.T) {
		server, serverURL := newClassicEnvironmentDomainServer(t, http.StatusOK, `{"domain" : "https://classic.env.com"}`)

		classicURL, err := GetDynatraceClassicURL(t.Context(), *corerest.NewClient(serverURL, server.Client()))
		assert.EqualValues(t, "https://classic.env.com", classicURL)
		assert.NoError(t, err)
	})
}

func TestIsPlatformURL(t *testing.T) {
	tests := map[string]bool{
		"https://env-id.apps.dynatrace.com": true,
		"https://env-id.live.dynatrace.com": false,
		"https://env-id.dynatrace.com":      false,
		"":                                  false,
	}
	for url, want := range tests {
		assert.Equalf(t, want, IsPlatformURL(url), "IsPlatformURL(%q)", url)
	}
}
