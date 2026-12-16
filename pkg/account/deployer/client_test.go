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

package deployer

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace/dynatrace-configuration-as-code-core/api/rest"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/clients/accounts"
	accountmanagement "github.com/dynatrace/dynatrace-configuration-as-code-core/gen/account_management"
	"github.com/dynatrace/dynatrace-configuration-as-code-core/testutils"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/internal/featureflags"
	"github.com/dynatrace/dynatrace-configuration-as-code/v2/pkg/account"
)

func newTestServer(t *testing.T, mux *http.ServeMux) (*httptest.Server, *url.URL) {
	t.Helper()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	serverURL, err := url.Parse(server.URL)
	require.NoError(t, err)
	return server, serverURL
}

func TestClient_UpsertUser_UserAlreadyExists(t *testing.T) {

	payload := `{
	   "uid": "3288032b-9bdc-4480-bb11-2ec0ad2610b2",
	   "email": "abcd@ef.com",
	   "emergencyContact": false,
	   "userStatus": "PENDING",
	   "groups": []
 }`

	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/accounts/abcde/users/abcd@ef.com", func(w http.ResponseWriter, r *http.Request) {
		testutils.WriteJSON(w, http.StatusOK, payload)
	})

	server, serverURL := newTestServer(t, mux)
	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertUser(t.Context(), "abcd@ef.com")
	assert.NoError(t, err)
	assert.Equal(t, "abcd@ef.com", id)
}

func TestClient_UpsertUser_Get_Existing_Users_Fails(t *testing.T) {

	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/accounts/abcde/users/abcd@ef.com", func(w http.ResponseWriter, r *http.Request) {
		testutils.WriteJSON(w, http.StatusInternalServerError, `{}`)
	})

	server, serverURL := newTestServer(t, mux)
	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertUser(t.Context(), "abcd@ef.com")
	assert.Error(t, err)
	assert.Zero(t, id)
}

func TestClient_UpsertUser_CreateNewUser(t *testing.T) {

	var getCalls, postCalls int
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/accounts/abcde/users/abcd@ef.com", func(w http.ResponseWriter, r *http.Request) {
		getCalls++
		testutils.WriteJSON(w, http.StatusNotFound, `{}`)
	})
	mux.HandleFunc("POST /iam/v1/accounts/abcde/users", func(w http.ResponseWriter, r *http.Request) {
		postCalls++
		testutils.WriteJSON(w, http.StatusCreated, `{}`)
	})

	server, serverURL := newTestServer(t, mux)

	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertUser(t.Context(), "abcd@ef.com")
	assert.NoError(t, err)
	assert.Equal(t, "abcd@ef.com", id)
	assert.Equal(t, 1, getCalls)
	assert.Equal(t, 1, postCalls)
}

func TestClient_UpsertUser_CreatingNewFails(t *testing.T) {

	var getCalls, postCalls int
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/accounts/abcde/users/abcd@ef.com", func(w http.ResponseWriter, r *http.Request) {
		getCalls++
		testutils.WriteJSON(w, http.StatusNotFound, `{}`)
	})
	mux.HandleFunc("POST /iam/v1/accounts/abcde/users", func(w http.ResponseWriter, r *http.Request) {
		postCalls++
		testutils.WriteJSON(w, http.StatusInternalServerError, `{}`)
	})

	server, serverURL := newTestServer(t, mux)

	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertUser(t.Context(), "abcd@ef.com")
	assert.Error(t, err)
	assert.Zero(t, id)
	assert.Equal(t, 1, getCalls)
	assert.Equal(t, 1, postCalls)
}

const testAccountPutGroupResponseBody = `{
	"uuid": "5d9ba2f2-a00c-433b-b5fa-589c5120244b",
	"name": "my-group",
	"description": "group-description",
	"federatedAttributeValues": [],
	"owner": {}
 }`

func TestClient_UpsertGroup_UpdateExistingLocalGroupWorks(t *testing.T) {
	var getCalls, putCalls int
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/accounts/abcde/groups", func(w http.ResponseWriter, r *http.Request) {
		getCalls++
		testutils.WriteJSON(w, http.StatusOK, makeTestAccountGetGroupsResponseBody("LOCAL"))
	})
	mux.HandleFunc("PUT /iam/v1/accounts/abcde/groups/5d9ba2f2-a00c-433b-b5fa-589c5120244b", func(w http.ResponseWriter, r *http.Request) {
		putCalls++
		testutils.WriteJSON(w, http.StatusOK, testAccountPutGroupResponseBody)
	})

	server, serverURL := newTestServer(t, mux)

	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertGroup(t.Context(), "", Group{Name: "my-group"})
	assert.NoError(t, err)
	assert.Equal(t, 1, getCalls)
	assert.Equal(t, 1, putCalls)
	assert.Equal(t, "5d9ba2f2-a00c-433b-b5fa-589c5120244b", id)
}

func TestClient_UpsertGroup_UpdateExistingSCIMGroupSkipped(t *testing.T) {
	t.Setenv(featureflags.SkipReadOnlyAccountGroupUpdates.EnvName(), "true") // turn on SkipReadOnlyAccountGroupUpdates for this test

	var getCalls int
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/accounts/abcde/groups", func(w http.ResponseWriter, r *http.Request) {
		getCalls++
		testutils.WriteJSON(w, http.StatusOK, makeTestAccountGetGroupsResponseBody("SCIM"))
	})

	server, serverURL := newTestServer(t, mux)

	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertGroup(t.Context(), "", Group{Name: "my-group"})
	assert.NoError(t, err)
	assert.Equal(t, 1, getCalls)
	assert.Equal(t, "5d9ba2f2-a00c-433b-b5fa-589c5120244b", id)
}

func TestClient_UpsertGroup_UpdateExistingAllUsersGroupSkipped(t *testing.T) {
	t.Setenv(featureflags.SkipReadOnlyAccountGroupUpdates.EnvName(), "true") // turn on SkipReadOnlyAccountGroupUpdates for this test

	var getCalls int
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/accounts/abcde/groups", func(w http.ResponseWriter, r *http.Request) {
		getCalls++
		testutils.WriteJSON(w, http.StatusOK, makeTestAccountGetGroupsResponseBody("ALL_USERS"))
	})

	server, serverURL := newTestServer(t, mux)

	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertGroup(t.Context(), "", Group{Name: "my-group"})
	assert.NoError(t, err)
	assert.Equal(t, 1, getCalls)
	assert.Equal(t, "5d9ba2f2-a00c-433b-b5fa-589c5120244b", id)
}

func makeTestAccountGetGroupsResponseBody(owner string) string {
	return `{
	"count": 1,
	"items": [
		 {
		 "uuid": "5d9ba2f2-a00c-433b-b5fa-589c5120244b",
		 "name": "my-group",
		 "createdAt": "2024-11-06T17:42:22Z",
		 "updatedAt": "2024-11-06T17:42:22Z",
		 "description": "group-description",
		 "federatedAttributeValues": [],
		 "owner": "` + owner + `"
		 }
	 ]
 }`
}

func TestClient_UpsertGroup_Update_Existing_Fails(t *testing.T) {
	var getCalls, putCalls int
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/accounts/abcde/groups", func(w http.ResponseWriter, r *http.Request) {
		getCalls++
		testutils.WriteJSON(w, http.StatusOK, `{
   "count": 1,
   "items": [
	 {
	   "uuid": "5d9ba2f2-a00c-433b-b5fa-589c5120244b",
	   "name": "my-group",
	   "createdAt": "2024-11-06T17:42:22Z",
	   "updatedAt": "2024-11-06T17:42:22Z",
	   "description": "group-description",
	   "federatedAttributeValues": [],
	   "owner": "LOCAL"
	 }
   ]
 }`)
	})
	mux.HandleFunc("PUT /iam/v1/accounts/abcde/groups/5d9ba2f2-a00c-433b-b5fa-589c5120244b", func(w http.ResponseWriter, r *http.Request) {
		putCalls++
		testutils.WriteJSON(w, http.StatusInternalServerError, `{}`)
	})

	server, serverURL := newTestServer(t, mux)

	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertGroup(t.Context(), "", Group{Name: "my-group"})
	assert.Error(t, err)
	assert.Equal(t, 1, getCalls)
	assert.Equal(t, 1, putCalls)
	assert.Zero(t, id)
}
func TestClient_UpsertGroup_Getting_Existing_Groups_Fail(t *testing.T) {
	var getCalls int
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/accounts/abcde/groups", func(w http.ResponseWriter, r *http.Request) {
		getCalls++
		testutils.WriteJSON(w, http.StatusInternalServerError, `{}`)
	})

	server, serverURL := newTestServer(t, mux)

	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertGroup(t.Context(), "", Group{Name: "my-group"})
	assert.Error(t, err)
	assert.Equal(t, 1, getCalls)
	assert.Zero(t, id)
}
func TestClient_UpsertGroup_Create_New(t *testing.T) {
	var getCalls, postCalls int
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/accounts/abcde/groups", func(w http.ResponseWriter, r *http.Request) {
		getCalls++
		testutils.WriteJSON(w, http.StatusOK, `{"count": 0,"items": []}`)
	})
	mux.HandleFunc("POST /iam/v1/accounts/abcde/groups", func(w http.ResponseWriter, r *http.Request) {
		postCalls++
		testutils.WriteJSON(w, http.StatusOK, `[
   {
	 "uuid": "5d9ba2f2-a00c-433b-b5fa-589c5120244b",
	 "name": "my-group",
	 "description": "This is my group",
	 "createdAt": "2024-11-06T17:42:22Z",
	 "updatedAt": "2024-11-06T17:42:22Z",
	 "federatedAttributeValues": [],
	 "owner": "5d9ba2f2-a00c-433b-b5fa-589c5120244b"
   }
 ]`)
	})

	server, serverURL := newTestServer(t, mux)

	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertGroup(t.Context(), "", Group{Name: "my-group"})
	assert.NoError(t, err)
	assert.Equal(t, 1, getCalls)
	assert.Equal(t, 1, postCalls)
	assert.Equal(t, "5d9ba2f2-a00c-433b-b5fa-589c5120244b", id)
}
func TestClient_UpsertGroup_Create_New_Fails(t *testing.T) {
	var getCalls, postCalls int
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/accounts/abcde/groups", func(w http.ResponseWriter, r *http.Request) {
		getCalls++
		testutils.WriteJSON(w, http.StatusOK, `{"count": 0,"items": []}`)
	})
	mux.HandleFunc("POST /iam/v1/accounts/abcde/groups", func(w http.ResponseWriter, r *http.Request) {
		postCalls++
		testutils.WriteJSON(w, http.StatusInternalServerError, `{}`)
	})

	server, serverURL := newTestServer(t, mux)

	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertGroup(t.Context(), "", Group{Name: "my-group"})
	assert.Error(t, err)
	assert.Equal(t, 1, getCalls)
	assert.Equal(t, 1, postCalls)
	assert.Zero(t, id)
}

func TestClient_UpdateGroupPermissions(t *testing.T) {

	t.Run("Update Group Permissions - OK", func(t *testing.T) {
		var putCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/accounts/abcde/groups/10bcc894-9b24-4b39-b26d-61622d4e163e/permissions", func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			b, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, `[{"permissionName":"tenant-viewer","scope":"account","scopeType":"abcde"}]`, string(b))
			testutils.WriteJSON(w, http.StatusOK, `{"count": 0,"items": []}`)
		})
		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updatePermissions(t.Context(), "10bcc894-9b24-4b39-b26d-61622d4e163e", []accountmanagement.PermissionsDto{{
			PermissionName: "tenant-viewer",
			Scope:          "account",
			ScopeType:      "abcde",
		},
		})
		assert.Equal(t, 1, putCalls)
		assert.NoError(t, err)
	})

	t.Run("Update Group Permissions - API call fails", func(t *testing.T) {
		var putCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/accounts/abcde/groups/10bcc894-9b24-4b39-b26d-61622d4e163e/permissions", func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			testutils.WriteJSON(w, http.StatusInternalServerError, `{"error": "some-error"}`)
		})
		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updatePermissions(t.Context(), "10bcc894-9b24-4b39-b26d-61622d4e163e", []accountmanagement.PermissionsDto{{
			PermissionName: "tenant-viewer",
			Scope:          "account",
			ScopeType:      "abcde",
		},
		})
		assert.Equal(t, 1, putCalls)
		assert.Error(t, err)
		assert.Equal(t, "unable to update permissions of group with UUID 10bcc894-9b24-4b39-b26d-61622d4e163e (HTTP 500): {\"error\": \"some-error\"}", err.Error())
	})

	t.Run("Update Group Permissions - no group Id given", func(t *testing.T) {
		server, serverURL := newTestServer(t, testutils.NoCallsMux(t))

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updatePermissions(t.Context(), "", []accountmanagement.PermissionsDto{{
			PermissionName: "perm1",
			Scope:          "account",
			ScopeType:      "abcde",
		},
		})
		assert.Error(t, err)
		assert.Equal(t, "group id must not be empty", err.Error())
	})

	t.Run("Update Group Permissions - no permissions given", func(t *testing.T) {
		var putCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/accounts/abcde/groups/10bcc894-9b24-4b39-b26d-61622d4e163e/permissions", func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			b, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, `[]`, string(b))
			testutils.WriteJSON(w, http.StatusOK, `{"count": 0,"items": []}`)
		})
		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updatePermissions(t.Context(), "10bcc894-9b24-4b39-b26d-61622d4e163e", []accountmanagement.PermissionsDto{})
		assert.NoError(t, err)
		assert.Equal(t, 1, putCalls)
	})

	t.Run("Update Group Permissions - nil permissions are sent as empty list", func(t *testing.T) {
		var putCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT "+testGroupPermissionsPath, func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			b, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, `[]`, string(b))
			testutils.WriteJSON(w, http.StatusOK, `{}`)
		})
		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updatePermissions(t.Context(), "10bcc894-9b24-4b39-b26d-61622d4e163e", nil)
		assert.NoError(t, err)
		assert.Equal(t, 1, putCalls)
	})

	t.Run("Update Group Permissions - exactly MaxPermissionsSize permissions are overwritten in a single call", func(t *testing.T) {
		permissions := makeTestPermissions("tenant-viewer", MaxPermissionsSize)
		var putCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT "+testGroupPermissionsPath, func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			assert.Len(t, readPermissionsBody(t, r), MaxPermissionsSize)
			testutils.WriteJSON(w, http.StatusOK, `{}`)
		})
		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updatePermissions(t.Context(), testGroupUUID, permissions)
		assert.NoError(t, err)
		assert.Equal(t, 1, putCalls)
	})
}

const (
	testGroupUUID            = "10bcc894-9b24-4b39-b26d-61622d4e163e"
	testGroupPermissionsPath = "/iam/v1/accounts/abcde/groups/" + testGroupUUID + "/permissions"
)

func makeTestPermissions(permissionName string, count int) []accountmanagement.PermissionsDto {
	permissions := make([]accountmanagement.PermissionsDto, 0, count)
	for i := range count {
		permissions = append(permissions, accountmanagement.PermissionsDto{
			PermissionName: permissionName,
			Scope:          "env-" + strconv.Itoa(i),
			ScopeType:      "tenant",
		})
	}
	return permissions
}

func makeTestGetGroupPermissionsResponseBody(t *testing.T, permissions []accountmanagement.PermissionsDto) string {
	t.Helper()
	if permissions == nil {
		permissions = []accountmanagement.PermissionsDto{}
	}
	b, err := json.Marshal(accountmanagement.PermissionsGroupDto{
		Name:        "my-group",
		Owner:       "LOCAL",
		CreatedAt:   "2024-11-06T17:42:22Z",
		UpdatedAt:   "2024-11-06T17:42:22Z",
		Permissions: permissions,
	})
	require.NoError(t, err)
	return string(b)
}

func readPermissionsBody(t *testing.T, request *http.Request) []accountmanagement.PermissionsDto {
	t.Helper()
	var permissions []accountmanagement.PermissionsDto
	assert.NoError(t, json.NewDecoder(request.Body).Decode(&permissions))
	return permissions
}

func handleGetGroupPermissions(t *testing.T, mux *http.ServeMux, existing []accountmanagement.PermissionsDto) *int {
	t.Helper()
	body := makeTestGetGroupPermissionsResponseBody(t, existing)
	calls := 0
	mux.HandleFunc("GET "+testGroupPermissionsPath, func(w http.ResponseWriter, r *http.Request) {
		calls++
		testutils.WriteJSON(w, http.StatusOK, body)
	})
	return &calls
}

func handleAddGroupPermissions(t *testing.T, mux *http.ServeMux, expected ...[]accountmanagement.PermissionsDto) *int {
	t.Helper()
	expectedBodies := make([]string, 0, len(expected))
	for _, e := range expected {
		b, err := json.Marshal(e)
		require.NoError(t, err)
		expectedBodies = append(expectedBodies, string(b))
	}
	calls := 0
	mux.HandleFunc("POST "+testGroupPermissionsPath, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls > len(expectedBodies) {
			t.Errorf("unexpected POST call nr. %d", calls)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		actualBody, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		assert.JSONEq(t, expectedBodies[calls-1], string(actualBody))
		testutils.WriteJSON(w, http.StatusOK, `{}`)
	})
	return &calls
}

func handleRemoveGroupPermissions(t *testing.T, mux *http.ServeMux, expected ...accountmanagement.PermissionsDto) *int {
	t.Helper()
	calls := 0
	mux.HandleFunc("DELETE "+testGroupPermissionsPath, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls > len(expected) {
			t.Errorf("unexpected DELETE call nr. %d", calls)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		e := expected[calls-1]
		query := r.URL.Query()
		assert.Equal(t, e.PermissionName, query.Get("permission-name"))
		assert.Equal(t, e.Scope, query.Get("scope"))
		assert.Equal(t, e.ScopeType, query.Get("scope-type"))
		testutils.WriteJSON(w, http.StatusOK, `{}`)
	})
	return &calls
}

func TestClient_UpdateGroupPermissions_AboveMaxPermissionsSize(t *testing.T) {

	t.Run("missing permissions are added in chunks and surplus permissions are removed", func(t *testing.T) {
		// Arrange: 600 desired permissions, of which the first 50 already exist.
		// Additionally, 2 existing permissions are not desired anymore.
		desired := makeTestPermissions("tenant-viewer", 600)
		stale := makeTestPermissions("tenant-admin", 2)
		existing := append(slices.Clone(desired[:50]), stale...)
		toCreate := desired[50:]

		// Expect: GET existing, 550 creations split into 250 + 250 + 50, then one DELETE per stale permission.
		mux := testutils.NoCallsMux(t)
		getCalls := handleGetGroupPermissions(t, mux, existing)
		addCalls := handleAddGroupPermissions(t, mux, toCreate[:250], toCreate[250:500], toCreate[500:])
		removeCalls := handleRemoveGroupPermissions(t, mux, stale[0], stale[1])
		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updatePermissions(t.Context(), testGroupUUID, desired)
		assert.NoError(t, err)
		assert.Equal(t, 1, *getCalls)
		assert.Equal(t, 3, *addCalls)
		assert.Equal(t, 2, *removeCalls)
	})

	t.Run("no permissions exist yet - only additions are made", func(t *testing.T) {
		desired := makeTestPermissions("tenant-viewer", MaxPermissionsSize+1)

		mux := testutils.NoCallsMux(t)
		getCalls := handleGetGroupPermissions(t, mux, nil)
		addCalls := handleAddGroupPermissions(t, mux, desired[:MaxPermissionsSize], desired[MaxPermissionsSize:])
		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updatePermissions(t.Context(), testGroupUUID, desired)
		assert.NoError(t, err)
		assert.Equal(t, 1, *getCalls)
		assert.Equal(t, 2, *addCalls)
	})

	t.Run("all permissions already exist - no changes are made", func(t *testing.T) {
		desired := makeTestPermissions("tenant-viewer", MaxPermissionsSize+1)

		// existing permissions are returned in a different order and contain metadata,
		// which must not cause any additions or removals
		existing := slices.Clone(desired)
		slices.Reverse(existing)
		createdAt := "2024-11-06T17:42:22Z"
		for i := range existing {
			existing[i].CreatedAt = &createdAt
		}

		mux := testutils.NoCallsMux(t)
		getCalls := handleGetGroupPermissions(t, mux, existing)
		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updatePermissions(t.Context(), testGroupUUID, desired)
		assert.NoError(t, err)
		assert.Equal(t, 1, *getCalls)
	})

	t.Run("getting existing permissions fails", func(t *testing.T) {
		var getCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET "+testGroupPermissionsPath, func(w http.ResponseWriter, r *http.Request) {
			getCalls++
			testutils.WriteJSON(w, http.StatusInternalServerError, `{"error": "some-error"}`)
		})
		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updatePermissions(t.Context(), testGroupUUID, makeTestPermissions("tenant-viewer", MaxPermissionsSize+1))
		assert.EqualError(t, err, "unable to get permissions of group with UUID "+testGroupUUID+` (HTTP 500): {"error": "some-error"}`)
		assert.Equal(t, 1, getCalls)
	})

	t.Run("getting existing permissions returns 404 - error instead of panic", func(t *testing.T) {
		// handleClientResponseError treats 404 as success, so the empty result must be checked explicitly
		var getCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET "+testGroupPermissionsPath, func(w http.ResponseWriter, r *http.Request) {
			getCalls++
			testutils.WriteJSON(w, http.StatusNotFound, `{}`)
		})
		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updatePermissions(t.Context(), testGroupUUID, makeTestPermissions("tenant-viewer", MaxPermissionsSize+1))
		assert.EqualError(t, err, "unable to get permissions of group with UUID "+testGroupUUID+": the received data is empty")
		assert.Equal(t, 1, getCalls)
	})

	t.Run("adding permissions fails - no further calls are made", func(t *testing.T) {
		desired := makeTestPermissions("tenant-viewer", 2*MaxPermissionsSize+1)
		stale := makeTestPermissions("tenant-admin", 1)

		// the first chunk fails, so neither the second chunk nor the removal must be sent
		var postCalls int
		mux := testutils.NoCallsMux(t)
		getCalls := handleGetGroupPermissions(t, mux, stale)
		mux.HandleFunc("POST "+testGroupPermissionsPath, func(w http.ResponseWriter, r *http.Request) {
			postCalls++
			testutils.WriteJSON(w, http.StatusBadRequest, `{"error": "some-error"}`)
		})
		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updatePermissions(t.Context(), testGroupUUID, desired)
		assert.EqualError(t, err, "unable to create permissions of group with UUID "+testGroupUUID+` (HTTP 400): {"error": "some-error"}`)
		assert.Equal(t, 1, *getCalls)
		assert.Equal(t, 1, postCalls)
	})

	t.Run("removing a permission fails - no further calls are made", func(t *testing.T) {
		desired := makeTestPermissions("tenant-viewer", MaxPermissionsSize+1)
		stale := makeTestPermissions("tenant-admin", 2)
		existing := append(slices.Clone(desired), stale...)

		// the first removal fails, so the second one must not be sent
		var deleteCalls int
		mux := testutils.NoCallsMux(t)
		getCalls := handleGetGroupPermissions(t, mux, existing)
		mux.HandleFunc("DELETE "+testGroupPermissionsPath, func(w http.ResponseWriter, r *http.Request) {
			deleteCalls++
			testutils.WriteJSON(w, http.StatusInternalServerError, `{"error": "some-error"}`)
		})
		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updatePermissions(t.Context(), testGroupUUID, desired)
		assert.EqualError(t, err, "unable to delete permissions of group with UUID "+testGroupUUID+` (HTTP 500): {"error": "some-error"}`)
		assert.Equal(t, 1, *getCalls)
		assert.Equal(t, 1, deleteCalls)
	})
}

func TestClient_UpdatePolicyBindings(t *testing.T) {

	t.Run("Update Account Policy Bindings - OK", func(t *testing.T) {
		var groupBindingCalls, boundaryCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/repo/account/abcde/bindings/groups/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			groupBindingCalls++
			body, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, `{"policyUuids":["155a39a5-159f-475e-b2ff-681dad70896e"]}`, string(body))
			testutils.WriteJSON(w, http.StatusOK, `{}`)
		})
		mux.HandleFunc("PUT /iam/v1/repo/account/abcde/bindings/155a39a5-159f-475e-b2ff-681dad70896e/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			boundaryCalls++
			body, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, `{"boundaries" : ["11e8a1ca-7e75-4714-8f31-825d344094ae"]}`, string(body))
			testutils.WriteJSON(w, http.StatusOK, `{}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updateAccountPolicyBindings(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674745", map[string][]string{"155a39a5-159f-475e-b2ff-681dad70896e": {"11e8a1ca-7e75-4714-8f31-825d344094ae"}})
		assert.NoError(t, err)
		assert.Equal(t, 1, groupBindingCalls)
		assert.Equal(t, 1, boundaryCalls)
	})

	t.Run("Update Account Policy Bindings - API call fails", func(t *testing.T) {
		var groupBindingCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/repo/account/abcde/bindings/groups/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			groupBindingCalls++
			testutils.WriteJSON(w, http.StatusInternalServerError, `{"error" : "some-error"}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updateAccountPolicyBindings(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674745", map[string][]string{"155a39a5-159f-475e-b2ff-681dad70896e": {}})
		assert.Error(t, err)
		assert.Equal(t, "unable to update policy binding between group with UUID 8b78ac8d-74fd-456f-bb19-13e078674745 and policies with UUIDs [155a39a5-159f-475e-b2ff-681dad70896e] (HTTP 500): {\"error\" : \"some-error\"}", err.Error())
		assert.Equal(t, 1, groupBindingCalls)
	})

	t.Run("Update Account Policy Bindings - No group id given", func(t *testing.T) {
		server, serverURL := newTestServer(t, testutils.NoCallsMux(t))

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updateAccountPolicyBindings(t.Context(), "", map[string][]string{"155a39a5-159f-475e-b2ff-681dad70896e": {}})
		assert.Error(t, err)
		assert.Equal(t, "group id must not be empty", err.Error())
	})

	t.Run("Update Account Policy Bindings - empty policy uuids given", func(t *testing.T) {
		var groupBindingCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/repo/account/abcde/bindings/groups/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			groupBindingCalls++
			body, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, `{"policyUuids":[]}`, string(body))
			testutils.WriteJSON(w, http.StatusOK, `{}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updateAccountPolicyBindings(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674745", map[string][]string{})
		assert.NoError(t, err)
		assert.Equal(t, 1, groupBindingCalls)
	})

	t.Run("Update Environment Policy Bindings - OK", func(t *testing.T) {
		var groupBindingCalls, boundaryCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/repo/environment/env1234/bindings/groups/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			groupBindingCalls++
			body, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, `{"policyUuids":["155a39a5-159f-475e-b2ff-681dad70896e"]}`, string(body))
			testutils.WriteJSON(w, http.StatusOK, `{}`)
		})
		mux.HandleFunc("PUT /iam/v1/repo/environment/env1234/bindings/155a39a5-159f-475e-b2ff-681dad70896e/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			boundaryCalls++
			body, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, `{"boundaries" : ["11e8a1ca-7e75-4714-8f31-825d344094ae"]}`, string(body))
			testutils.WriteJSON(w, http.StatusOK, `{}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updateEnvironmentPolicyBindings(t.Context(), "env1234", "8b78ac8d-74fd-456f-bb19-13e078674745", map[string][]string{"155a39a5-159f-475e-b2ff-681dad70896e": {"11e8a1ca-7e75-4714-8f31-825d344094ae"}})
		assert.NoError(t, err)
		assert.Equal(t, 1, groupBindingCalls)
		assert.Equal(t, 1, boundaryCalls)
	})

	t.Run("Update Environment Policy Bindings - API call fails", func(t *testing.T) {
		var groupBindingCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/repo/environment/env1234/bindings/groups/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			groupBindingCalls++
			testutils.WriteJSON(w, http.StatusInternalServerError, `{"error" : "some-error"}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updateEnvironmentPolicyBindings(t.Context(), "env1234", "8b78ac8d-74fd-456f-bb19-13e078674745", map[string][]string{"155a39a5-159f-475e-b2ff-681dad70896e": {}})
		assert.Error(t, err)
		assert.Equal(t, "unable to update policy binding between group with UUID 8b78ac8d-74fd-456f-bb19-13e078674745 and policies with UUIDs [155a39a5-159f-475e-b2ff-681dad70896e] (HTTP 500): {\"error\" : \"some-error\"}", err.Error())
		assert.Equal(t, 1, groupBindingCalls)
	})

	t.Run("Update Environment Policy Bindings - No group id given", func(t *testing.T) {
		server, serverURL := newTestServer(t, testutils.NoCallsMux(t))

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updateEnvironmentPolicyBindings(t.Context(), "env1234", "", map[string][]string{"155a39a5-159f-475e-b2ff-681dad70896e": {}})
		assert.Error(t, err)
		assert.Equal(t, "group id must not be empty", err.Error())
	})

	t.Run("Update Environment Policy Bindings - empty policy uuids given", func(t *testing.T) {
		var groupBindingCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/repo/environment/env1234/bindings/groups/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			groupBindingCalls++
			body, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, `{"policyUuids":[]}`, string(body))
			testutils.WriteJSON(w, http.StatusOK, `{}`)
		})
		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updateEnvironmentPolicyBindings(t.Context(), "env1234", "8b78ac8d-74fd-456f-bb19-13e078674745", map[string][]string{})
		assert.NoError(t, err)
		assert.Equal(t, 1, groupBindingCalls)
	})

	t.Run("Update Environment Policy Bindings - empty environment name given", func(t *testing.T) {
		server, serverURL := newTestServer(t, testutils.NoCallsMux(t))

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updateEnvironmentPolicyBindings(t.Context(), "", "8b78ac8d-74fd-456f-bb19-13e078674745", map[string][]string{"155a39a5-159f-475e-b2ff-681dad70896e": {}})
		assert.Error(t, err)
		assert.Equal(t, "environment name must not be empty", err.Error())
	})
}

func TestClient_UpdateGroupBindings(t *testing.T) {

	t.Run("Update Group Bindings - OK", func(t *testing.T) {
		var putCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/accounts/abcde/users/8b78ac8d-74fd-456f-bb19-13e078674745/groups", func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			body, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, `["155a39a5-159f-475e-b2ff-681dad70896e"]`, string(body))
			testutils.WriteJSON(w, http.StatusOK, `{}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updateGroupBindings(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674745", []string{"155a39a5-159f-475e-b2ff-681dad70896e"})
		assert.NoError(t, err)
		assert.Equal(t, 1, putCalls)
	})

	t.Run("Update Group Bindings - API call fails", func(t *testing.T) {
		var putCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/accounts/abcde/users/8b78ac8d-74fd-456f-bb19-13e078674745/groups", func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			testutils.WriteJSON(w, http.StatusInternalServerError, `{"error" : "some-error"}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updateGroupBindings(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674745", []string{"155a39a5-159f-475e-b2ff-681dad70896e"})
		assert.Error(t, err)
		assert.Equal(t, "unable to add user 8b78ac8d-74fd-456f-bb19-13e078674745 to groups [155a39a5-159f-475e-b2ff-681dad70896e] (HTTP 500): {\"error\" : \"some-error\"}", err.Error())
		assert.Equal(t, 1, putCalls)
	})

	t.Run("Update Group Bindings - No group id given", func(t *testing.T) {
		server, serverURL := newTestServer(t, testutils.NoCallsMux(t))

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updateGroupBindings(t.Context(), "", []string{"155a39a5-159f-475e-b2ff-681dad70896e"})
		assert.Error(t, err)
		assert.Equal(t, "user id must not be empty", err.Error())
	})

	t.Run("Update Group Bindings - empty policy uuids given", func(t *testing.T) {
		var putCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/accounts/abcde/users/8b78ac8d-74fd-456f-bb19-13e078674745/groups", func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			body, _ := io.ReadAll(r.Body)
			assert.JSONEq(t, `[]`, string(body))
			testutils.WriteJSON(w, http.StatusOK, `{}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.updateGroupBindings(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674745", []string{})
		assert.NoError(t, err)
		assert.Equal(t, 1, putCalls)
	})

}

func TestClient_UpsertPolicy_UpdateExisting(t *testing.T) {
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/repo/account/abcde/policies", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "name=Monaco+Test+Policy", r.URL.RawQuery)
		testutils.WriteJSON(w, http.StatusOK, `{
   "policies": [
	 {
	   "uuid": "256d42d9-5a75-49d8-94cf-673c45b9410d",
	   "name": "my-policy",
	   "description": "This is my policy"
	 }
   ]
 }`)
	})
	mux.HandleFunc("PUT /iam/v1/repo/account/abcde/policies/256d42d9-5a75-49d8-94cf-673c45b9410d", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		assert.JSONEq(t, `{
   "description": "Just a monaco test policy",
   "name": "Monaco Test Policy",
   "statementQuery": "ALLOW automation:workflows:read;"
 }`, string(body))
		testutils.WriteJSON(w, http.StatusOK, `{"uuid": "256d42d9-5a75-49d8-94cf-673c45b9410d","name": "Monaco Test Policy", "tags": [], "description": "", "statementQuery":"", "statements": []}`)
	})

	server, serverURL := newTestServer(t, mux)
	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertPolicy(t.Context(), "account", "abcde", "", Policy{
		Name:           "Monaco Test Policy",
		Description:    "Just a monaco test policy",
		StatementQuery: "ALLOW automation:workflows:read;",
	})
	assert.NoError(t, err)
	assert.Equal(t, "256d42d9-5a75-49d8-94cf-673c45b9410d", id)
}

func TestClient_UpsertPolicy_UpdateExisting_UpdateFails(t *testing.T) {
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/repo/account/abcde/policies", func(w http.ResponseWriter, r *http.Request) {
		testutils.WriteJSON(w, http.StatusOK, `{
   "policies": [
	 {
	   "uuid": "256d42d9-5a75-49d8-94cf-673c45b9410d",
	   "name": "my-policy",
	   "description": "This is my policy"
	 }
   ]
 }`)
	})
	mux.HandleFunc("PUT /iam/v1/repo/account/abcde/policies/256d42d9-5a75-49d8-94cf-673c45b9410d", func(w http.ResponseWriter, r *http.Request) {
		testutils.WriteJSON(w, http.StatusInternalServerError, `{"error" : "some-error"}`)
	})

	server, serverURL := newTestServer(t, mux)
	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertPolicy(t.Context(), "account", "abcde", "", Policy{
		Name:           "Monaco Test Policy",
		Description:    "Just a monaco test policy",
		StatementQuery: "ALLOW automation:workflows:read;",
	})
	assert.Error(t, err)
	assert.Zero(t, id)
	assert.Equal(t, "unable to update policy with name: Monaco Test Policy (HTTP 500): {\"error\" : \"some-error\"}", err.Error())
}

func TestClient_UpsertPolicy_CreateNew(t *testing.T) {
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/repo/account/abcde/policies", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "name=Monaco+Test+Policy", r.URL.RawQuery)
		testutils.WriteJSON(w, http.StatusOK, `{"policies": []}`)
	})
	mux.HandleFunc("POST /iam/v1/repo/account/abcde/policies", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		assert.JSONEq(t, `{
   "description": "Just a monaco test policy",
   "name": "Monaco Test Policy",
   "statementQuery": "ALLOW automation:workflows:read;"
 }`, string(body))
		testutils.WriteJSON(w, http.StatusOK, `{"uuid": "5bc7ce51-a41f-47f3-a0ca-207c899c7747","name": "Monaco Test Policy",  "description": "Just a monaco test policy", "tags": [], "statementQuery": "ALLOW automation:workflows:read;", "statements":[]}`)
	})

	server, serverURL := newTestServer(t, mux)
	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertPolicy(t.Context(), "account", "abcde", "", Policy{
		Name:           "Monaco Test Policy",
		Description:    "Just a monaco test policy",
		StatementQuery: "ALLOW automation:workflows:read;",
	})
	assert.NoError(t, err)
	assert.Equal(t, "5bc7ce51-a41f-47f3-a0ca-207c899c7747", id)
}

func TestClient_UpsertPolicy_CreateNew_CreateFails(t *testing.T) {
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/repo/account/abcde/policies", func(w http.ResponseWriter, r *http.Request) {
		testutils.WriteJSON(w, http.StatusOK, `{"policies": []}`)
	})
	mux.HandleFunc("POST /iam/v1/repo/account/abcde/policies", func(w http.ResponseWriter, r *http.Request) {
		testutils.WriteJSON(w, http.StatusInternalServerError, `{"error" : "some-error"}`)
	})

	server, serverURL := newTestServer(t, mux)
	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertPolicy(t.Context(), "account", "abcde", "", Policy{
		Name:           "Monaco Test Policy",
		Description:    "Just a monaco test policy",
		StatementQuery: "ALLOW automation:workflows:read;",
	})
	assert.Error(t, err)
	assert.Zero(t, id)
	assert.Equal(t, "unable to create policy with name: Monaco Test Policy (HTTP 500): {\"error\" : \"some-error\"}", err.Error())
}

func TestClient_UpsertPolicy_GetPoliciesFails(t *testing.T) {
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/repo/account/abcde/policies", func(w http.ResponseWriter, r *http.Request) {
		testutils.WriteJSON(w, http.StatusInternalServerError, `{"error" : "some-error"}`)
	})

	server, serverURL := newTestServer(t, mux)
	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertPolicy(t.Context(), "account", "abcde", "", Policy{
		Name:           "Monaco Test Policy",
		Description:    "Just a monaco test policy",
		StatementQuery: "ALLOW automation:workflows:read;",
	})
	assert.Error(t, err)
	assert.Zero(t, id)
	assert.Equal(t, "unable to get policy with name: Monaco Test Policy (HTTP 500): {\"error\" : \"some-error\"}", err.Error())
}

func TestClient_GetGlobalPolicies(t *testing.T) {
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/repo/global/global/policies", func(w http.ResponseWriter, r *http.Request) {
		assert.Empty(t, r.URL.RawQuery)
		testutils.WriteJSON(w, http.StatusOK, `{
   "policies": [
	 {
	   "uuid": "8d68fb35-0fa9-499e-b924-55f1629dc71e",
	   "name": "Policy 1",
	   "description": "I am policy 1"
	 },
	 {
	   "uuid": "a6f0bf51-dc92-4712-8fe7-73dfff2c3898",
	   "name": "Policy 2",
	   "description": "I am policy 2"
	 }
   ]
 }`)
	})

	server, serverURL := newTestServer(t, mux)
	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	policiesMap, err := instance.getGlobalPolicies(t.Context())
	assert.NoError(t, err)
	assert.Len(t, policiesMap, 2)
	assert.Equal(t, policiesMap["Policy 1"], "8d68fb35-0fa9-499e-b924-55f1629dc71e")
	assert.Equal(t, policiesMap["Policy 2"], "a6f0bf51-dc92-4712-8fe7-73dfff2c3898")

}

func TestClient_UpsertBoundary_UpdateExisting(t *testing.T) {
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/repo/account/abcde/boundaries", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "page=1&size=100", r.URL.RawQuery)
		testutils.WriteJSON(w, http.StatusOK, `{
  "pageSize": 1,
  "pageNumber": 1,
  "totalCount": 1,
  "content": [
	{
	  "uuid": "256d42d9-5a75-49d8-94cf-673c45b9410d",
	  "name": "Monaco Test Boundary",
	  "boundaryQuery": "cloudautomation:event = \"helloworld\";",
	  "levelType": "account",
	  "levelId": "abcde",
	  "boundaryConditions": [],
	  "metadata": null
	}
  ]
}`)
	})
	mux.HandleFunc("PUT /iam/v1/repo/account/abcde/boundaries/256d42d9-5a75-49d8-94cf-673c45b9410d", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		assert.JSONEq(t, `{
   "name": "Monaco Test Boundary",
   "boundaryQuery": "cloudautomation:event = \"goodbye\";",
   "metadata": null
 }`, string(body))
		testutils.WriteJSON(w, http.StatusOK, `{
	"uuid": "256d42d9-5a75-49d8-94cf-673c45b9410d",
	"name": "Monaco Test Boundary",
	"tags": [],
	"description": "",
	"boundaryQuery":"cloudautomation:event = \"goodbye\";",
	"boundaryConditions": [],
	"levelType": "account",
	"levelId": "abcde",
	"statements": [],
	"metadata": null
}`)
	})

	server, serverURL := newTestServer(t, mux)
	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertBoundary(t.Context(), "", Boundary{
		Name:          "Monaco Test Boundary",
		BoundaryQuery: "cloudautomation:event = \"goodbye\";",
	})
	assert.NoError(t, err)
	assert.Equal(t, "256d42d9-5a75-49d8-94cf-673c45b9410d", id)
}

func TestClient_UpsertBoundary_UpdateExisting_UpdateFails(t *testing.T) {
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/repo/account/abcde/boundaries", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "page=1&size=100", r.URL.RawQuery)
		testutils.WriteJSON(w, http.StatusOK, `{
  "pageSize": 1,
  "pageNumber": 1,
  "totalCount": 1,
  "content": [
	{
	  "uuid": "256d42d9-5a75-49d8-94cf-673c45b9410d",
	  "name": "Monaco Test Boundary",
	  "boundaryQuery": "cloudautomation:event = \"helloworld\";",
	  "levelType": "account",
	  "levelId": "abcde",
	  "boundaryConditions": [],
	  "metadata": null
	}
  ]
}`)
	})
	mux.HandleFunc("PUT /iam/v1/repo/account/abcde/boundaries/256d42d9-5a75-49d8-94cf-673c45b9410d", func(w http.ResponseWriter, r *http.Request) {
		testutils.WriteJSON(w, http.StatusInternalServerError, `{"error" : "some-error"}`)
	})

	server, serverURL := newTestServer(t, mux)
	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertBoundary(t.Context(), "", Boundary{
		Name:          "Monaco Test Boundary",
		BoundaryQuery: "cloudautomation:event = \"goodbye\";",
	})
	assert.Error(t, err)
	assert.Zero(t, id)
	assert.Equal(t, "unable to update boundary with name: Monaco Test Boundary (HTTP 500): {\"error\" : \"some-error\"}", err.Error())
}

func TestClient_UpsertBoundary_CreateNew(t *testing.T) {
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/repo/account/abcde/boundaries", func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "page=1&size=100", r.URL.RawQuery)
		testutils.WriteJSON(w, http.StatusOK, `{
  "pageSize": 0,
  "pageNumber": 1,
  "totalCount": 0,
  "content": []
}`)
	})
	mux.HandleFunc("POST /iam/v1/repo/account/abcde/boundaries", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		assert.JSONEq(t, `{
   "name": "Monaco Test Boundary",
   "boundaryQuery": "cloudautomation:event = \"goodbye\";",
   "metadata": null
 }`, string(body))
		testutils.WriteJSON(w, http.StatusOK, `{
	"uuid": "256d42d9-5a75-49d8-94cf-673c45b9410d",
	"name": "Monaco Test Boundary",
	"tags": [],
	"description": "",
	"boundaryQuery":"cloudautomation:event = \"goodbye\";",
	"boundaryConditions": [],
	"levelType": "account",
	"levelId": "abcde",
	"statements": [],
	"metadata": null
}`)
	})

	server, serverURL := newTestServer(t, mux)
	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertBoundary(t.Context(), "", Boundary{
		Name:          "Monaco Test Boundary",
		BoundaryQuery: "cloudautomation:event = \"goodbye\";",
	})
	assert.NoError(t, err)
	assert.Equal(t, "256d42d9-5a75-49d8-94cf-673c45b9410d", id)
}

func TestClient_UpsertBoundary_CreateNew_CreateFails(t *testing.T) {
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/repo/account/abcde/boundaries", func(w http.ResponseWriter, r *http.Request) {
		testutils.WriteJSON(w, http.StatusOK, `{
  "pageSize": 0,
  "pageNumber": 1,
  "totalCount": 0,
  "content": []
}`)
	})
	mux.HandleFunc("POST /iam/v1/repo/account/abcde/boundaries", func(w http.ResponseWriter, r *http.Request) {
		testutils.WriteJSON(w, http.StatusInternalServerError, `{"error" : "some-error"}`)
	})

	server, serverURL := newTestServer(t, mux)
	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertBoundary(t.Context(), "", Boundary{
		Name:          "Monaco Test Boundary",
		BoundaryQuery: "cloudautomation:event = \"goodbye\";",
	})
	assert.Error(t, err)
	assert.Zero(t, id)
	assert.Equal(t, "unable to create boundary with name: Monaco Test Boundary (HTTP 500): {\"error\" : \"some-error\"}", err.Error())
}

func TestClient_UpsertBoundary_GetPoliciesFails(t *testing.T) {
	mux := testutils.NoCallsMux(t)
	mux.HandleFunc("GET /iam/v1/repo/account/abcde/boundaries", func(w http.ResponseWriter, r *http.Request) {
		testutils.WriteJSON(w, http.StatusInternalServerError, `{"error" : "some-error"}`)
	})

	server, serverURL := newTestServer(t, mux)
	instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
	id, err := instance.upsertBoundary(t.Context(), "", Boundary{
		Name:          "Monaco Test Boundary",
		BoundaryQuery: "cloudautomation:event = \"goodbye\";",
	})
	assert.Error(t, err)
	assert.Zero(t, id)
	assert.Equal(t, "failed to get boundaries (HTTP 500): {\"error\" : \"some-error\"}", err.Error())
}

func TestClient_DeleteAllEnvironmentPolicyBindings(t *testing.T) {

	t.Run("Delete all Policy Bindings - delete call fails", func(t *testing.T) {
		var envCalls, bindingCalls, deleteCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /env/v2/accounts/abcde/environments", func(w http.ResponseWriter, r *http.Request) {
			envCalls++
			testutils.WriteJSON(w, http.StatusOK, `{"data":[{"id":"vsy13800","url":"https://vsy13800.dev.dynatracelabs.com","active":true,"name": "vsy13800"}]}`)
		})
		mux.HandleFunc("GET /iam/v1/repo/environment/vsy13800/bindings/groups/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			bindingCalls++
			testutils.WriteJSON(w, http.StatusOK, `{"policyUuids":["4136e779-3447-4d6f-8457-745dc23c00da","425179d0-791a-4aeb-8c87-c61207bfffd9"]}`)
		})
		mux.HandleFunc("DELETE /iam/v1/repo/environment/vsy13800/bindings/4136e779-3447-4d6f-8457-745dc23c00da/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			deleteCalls++
			assert.Equal(t, "forceMultiple=true", r.URL.RawQuery)
			testutils.WriteJSON(w, http.StatusInternalServerError, `{ "error" : "something went wrong}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.deleteAllEnvironmentPolicyBindings(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674745")
		assert.Error(t, err)
		assert.Equal(t, 1, envCalls)
		assert.Equal(t, 1, bindingCalls)
		assert.Equal(t, 1, deleteCalls)
	})

	t.Run("Delete all Policy Bindings - getting bindings call fails", func(t *testing.T) {
		var envCalls, bindingCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /env/v2/accounts/abcde/environments", func(w http.ResponseWriter, r *http.Request) {
			envCalls++
			testutils.WriteJSON(w, http.StatusOK, `{"data":[{"id":"vsy13800","url":"https://vsy13800.dev.dynatracelabs.com","active":true,"name": "vsy13800"}]}`)
		})
		mux.HandleFunc("GET /iam/v1/repo/environment/vsy13800/bindings/groups/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			bindingCalls++
			testutils.WriteJSON(w, http.StatusInternalServerError, `{"error" : " something went wrong"}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.deleteAllEnvironmentPolicyBindings(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674745")
		assert.Error(t, err)
		assert.Equal(t, 1, envCalls)
		assert.Equal(t, 1, bindingCalls)
	})

	t.Run("Delete all Policy Bindings - getting environments fails", func(t *testing.T) {
		var envCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /env/v2/accounts/abcde/environments", func(w http.ResponseWriter, r *http.Request) {
			envCalls++
			testutils.WriteJSON(w, http.StatusInternalServerError, `{"data":[{"id":"vsy13800","url":"https://vsy13800.dev.dynatracelabs.com","active":true}]}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.deleteAllEnvironmentPolicyBindings(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674745")
		assert.Error(t, err)
		assert.Equal(t, 1, envCalls)
	})
	t.Run("Delete all Policy Bindings - OK", func(t *testing.T) {
		var envCalls, bindingCalls, firstDeleteCalls, secondDeleteCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /env/v2/accounts/abcde/environments", func(w http.ResponseWriter, r *http.Request) {
			envCalls++
			testutils.WriteJSON(w, http.StatusOK, `{"data":[{"id":"vsy13800","url":"https://vsy13800.dev.dynatracelabs.com","active":true,"name": "vsy13800"}]}`)
		})
		mux.HandleFunc("GET /iam/v1/repo/environment/vsy13800/bindings/groups/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			bindingCalls++
			testutils.WriteJSON(w, http.StatusOK, `{"policyUuids":["4136e779-3447-4d6f-8457-745dc23c00da","425179d0-791a-4aeb-8c87-c61207bfffd9"]}`)
		})
		mux.HandleFunc("DELETE /iam/v1/repo/environment/vsy13800/bindings/4136e779-3447-4d6f-8457-745dc23c00da/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			firstDeleteCalls++
			assert.Equal(t, "forceMultiple=true", r.URL.RawQuery)
			testutils.WriteJSON(w, http.StatusOK, `{"policyUuids":["4136e779-3447-4d6f-8457-745dc23c00da","425179d0-791a-4aeb-8c87-c61207bfffd9"]}`)
		})
		mux.HandleFunc("DELETE /iam/v1/repo/environment/vsy13800/bindings/425179d0-791a-4aeb-8c87-c61207bfffd9/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			secondDeleteCalls++
			assert.Equal(t, "forceMultiple=true", r.URL.RawQuery)
			testutils.WriteJSON(w, http.StatusOK, `{"policyUuids":["4136e779-3447-4d6f-8457-745dc23c00da","425179d0-791a-4aeb-8c87-c61207bfffd9"]}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.deleteAllEnvironmentPolicyBindings(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674745")
		assert.NoError(t, err)
		assert.Equal(t, 1, envCalls)
		assert.Equal(t, 1, bindingCalls)
		assert.Equal(t, 1, firstDeleteCalls)
		assert.Equal(t, 1, secondDeleteCalls)
	})

	t.Run("Delete all Policy Bindings skips inactive ones", func(t *testing.T) {
		var envCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /env/v2/accounts/abcde/environments", func(w http.ResponseWriter, r *http.Request) {
			envCalls++
			testutils.WriteJSON(w, http.StatusOK, `{"data":[{"id":"vsy13800","url":"https://vsy13800.dev.dynatracelabs.com","active":false,"name": "vsy13800"}]}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		err := instance.deleteAllEnvironmentPolicyBindings(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674745")
		assert.NoError(t, err)
		assert.Equal(t, 1, envCalls)
	})

}

func TestClient_getServiceUserEmailByUid(t *testing.T) {

	t.Run("success if found", func(t *testing.T) {
		var getCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users/8b78ac8d-74fd-456f-bb19-13e078674744", func(w http.ResponseWriter, r *http.Request) {
			getCalls++
			testutils.WriteJSON(w, http.StatusOK, `{
  "uid": "8b78ac8d-74fd-456f-bb19-13e078674744",
  "email": "8b78ac8d-74fd-456f-bb19-13e078674744@service.sso.dynatrace.com",
  "name": "service-user",
  "surname": "string",
  "description": "string",
  "createdAt": "string",
  "groupUuid": "string"
}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		email, err := instance.getServiceUserEmailByUid(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674744")
		assert.NoError(t, err)
		assert.Equal(t, "8b78ac8d-74fd-456f-bb19-13e078674744@service.sso.dynatrace.com", email)
		assert.Equal(t, 1, getCalls)
	})

	t.Run("returns ResourceNotFoundError if not found", func(t *testing.T) {
		var getCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users/8b78ac8d-74fd-456f-bb19-13e078674744", func(w http.ResponseWriter, r *http.Request) {
			getCalls++
			testutils.WriteJSON(w, http.StatusNotFound, `{
  "error": true,
  "payload": null,
  "message": "Requested service user not found"
}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		_, err := instance.getServiceUserEmailByUid(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674744")
		rnfErr := ResourceNotFoundError{}
		assert.ErrorAs(t, err, &rnfErr)
		assert.Equal(t, 1, getCalls)
	})

	t.Run("returns an error if failed", func(t *testing.T) {
		var getCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			getCalls++
			testutils.WriteJSON(w, http.StatusBadRequest, "")
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		_, err := instance.getServiceUserEmailByUid(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674745")
		assert.Error(t, err)
		assert.Equal(t, 1, getCalls)
	})

	t.Run("returns an error if response empty", func(t *testing.T) {
		var getCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users/8b78ac8d-74fd-456f-bb19-13e078674745", func(w http.ResponseWriter, r *http.Request) {
			getCalls++
			testutils.WriteJSON(w, http.StatusOK, "")
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		_, err := instance.getServiceUserEmailByUid(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674745")
		assert.ErrorContains(t, err, "the received data are empty")
		assert.Equal(t, 1, getCalls)
	})
}

const testServiceUsersPageQuery = "page=1&page-size=1000"

func TestClient_getServiceUserEmailByName(t *testing.T) {

	t.Run("success if found", func(t *testing.T) {
		var listCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users", func(w http.ResponseWriter, r *http.Request) {
			listCalls++
			assert.Equal(t, testServiceUsersPageQuery, r.URL.RawQuery)
			testutils.WriteJSON(w, http.StatusOK, `{
  "results": [
    {
      "uid": "8b78ac8d-74fd-456f-bb19-13e078674744",
      "email": "8b78ac8d-74fd-456f-bb19-13e078674744@service.sso.dynatrace.com",
      "name": "service-user",
      "surname": "string",
      "description": "string",
      "createdAt": "string"
    }
  ],
  "totalCount": 1
}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		email, err := instance.getServiceUserEmailByName(t.Context(), "service-user")
		assert.NoError(t, err)
		assert.Equal(t, "8b78ac8d-74fd-456f-bb19-13e078674744@service.sso.dynatrace.com", email)
		assert.Equal(t, 1, listCalls)
	})

	t.Run("returns ResourceNotFoundError if not found", func(t *testing.T) {
		var listCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users", func(w http.ResponseWriter, r *http.Request) {
			listCalls++
			assert.Equal(t, testServiceUsersPageQuery, r.URL.RawQuery)
			testutils.WriteJSON(w, http.StatusOK, `{
  "results": [
    {
      "uid": "8b78ac8d-74fd-456f-bb19-13e078674745",
      "email": "8b78ac8d-74fd-456f-bb19-13e078674745@service.sso.dynatrace.com",
      "name": "service-user",
      "surname": "string",
      "description": "string",
      "createdAt": "string"
    }
  ],
  "totalCount": 1
}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		_, err := instance.getServiceUserEmailByName(t.Context(), "another-service-user")
		rnfErr := &ResourceNotFoundError{}
		assert.ErrorAs(t, err, &rnfErr)
		assert.Equal(t, 1, listCalls)
	})

	t.Run("returns an error if multiple are found", func(t *testing.T) {
		var listCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users", func(w http.ResponseWriter, r *http.Request) {
			listCalls++
			assert.Equal(t, testServiceUsersPageQuery, r.URL.RawQuery)
			testutils.WriteJSON(w, http.StatusOK, `{
  "results": [
    {
      "uid": "8b78ac8d-74fd-456f-bb19-13e078674744",
      "email": "8b78ac8d-74fd-456f-bb19-13e078674744@service.sso.dynatrace.com",
      "name": "service-user",
      "surname": "string",
      "description": "string",
      "createdAt": "string"
    },
    {
      "uid": "8b78ac8d-74fd-456f-bb19-13e078674744",
      "email": "8b78ac8d-74fd-456f-bb19-13e078674744@service.sso.dynatrace.com",
      "name": "service-user",
      "surname": "string",
      "description": "string",
      "createdAt": "string"
    }
  ],
  "totalCount": 2
}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		_, err := instance.getServiceUserEmailByName(t.Context(), "service-user")
		assert.ErrorContains(t, err, "found multiple service users")
		assert.Equal(t, 1, listCalls)
	})

	t.Run("returns an error if list failed", func(t *testing.T) {
		var listCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users", func(w http.ResponseWriter, r *http.Request) {
			listCalls++
			assert.Equal(t, testServiceUsersPageQuery, r.URL.RawQuery)
			testutils.WriteJSON(w, http.StatusBadRequest, "")
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		_, err := instance.getServiceUserEmailByName(t.Context(), "service-user")
		assert.Error(t, err)
		assert.Equal(t, 1, listCalls)
	})

	t.Run("returns an error if response empty", func(t *testing.T) {
		var listCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users", func(w http.ResponseWriter, r *http.Request) {
			listCalls++
			assert.Equal(t, testServiceUsersPageQuery, r.URL.RawQuery)
			testutils.WriteJSON(w, http.StatusOK, "")
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		_, err := instance.getServiceUserEmailByName(t.Context(), "service-user")
		assert.ErrorContains(t, err, "the received data are empty")
		assert.Equal(t, 1, listCalls)
	})
}

func TestClient_UpsertServiceUser(t *testing.T) {

	t.Run("upsert with ID and update works", func(t *testing.T) {
		var putCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/accounts/abcde/service-users/8b78ac8d-74fd-456f-bb19-13e078674744", func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			testutils.WriteJSON(w, http.StatusOK, "")
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		remoteId, err := instance.upsertServiceUser(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674744", ServiceUser{Name: "service-user", Description: new("A service user")})
		assert.NoError(t, err)
		assert.Equal(t, "8b78ac8d-74fd-456f-bb19-13e078674744", remoteId)
		assert.Equal(t, 1, putCalls)
	})

	t.Run("upsert with ID returns error if update fails", func(t *testing.T) {
		var putCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/accounts/abcde/service-users/8b78ac8d-74fd-456f-bb19-13e078674744", func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			testutils.WriteJSON(w, http.StatusBadRequest, "")
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		remoteId, err := instance.upsertServiceUser(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674744", ServiceUser{Name: "service-user", Description: new("A service user")})
		assert.Empty(t, remoteId)
		assert.ErrorContains(t, err, "failed to update service user")

		assert.Equal(t, 1, putCalls)
	})

	t.Run("upsert with ID returns error if service user not found", func(t *testing.T) {
		var putCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("PUT /iam/v1/accounts/abcde/service-users/8b78ac8d-74fd-456f-bb19-13e078674744", func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			testutils.WriteJSON(w, http.StatusNotFound, "")
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		remoteId, err := instance.upsertServiceUser(t.Context(), "8b78ac8d-74fd-456f-bb19-13e078674744", ServiceUser{Name: "service-user", Description: new("A service user")})
		assert.Empty(t, remoteId)
		assert.ErrorContains(t, err, "not found")

		assert.Equal(t, 1, putCalls)
	})

	t.Run("upsert with name succeeds", func(t *testing.T) {
		var listCalls, putCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users", func(w http.ResponseWriter, r *http.Request) {
			listCalls++
			assert.Equal(t, testServiceUsersPageQuery, r.URL.RawQuery)
			testutils.WriteJSON(w, http.StatusOK, `{
  "results": [
    {
      "uid": "8b78ac8d-74fd-456f-bb19-13e078674744",
      "email": "8b78ac8d-74fd-456f-bb19-13e078674744@service.sso.dynatrace.com",
      "name": "service-user",
      "surname": "string",
      "description": "string",
      "createdAt": "string"
    }
  ],
  "totalCount": 1
}`)
		})
		mux.HandleFunc("PUT /iam/v1/accounts/abcde/service-users/8b78ac8d-74fd-456f-bb19-13e078674744", func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			testutils.WriteJSON(w, http.StatusOK, "")
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		remoteId, err := instance.upsertServiceUser(t.Context(), "", ServiceUser{Name: "service-user", Description: new("A service user")})
		assert.Equal(t, "8b78ac8d-74fd-456f-bb19-13e078674744", remoteId)
		assert.NoError(t, err)

		assert.Equal(t, 1, listCalls)
		assert.Equal(t, 1, putCalls)
	})

	t.Run("upsert with name list fails", func(t *testing.T) {
		var listCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users", func(w http.ResponseWriter, r *http.Request) {
			listCalls++
			assert.Equal(t, testServiceUsersPageQuery, r.URL.RawQuery)
			testutils.WriteJSON(w, http.StatusBadRequest, "")
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		remoteId, err := instance.upsertServiceUser(t.Context(), "", ServiceUser{Name: "service-user", Description: new("A service user")})
		assert.Empty(t, remoteId)
		assert.ErrorContains(t, err, "failed to get service users")

		assert.Equal(t, 1, listCalls)
	})

	t.Run("upsert with name fails if multiple are found", func(t *testing.T) {
		var listCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users", func(w http.ResponseWriter, r *http.Request) {
			listCalls++
			assert.Equal(t, testServiceUsersPageQuery, r.URL.RawQuery)
			testutils.WriteJSON(w, http.StatusOK, `{
  "results": [
    {
      "uid": "8b78ac8d-74fd-456f-bb19-13e078674744",
      "email": "8b78ac8d-74fd-456f-bb19-13e078674744@service.sso.dynatrace.com",
      "name": "service-user",
      "surname": "string",
      "description": "string",
      "createdAt": "string"
    },
    {
      "uid": "8b78ac8d-74fd-456f-bb19-13e078674744",
      "email": "8b78ac8d-74fd-456f-bb19-13e078674744@service.sso.dynatrace.com",
      "name": "service-user",
      "surname": "string",
      "description": "string",
      "createdAt": "string"
    }
  ],
  "totalCount": 2
}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		remoteId, err := instance.upsertServiceUser(t.Context(), "", ServiceUser{Name: "service-user", Description: new("A service user")})
		assert.Empty(t, remoteId)
		assert.ErrorContains(t, err, "found multiple service users")

		assert.Equal(t, 1, listCalls)
	})

	t.Run("upsert with name creates if not found", func(t *testing.T) {
		var listCalls, postCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users", func(w http.ResponseWriter, r *http.Request) {
			listCalls++
			assert.Equal(t, testServiceUsersPageQuery, r.URL.RawQuery)
			testutils.WriteJSON(w, http.StatusOK, `{
  "results": [
    {
      "uid": "8b78ac8d-74fd-456f-bb19-13e078674744",
      "email": "8b78ac8d-74fd-456f-bb19-13e078674744@service.sso.dynatrace.com",
      "name": "service-user",
      "surname": "string",
      "description": "string",
      "createdAt": "string"
    }
  ],
  "totalCount": 1
}`)
		})
		mux.HandleFunc("POST /iam/v1/accounts/abcde/service-users", func(w http.ResponseWriter, r *http.Request) {
			postCalls++
			testutils.WriteJSON(w, http.StatusOK, `{
  "uid": "8b78ac8d-74fd-456f-bb19-13e078674745",
  "email": "8b78ac8d-74fd-456f-bb19-13e078674745@service.sso.dynatrace.com",
  "name": "another-service-user",
  "surname": "string",
  "description": "string",
  "createdAt": "string",
  "groupUuid": "string"
}`)
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		remoteId, err := instance.upsertServiceUser(t.Context(), "", ServiceUser{Name: "another-service-user", Description: new("Another service user")})
		assert.Equal(t, "8b78ac8d-74fd-456f-bb19-13e078674745", remoteId)
		assert.NoError(t, err)

		assert.Equal(t, 1, listCalls)
		assert.Equal(t, 1, postCalls)
	})

	t.Run("upsert with name errors if not found but create fails", func(t *testing.T) {
		var listCalls, postCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users", func(w http.ResponseWriter, r *http.Request) {
			listCalls++
			assert.Equal(t, testServiceUsersPageQuery, r.URL.RawQuery)
			testutils.WriteJSON(w, http.StatusOK, `{
  "results": [
    {
      "uid": "8b78ac8d-74fd-456f-bb19-13e078674744",
      "email": "8b78ac8d-74fd-456f-bb19-13e078674744@service.sso.dynatrace.com",
      "name": "service-user",
      "surname": "string",
      "description": "string",
      "createdAt": "string"
    }
  ],
  "totalCount": 1
}`)
		})
		mux.HandleFunc("POST /iam/v1/accounts/abcde/service-users", func(w http.ResponseWriter, r *http.Request) {
			postCalls++
			testutils.WriteJSON(w, http.StatusBadRequest, "")
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		remoteId, err := instance.upsertServiceUser(t.Context(), "", ServiceUser{Name: "another-service-user", Description: new("Another service user")})
		assert.Empty(t, remoteId)
		assert.ErrorContains(t, err, "failed to create service user")

		assert.Equal(t, 1, listCalls)
		assert.Equal(t, 1, postCalls)
	})

	t.Run("upsert with name errors if update fails", func(t *testing.T) {
		var listCalls, putCalls int
		mux := testutils.NoCallsMux(t)
		mux.HandleFunc("GET /iam/v1/accounts/abcde/service-users", func(w http.ResponseWriter, r *http.Request) {
			listCalls++
			assert.Equal(t, testServiceUsersPageQuery, r.URL.RawQuery)
			testutils.WriteJSON(w, http.StatusOK, `{
  "results": [
    {
      "uid": "8b78ac8d-74fd-456f-bb19-13e078674744",
      "email": "8b78ac8d-74fd-456f-bb19-13e078674744@service.sso.dynatrace.com",
      "name": "service-user",
      "surname": "string",
      "description": "string",
      "createdAt": "string"
    }
  ],
  "totalCount": 1
}`)
		})
		mux.HandleFunc("PUT /iam/v1/accounts/abcde/service-users/8b78ac8d-74fd-456f-bb19-13e078674744", func(w http.ResponseWriter, r *http.Request) {
			putCalls++
			testutils.WriteJSON(w, http.StatusBadRequest, "")
		})

		server, serverURL := newTestServer(t, mux)

		instance := NewClient(account.AccountInfo{Name: "my-account", AccountUUID: "abcde"}, accounts.NewClient(rest.NewClient(serverURL, server.Client())))
		remoteId, err := instance.upsertServiceUser(t.Context(), "", ServiceUser{Name: "service-user", Description: new("A service user")})
		assert.Empty(t, remoteId)
		assert.ErrorContains(t, err, "failed to update service user")

		assert.Equal(t, 1, listCalls)
		assert.Equal(t, 1, putCalls)
	})
}
