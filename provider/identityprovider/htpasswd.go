// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package identityprovider

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	idputils "github.com/openshift-online/ocm-common/pkg/idp/utils"
	cmv1 "github.com/openshift-online/ocm-sdk-go/clustersmgmt/v1"

	"github.com/terraform-redhat/terraform-provider-rhcs/provider/common/attrvalidators"
	"github.com/terraform-redhat/terraform-provider-rhcs/provider/identityprovider/htpasswd"
)

const (
	HTPasswdMinPassLength = 14
)

var (
	HTPasswdPassRegexAscii          = regexp.MustCompile(`^[\x20-\x7E]+$`)
	HTPasswdPassRegexHasUpper       = regexp.MustCompile(`[A-Z]`)
	HTPasswdPassRegexHasLower       = regexp.MustCompile(`[a-z]`)
	HTPasswdPassRegexHasNumOrSymbol = regexp.MustCompile(`[^a-zA-Z]`)

	HTPasswdPasswordValidators = []validator.String{
		stringvalidator.LengthAtLeast(HTPasswdMinPassLength),
		stringvalidator.RegexMatches(HTPasswdPassRegexAscii, "password should use ASCII-standard characters only"),
		stringvalidator.RegexMatches(HTPasswdPassRegexHasUpper, "password must contain uppercase characters"),
		stringvalidator.RegexMatches(HTPasswdPassRegexHasLower, "password must contain lowercase characters"),
		stringvalidator.RegexMatches(HTPasswdPassRegexHasNumOrSymbol, "password must contain numbers or symbols"),
	}

	HTPasswdUsernameValidators = []validator.String{
		stringvalidator.RegexMatches(regexp.MustCompile(`^[^/:%]*$`), "username may not contain the characters: '/:%'"),
		stringvalidator.RegexMatches(regexp.MustCompile(`.*\S.*`), "username may not be empty/blank string"),
	}
)

type HTPasswdUser struct {
	Username types.String `tfsdk:"username"`
	Password types.String `tfsdk:"password"`
}

type HTPasswdIdentityProvider struct {
	Users []HTPasswdUser `tfsdk:"users"`
}

var htpasswdSchema = map[string]schema.Attribute{
	"users": schema.ListNestedAttribute{
		Description: "A list of htpasswd user credentials",
		NestedObject: schema.NestedAttributeObject{
			Attributes: htpasswdUserList,
		},
		Validators: []validator.List{
			listvalidator.SizeAtLeast(1),
			uniqueUsernameValidator(),
		},
		Required: true,
	},
}

var htpasswdUserList = map[string]schema.Attribute{
	"username": schema.StringAttribute{
		Description: "User username.",
		Required:    true,
		Validators:  HTPasswdUsernameValidators,
	},
	"password": schema.StringAttribute{
		Description: "User password.",
		Required:    true,
		Sensitive:   true,
		Validators:  HTPasswdPasswordValidators,
	},
}

func CreateHTPasswdIDPBuilder(ctx context.Context, state *HTPasswdIdentityProvider) (*cmv1.HTPasswdIdentityProviderBuilder, error) {
	builder := cmv1.NewHTPasswdIdentityProvider()
	userListBuilder := cmv1.NewHTPasswdUserList()
	userList := []*cmv1.HTPasswdUserBuilder{}
	for _, user := range state.Users {
		hashedPwd, err := idputils.GenerateHTPasswdCompatibleHash(user.Password.ValueString())
		if err != nil {
			return nil, err
		}
		if os.Getenv("IS_TEST") == "true" {
			hashedPwd = fmt.Sprintf("hash(%s)", user.Password.ValueString())
		}
		userBuilder := &cmv1.HTPasswdUserBuilder{}
		userBuilder.Username(user.Username.ValueString())
		userBuilder.HashedPassword(hashedPwd)
		userList = append(userList, userBuilder)
	}
	userListBuilder.Items(userList...)
	builder.Users(userListBuilder)
	return builder, nil
}

func uniqueUsernameValidator() validator.List {
	return attrvalidators.NewListValidator("userlist unique username", func(ctx context.Context, req validator.ListRequest, resp *validator.ListResponse) {
		usersList := req.ConfigValue
		htusers := []HTPasswdUser{}
		err := usersList.ElementsAs(ctx, &htusers, true)
		if err != nil {
			resp.Diagnostics.AddAttributeError(req.Path, "Invalid list conversion", "Failed to parse userlist")
			return
		}
		usernames := make(map[string]bool)
		for _, user := range htusers {
			if _, ok := usernames[user.Username.ValueString()]; ok {
				// Username already exists
				resp.Diagnostics.AddAttributeError(req.Path, fmt.Sprintf("Found duplicate username: '%s'", user.Username.ValueString()), "Usernames in HTPasswd user list must be unique")
				return
			}
			usernames[user.Username.ValueString()] = true
		}
	})
}

func htPasswdUserListToStringMaps(ctx context.Context, users []HTPasswdUser,
	resource *cmv1.IdentityProviderClient) (map[string]htpasswd.HtPasswdUserWithId, error) {
	csUserMap := make(map[string]htpasswd.HtPasswdUserWithId)
	get, err := resource.HtpasswdUsers().List().SendContext(ctx)
	if err != nil {
		return nil, err
	}
	for _, user := range get.Items().Slice() {
		csUserMap[user.Username()] = htpasswd.HtPasswdUserWithId{user.ID(), user.Username(), ""}
	}
	for _, user := range users {
		csUserMap[user.Username.ValueString()] = htpasswd.HtPasswdUserWithId{csUserMap[user.Username.ValueString()].Id,
			csUserMap[user.Username.ValueString()].Username, user.Password.ValueString()}
	}
	finalUserMap := make(map[string]htpasswd.HtPasswdUserWithId)
	// Remove deleted users
	for _, user := range users {
		if _, ok := csUserMap[user.Username.ValueString()]; ok {
			finalUserMap[user.Username.ValueString()] = csUserMap[user.Username.ValueString()]
		}
	}
	return finalUserMap, nil
}

// refreshHTPasswdUsersOnFailure rebuilds state.HTPasswd.Users from the users the
// server actually holds, so that a partially applied update leaves state describing
// the cluster rather than the plan that was never fully applied. Users the failed
// update already created are picked up, users it already deleted are dropped, and a
// user that is still only planned is left out so that a later apply creates it.
//
// processedUsers names the planned users whose add or patch call completed before the
// failure, so their password on the server is the planned one. Every other planned
// user the server holds either kept the password the prior state recorded, or — when
// the prior state never knew it — is an out-of-band user this update never reached.
// Such a user is left out of state on purpose: recording the planned password for it
// would claim a change that never happened and hide the difference from every later
// plan, while omitting it makes the next apply patch it to the planned password.
//
// It returns false when the user list cannot be read, in which case the caller keeps
// the prior state unchanged.
func refreshHTPasswdUsersOnFailure(ctx context.Context, resource *cmv1.IdentityProviderClient,
	state *IdentityProviderState, plan *IdentityProviderState, processedUsers []string) bool {
	if state == nil || state.HTPasswd == nil || plan == nil || plan.HTPasswd == nil {
		return false
	}

	get, err := resource.HtpasswdUsers().List().SendContext(ctx)
	if err != nil {
		tflog.Error(ctx, "Can't list htpasswd users to refresh the state after a failed update, "+
			"keeping the prior state", map[string]any{
			"cluster_id": state.Cluster.ValueString(),
			"id":         state.ID.ValueString(),
			"error":      err.Error(),
		})
		return false
	}

	serverUsernames := make(map[string]bool)
	for _, user := range get.Items().Slice() {
		serverUsernames[user.Username()] = true
	}

	processed := make(map[string]bool, len(processedUsers))
	for _, username := range processedUsers {
		processed[username] = true
	}
	statePasswords := make(map[string]types.String, len(state.HTPasswd.Users))
	for _, user := range state.HTPasswd.Users {
		statePasswords[user.Username.ValueString()] = user.Password
	}
	plannedUsernames := make(map[string]bool, len(plan.HTPasswd.Users))
	for _, user := range plan.HTPasswd.Users {
		plannedUsernames[user.Username.ValueString()] = true
	}

	// Planned users the server has, in plan order.
	refreshed := make([]HTPasswdUser, 0, len(plan.HTPasswd.Users)+len(state.HTPasswd.Users))
	for _, user := range plan.HTPasswd.Users {
		username := user.Username.ValueString()
		if !serverUsernames[username] {
			continue
		}
		password := user.Password
		if !processed[username] {
			// The operation for this user never ran. If the prior state knew it, that
			// is still the password it carries; if it did not, the user was created
			// out of band and its password is unknown, so it is left out of state.
			statePassword, inState := statePasswords[username]
			if !inState {
				continue
			}
			password = statePassword
		}
		refreshed = append(refreshed, HTPasswdUser{Username: user.Username, Password: password})
	}
	// Users the server still has that the plan drops: the delete has not happened
	// yet, so they stay in state and a later apply removes them.
	for _, user := range state.HTPasswd.Users {
		username := user.Username.ValueString()
		if !serverUsernames[username] || plannedUsernames[username] {
			continue
		}
		refreshed = append(refreshed, user)
	}

	state.HTPasswd.Users = refreshed
	return true
}

// UpdateHTPasswd applies the planned htpasswd users and returns the usernames whose
// add or patch call completed. On failure that list is what the caller needs to
// rebuild the state from the server, so it is returned alongside the diagnostics
// UpdateHTPasswd already reports through response.
func UpdateHTPasswd(ctx context.Context, resource *cmv1.IdentityProviderClient, state *IdentityProviderState,
	plan *IdentityProviderState, response *resource.UpdateResponse) []string {
	processedUsers := []string{}
	if reflect.DeepEqual(state.HTPasswd.Users, plan.HTPasswd.Users) {
		return processedUsers
	}
	stateUserMap, err := htPasswdUserListToStringMaps(ctx, state.HTPasswd.Users, resource)
	if err != nil {
		response.Diagnostics.AddError(
			"Can't get identity provider user ID",
			fmt.Sprintf(
				"Can't get identity provider user ID with identifier for "+
					"cluster '%s': %v",
				state.Cluster.ValueString(), err,
			),
		)
		return processedUsers
	}
	planUserMap, err := htPasswdUserListToStringMaps(ctx, plan.HTPasswd.Users, resource)
	if err != nil {
		response.Diagnostics.AddError(
			"Can't get identity provider user ID",
			fmt.Sprintf(
				"Can't get identity provider user ID with identifier for "+
					"cluster '%s': %v",
				state.Cluster.ValueString(), err,
			),
		)
		return processedUsers
	}

	patchParams := htpasswd.PatchParams{
		ctx, stateUserMap, planUserMap, resource,
		[]string{}, state.Cluster.ValueString(), response,
	}

	patchParams.RemovedUsers, err = htpasswd.DeleteUserFromState(patchParams)
	if err != nil {
		response.Diagnostics.AddError(
			"Can't delete identity provider user",
			fmt.Sprintf(
				"Can't delete identity provider user: '%v'", err,
			),
		)
		return processedUsers
	}

	processedUsers, err = htpasswd.PatchOrAddUserInState(patchParams)
	if err != nil {
		response.Diagnostics.AddError(
			"Can't patch/add identity provider user",
			fmt.Sprintf(
				"Can't patch/add identity provider user: '%v'", err,
			),
		)
		return processedUsers
	}
	return processedUsers
}
