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

package trafficlogs

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"

	lib "github.com/dynatrace/dynatrace-configuration-as-code-core/api/rest"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/secret"
)

func TestFileBasedLogger_Log(t *testing.T) {
	// Create a temporary file system for testing
	fs := afero.NewMemMapFs()

	// Create a new trafficLogger with the temporary file system
	logger := &trafficLogger{
		fs:           fs,
		reqFilePath:  "request.log",
		respFilePath: "response.log",
	}

	// Create a sample request and response
	request := httptest.NewRequest("GET", "http://some-url.com/get", bytes.NewBufferString("request body"))
	response := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(bytes.NewBufferString("response body")),
	}

	rr := lib.RequestResponse{
		Request:  request,
		Response: response,
	}

	logger.LogToFiles(rr)

	// Verify that the request and response logs are created
	assert.True(t, fileExists(fs, "request.log"))
	assert.True(t, fileExists(fs, "response.log"))
}

func fileExists(fs afero.Fs, path string) bool {
	exists, _ := afero.Exists(fs, path)
	return exists
}

func TestMaskedKeysFromEnvOrDefault(t *testing.T) {
	t.Run("defaults if not set", func(t *testing.T) {
		assert.Equal(t, secret.DefaultKeysToMask, maskedKeysFromEnvOrDefault())
	})

	t.Run("keys from env", func(t *testing.T) {
		t.Setenv(envMonacoSupportArchiveMaskKeys, "searchKey1,searchKey2,,searchKey3")
		assert.Equal(t, []string{"searchKey1", "searchKey2", "searchKey3"}, maskedKeysFromEnvOrDefault())
	})

	t.Run("spaces around keys are trimmed", func(t *testing.T) {
		t.Setenv(envMonacoSupportArchiveMaskKeys, " searchKey1, searchKey2 ,\tsearchKey3\t")
		assert.Equal(t, []string{"searchKey1", "searchKey2", "searchKey3"}, maskedKeysFromEnvOrDefault())
	})

	t.Run("keys of only spaces are dropped", func(t *testing.T) {
		t.Setenv(envMonacoSupportArchiveMaskKeys, "searchKey1, ,  ")
		assert.Equal(t, []string{"searchKey1"}, maskedKeysFromEnvOrDefault())
	})

	t.Run("no keys if only spaces", func(t *testing.T) {
		t.Setenv(envMonacoSupportArchiveMaskKeys, " ")
		assert.Empty(t, maskedKeysFromEnvOrDefault())
	})

	t.Run("no keys if empty", func(t *testing.T) {
		t.Setenv(envMonacoSupportArchiveMaskKeys, "")
		assert.Empty(t, maskedKeysFromEnvOrDefault())
	})
}
