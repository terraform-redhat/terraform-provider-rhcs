// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package htpasswd

import (
	"context"
	"slices"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	v1 "github.com/openshift-online/ocm-sdk-go/clustersmgmt/v1"
	"github.com/pkg/errors"
)

type HtPasswdUserWithId struct {
	Id       string
	Username string
	Password string
}

type PatchParams struct {
	Ctx          context.Context
	StateUserMap map[string]HtPasswdUserWithId
	PlanUserMap  map[string]HtPasswdUserWithId
	Resource     *v1.IdentityProviderClient
	RemovedUsers []string
	ClusterId    string
	Response     *resource.UpdateResponse
}

func DeleteUserFromState(params PatchParams) ([]string, error) {
	if params.Ctx == nil || params.StateUserMap == nil || params.PlanUserMap == nil || params.Resource == nil ||
		params.Response == nil {
		return []string{}, errors.Errorf("Unable to delete user from htpasswd IDP, nil param")
	}

	removedUsers := []string{}
	for user, htpasswdUser := range params.StateUserMap {
		if params.PlanUserMap[user].Username == "" { // Not in plan, delete
			if htpasswdUser.Id == "" {
				// Not on the server either, so there is nothing to delete. Deleting with
				// an empty id would target the htpasswd_users collection and fail with a
				// 404. It must also stay out of removedUsers so that it can still be
				// added if it does appear in the plan.
				continue
			}
			err := DeleteUser(params.Ctx, htpasswdUser.Id, params.Resource)
			if err != nil {
				return removedUsers, err
			}
			removedUsers = append(removedUsers, user)
		}
	}
	return removedUsers, nil
}

// PatchOrAddUserInState brings the planned users to the server. It returns the
// usernames whose add or patch call succeeded, so that a caller recovering from a
// failure can tell the users the planned password already reached from the ones the
// call never got to. Users that needed no call at all are not reported.
func PatchOrAddUserInState(params PatchParams) ([]string, error) {
	processedUsers := []string{}
	if params.Ctx == nil || params.StateUserMap == nil || params.PlanUserMap == nil || params.Resource == nil ||
		params.RemovedUsers == nil || params.Response == nil {
		return processedUsers, errors.Errorf("Unable to patch or add user to htpasswd IDP, nil param")
	}
	for user, planValue := range params.PlanUserMap {
		if slices.Contains(params.RemovedUsers, user) {
			continue
		}
		if planValue.Id == "" { // Not on the server, add it
			err := AddUser(params.Ctx, user, planValue.Password, params.Resource)
			if err != nil {
				return processedUsers, err
			}
			processedUsers = append(processedUsers, user)
			continue
		}
		// On the server: patch it when its password changed, or when the state does
		// not know it at all. After a failed update the state is refreshed from the
		// server, so every user the failed update already wrote to is in state with
		// the password it now carries; a planned user that is on the server but still
		// missing from state was created out of band by someone else, and patching it
		// brings it to the planned password.
		if stateValue, ok := params.StateUserMap[user]; !ok || planValue != stateValue {
			err := UpdateUser(params.Ctx, planValue.Password, planValue.Id, params.Resource)
			if err != nil {
				return processedUsers, err
			}
			processedUsers = append(processedUsers, user)
		}
	}
	return processedUsers, nil
}
